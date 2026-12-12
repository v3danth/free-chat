// Drift UI fuzzer: one browser does random things to the real page while
// bots do random things to it from the other side, and after every step
// the page is checked against rules that must always hold. The scripted
// tests walk the paths someone thought of; this walks the rest.
//
//   node tools/e2e/fuzz.mjs [--seed N] [--steps N] [--phone] [--bin PATH]
//                           [--no-build] [--log PATH] [--out DIR]
//
// A run is decided by its seed, so a finding is reproduced by running the
// same seed again. It exits 1 when it found something.

import { mkdirSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { createPerson, launchBrowser } from './lib/browser.mjs';
import { apiFor, createBot, enterWithToken, signUpGuest, uniqueName } from './lib/drift.mjs';
import { buildServer, freePort, startServer } from './lib/server.mjs';

const REPO = resolve(dirname(fileURLToPath(import.meta.url)), '../..');

function parseArgs(argv) {
  const opts = {
    seed: 1, steps: 400, phone: false, build: true,
    bin: join(tmpdir(), 'drift-fuzz-server'), log: join(tmpdir(), 'drift-fuzz-server.log'), out: join(tmpdir(), 'drift-fuzz'),
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--seed') opts.seed = Number(argv[++i]);
    else if (a === '--steps') opts.steps = Number(argv[++i]);
    else if (a === '--phone') opts.phone = true;
    else if (a === '--bin') opts.bin = resolve(argv[++i]);
    else if (a === '--no-build') opts.build = false;
    else if (a === '--log') opts.log = resolve(argv[++i]);
    else if (a === '--out') opts.out = resolve(argv[++i]);
    else throw new Error(`unknown argument ${a}`);
  }
  return opts;
}

// createRandom is a small seeded generator (mulberry32): the same seed
// gives the same run on any machine, which Math.random cannot.
export function createRandom(seed) {
  let a = seed >>> 0;
  const next = () => {
    a = (a + 0x6D2B79F5) >>> 0;
    let x = a;
    x = Math.imul(x ^ (x >>> 15), x | 1);
    x ^= x + Math.imul(x ^ (x >>> 7), x | 61);
    return ((x ^ (x >>> 14)) >>> 0) / 4294967296;
  };
  return {
    next,
    below: (n) => Math.floor(next() * n),
    pick: (list) => list[Math.floor(next() * list.length)],
    chance: (p) => next() < p,
  };
}

// UGLY is text a real person, or a rude one, can type: long, unbroken,
// right-to-left, stacked marks, invisible characters, markup, and the
// app's own placeholders.
const UGLY = [
  // Not the words "undefined" or "NaN": the page is searched for those as
  // signs of a bug, and a message that says them would look like one.
  'hi', 'ok', 'a', ' ', '   ', '0', '-1', 'null', '%s %d',
  'x'.repeat(300), 'word '.repeat(80), 'https://example.com/a', 'www.example.com',
  '<b>bold</b>', '<img src=x onerror=alert(1)>', '<script>alert(1)</script>', '"><svg onload=alert(1)>', '&amp;&lt;&gt;',
  'مرحبا بكم في الغرفة', 'שלום abc עולם',
  `a${'́'.repeat(40)}`, '​​​', 'a‮b‭c', '你好世界'.repeat(30),
  '@all', '@any', '@nobody_here', '/ban me', "'; DROP TABLE users; --", '../../etc/passwd', 'line one\nline two',
];

const KEYS = ['Escape', 'Escape', 'Tab', 'Shift+Tab', 'Enter', 'ArrowDown', 'ArrowUp', 'ArrowLeft', 'ArrowRight', 'Backspace', 'Space'];
const DESKTOP_SIZES = [{ width: 1280, height: 900 }, { width: 1024, height: 700 }, { width: 800, height: 600 }, { width: 420, height: 800 }, { width: 320, height: 568 }];

// Pressing these ends the run's own session for good, or leaves the app;
// the fuzzer goes round them. Leave Drift is allowed: the run comes back.
const NEVER_PRESS = /delete (my )?account|delete forever|sign out everywhere/i;

// A press that runs into something (covered, moved, gone) is not a
// finding: a person misses too. Only what the page does next counts.
const quietly = (promise) => promise.catch(() => {});

// pressable lists what a person could press or type into right now, as
// centre points, with a short name for the log.
function pressable(page) {
  return page.evaluate((never) => {
    const top = [...document.querySelectorAll('dialog[open]')].at(-1) || document.body;
    const out = [];
    for (const el of top.querySelectorAll('button, [role="tab"], [role="radio"], input, textarea, select, summary, .pcard, .convo-item, .chip, .who-name')) {
      if (el.disabled || el.type === 'file') continue;
      const r = el.getBoundingClientRect();
      if (r.width < 2 || r.height < 2 || r.bottom < 0 || r.right < 0 || r.top > innerHeight || r.left > innerWidth) continue;
      const name = (el.getAttribute('aria-label') || el.innerText || el.name || el.className || el.tagName).trim().slice(0, 40);
      if (new RegExp(never, 'i').test(name)) continue;
      out.push({ x: r.left + r.width / 2, y: r.top + r.height / 2, name, types: el.matches('input:not([type=checkbox]):not([type=radio]), textarea') });
    }
    return out;
  }, NEVER_PRESS.source);
}

// brokenRules reads the page for things that must never be true, whatever
// was pressed. Each is { rule, detail }.
function brokenRules(page) {
  return page.evaluate(() => {
    const found = [];
    const app = document.getElementById('app');
    if (!app || !app.children.length) found.push({ rule: 'blank page', detail: 'nothing is drawn in #app' });
    const wide = document.documentElement.scrollWidth - innerWidth;
    if (wide > 1) {
      const culprit = [...document.querySelectorAll('body *')].find((el) => el.getBoundingClientRect().right > innerWidth + 1 && getComputedStyle(el).position !== 'fixed' && el.offsetParent);
      found.push({ rule: 'sideways scroll', detail: `the page is ${wide}px wider than the screen (${culprit ? `${culprit.tagName.toLowerCase()}.${String(culprit.className).split(' ')[0]}` : 'unknown'})` });
    }
    const words = document.body.innerText;
    for (const leak of ['[object Object]', 'undefined', 'NaN']) {
      // What a person typed themselves stays out of it: only the app's own
      // words count, so text inside messages, inputs and names is skipped.
      const own = [...document.querySelectorAll('button, h1, h2, h3, label, .fine, .toast, .tag, .section-title, .tonight-head, .facts-line, .stamp')]
        .find((el) => !el.closest('.msg, .line, .who-name, .about, .knock-msg, .convo-item') && el.innerText.includes(leak));
      if (own && words.includes(leak)) found.push({ rule: 'raw value on screen', detail: `"${leak}" in ${own.tagName.toLowerCase()}.${String(own.className).split(' ')[0]}: ${own.innerText.slice(0, 80)}` });
    }
    for (const el of document.querySelectorAll('button, h2, h3, label')) {
      const text = el.innerText;
      if (/\{[a-z]+\}/i.test(text) && !el.closest('.msg, .line, .about, .convo-item')) found.push({ rule: 'unfilled placeholder', detail: text.slice(0, 80) });
    }
    const dialogs = [...document.querySelectorAll('dialog[open]')];
    for (const d of dialogs) {
      const r = d.getBoundingClientRect();
      if (r.left < -1 || r.top < -1 || r.right > innerWidth + 1 || r.bottom > innerHeight + 1) {
        found.push({ rule: 'dialog off screen', detail: `${String(d.className) || 'dialog'} at ${Math.round(r.left)},${Math.round(r.top)} to ${Math.round(r.right)},${Math.round(r.bottom)} on ${innerWidth}x${innerHeight}` });
      }
    }
    for (const toast of document.querySelectorAll('#toasts .toast')) {
      const r = toast.getBoundingClientRect();
      if (r.width && (r.left < -1 || r.right > innerWidth + 1)) found.push({ rule: 'note off screen', detail: `${toast.innerText.slice(0, 60)} spans ${Math.round(r.left)} to ${Math.round(r.right)} on ${innerWidth}` });
    }
    const focus = document.activeElement;
    const top = dialogs.at(-1);
    if (top && focus && focus !== document.body && !top.contains(focus) && !focus.closest('#toasts')) {
      found.push({ rule: 'focus behind a dialog', detail: `${focus.tagName.toLowerCase()}.${String(focus.className).split(' ')[0]} has focus under ${String(top.className) || 'a dialog'}` });
    }
    return found;
  });
}

// swipe drags one finger across the phone screen.
async function swipe(person, from, to) {
  const cdp = await person.ctx.newCDPSession(person.page);
  const touch = (type, at) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [at] });
  await touch('touchStart', from);
  for (let i = 1; i <= 6; i++) await touch('touchMove', { x: from.x + (to.x - from.x) * i / 6, y: from.y + (to.y - from.y) * i / 6 });
  await touch('touchEnd', to);
  await cdp.detach();
}

// ACTIONS are what a step can do, with how often. Each returns a short
// line for the log.
const ACTIONS = [
  [30, 'press', async ({ person, random }) => {
    const targets = await pressable(person.page);
    if (!targets.length) return 'nothing to press';
    const target = random.pick(targets);
    await quietly(person.page.mouse.click(target.x, target.y));
    return `press "${target.name}"`;
  }],
  [14, 'type', async ({ person, random }) => {
    const fields = (await pressable(person.page)).filter((x) => x.types);
    if (!fields.length) return 'nothing to type into';
    const field = random.pick(fields);
    const text = random.pick(UGLY);
    await quietly(person.page.mouse.click(field.x, field.y));
    await quietly(person.page.keyboard.insertText(text));
    if (random.chance(0.6)) await quietly(person.page.keyboard.press('Enter'));
    return `type ${JSON.stringify(text.slice(0, 30))} into "${field.name}"`;
  }],
  [12, 'key', async ({ person, random }) => {
    const key = random.pick(KEYS);
    await quietly(person.page.keyboard.press(key));
    return `key ${key}`;
  }],
  [10, 'swipe or resize', async ({ person, random, phone }) => {
    const size = person.page.viewportSize();
    if (phone) {
      const point = () => ({ x: 30 + random.below(size.width - 60), y: 80 + random.below(size.height - 160) });
      const from = point();
      const to = point();
      await quietly(swipe(person, from, to));
      return `swipe ${from.x},${from.y} to ${to.x},${to.y}`;
    }
    const next = random.pick(DESKTOP_SIZES);
    await person.page.setViewportSize(next);
    return `resize to ${next.width}x${next.height}`;
  }],
  [16, 'bot speaks', async ({ random, bots, me }) => {
    const bot = random.pick(bots);
    const text = random.pick(UGLY);
    const frame = random.pick([
      { type: 'dm', to: me.id, content: text },
      { type: 'dm', to: me.id, content: text },
      { type: 'chat', room_id: 1, content: text },
      { type: 'chat', room_id: 1, content: `@${me.name} ${text}` },
      { type: 'closer', user_id: me.id },
      { type: 'typing', to: me.id },
      { type: 'join', room_id: 1 },
      { type: 'call', to: me.id, step: 'ring' },
      { type: 'call', to: me.id, step: 'end' },
      { type: 'nonsense', to: me.id, content: text },
    ]);
    quietlySend(bot, frame);
    return `bot ${bot.name} sends ${frame.type}${frame.step ? ` ${frame.step}` : ''}`;
  }],
  [5, 'bot comes and goes', async ({ random, bots }) => {
    const bot = random.pick(bots);
    if (bot.away) {
      await quietly(bot.rejoin());
      bot.away = false;
      return `bot ${bot.name} comes back`;
    }
    bot.close();
    bot.away = true;
    return `bot ${bot.name} leaves`;
  }],
  [5, 'back', async ({ person }) => {
    await quietly(person.page.goBack({ timeout: 2000 }));
    return 'browser back';
  }],
  [3, 'reload', async ({ person }) => {
    await quietly(person.page.reload({ timeout: 5000 }));
    return 'reload';
  }],
  [3, 'offline for a moment', async ({ person }) => {
    await person.ctx.setOffline(true);
    await person.page.waitForTimeout(300);
    await person.ctx.setOffline(false);
    return 'offline, then back';
  }],
  [2, 'tab hidden and shown', async ({ person }) => {
    const other = await person.ctx.newPage();
    await other.bringToFront();
    await person.page.waitForTimeout(150);
    await other.close();
    await person.page.bringToFront();
    return 'another tab in front, then back';
  }],
];

function quietlySend(bot, frame) {
  try { bot.send(frame); } catch { /* the bot is away */ }
}

function pickAction(random) {
  const total = ACTIONS.reduce((sum, [weight]) => sum + weight, 0);
  let at = random.below(total);
  for (const action of ACTIONS) {
    at -= action[0];
    if (at < 0) return action;
  }
  return ACTIONS[0];
}

// Lines the browser prints for things a fuzz run causes on purpose: a
// request the server refuses (a rate limit, a refused report) and the
// network going away.
const EXPECTED_NOISE = /Failed to load resource|net::ERR_|WebSocket connection to|ERR_INTERNET_DISCONNECTED|the server responded with a status of 4\d\d/;

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  mkdirSync(opts.out, { recursive: true });
  if (opts.build) buildServer(REPO, opts.bin);
  // Roomy limits: the run is about the page, and a rate limit after ten
  // lines would leave most of it pressing a refused Send.
  const server = await startServer({
    repoDir: REPO, binPath: opts.bin, port: await freePort(), logPath: opts.log,
    env: { MESSAGE_RATE_LIMIT: '100000', MESSAGE_BURST_LIMIT: '100000', KNOCK_RATE_LIMIT: '100000' },
  });
  const browser = await launchBrowser();
  const random = createRandom(opts.seed);
  const findings = new Map();
  const log = [];
  let step = 0;
  let last = 'start';

  const note = async (rule, detail, person) => {
    const key = `${rule}: ${detail.replace(/\d+/g, 'N')}`;
    if (findings.has(key)) { findings.get(key).times++; return; }
    const shot = join(opts.out, `seed${opts.seed}-step${step}.png`);
    await quietly(person.page.screenshot({ path: shot }));
    findings.set(key, { rule, detail, step, after: last, times: 1, shot, trail: log.slice(-8) });
  };

  try {
    const ip = '198.18.77.1';
    const person = await createPerson(browser, { base: server.base, ip, label: 'fuzz', phone: opts.phone });
    const made = await signUpGuest(server.base, ip, { name: uniqueName('fuzz') });
    const me = made.user;
    person.ctx.on('page', (page) => page.on('filechooser', (chooser) => quietly(chooser.setFiles([]))));
    person.page.on('filechooser', (chooser) => quietly(chooser.setFiles([])));
    person.page.on('dialog', (d) => quietly(d.dismiss()));
    const serverErrors = [];
    person.page.on('response', (res) => { if (res.status() >= 500) serverErrors.push(`${res.status()} ${res.request().method()} ${new URL(res.url()).pathname}`); });
    await enterWithToken(person.page, made.token);
    const bots = [];
    for (let i = 0; i < 4; i++) bots.push(await createBot(server.base, `198.18.77.${10 + i}`, uniqueName(`bot${i}`)));
    const api = apiFor(server.base, ip, made.token);

    for (step = 1; step <= opts.steps; step++) {
      const [, , run] = pickAction(random);
      last = await run({ person, random, bots, me, phone: opts.phone }).catch((ex) => `action failed: ${ex.message.split('\n')[0]}`);
      log.push(`${step}: ${last}`);
      await person.page.waitForTimeout(40);

      // A run that left Drift, or lost its page to a link, comes back in.
      const state = await person.page.evaluate(() => ({ entering: Boolean(document.querySelector('form.make-card')), here: location.pathname })).catch(() => null);
      if (!state || state.here !== '/' || (state.entering && random.chance(0.5))) {
        if ((await api('GET', '/me')).status !== 200) { log.push(`${step}: the session ended; the run stops here`); break; }
        await quietly(enterWithToken(person.page, made.token));
        log.push(`${step}: back in`);
      }

      // A chat that springs back from a short swipe is wider than the
      // screen for a moment: what still holds after the animation counts.
      let broken = await brokenRules(person.page).catch(() => []);
      if (broken.length) {
        await person.page.waitForTimeout(350);
        broken = await brokenRules(person.page).catch(() => []);
      }
      for (const b of broken) await note(b.rule, b.detail, person);
      for (const error of person.errors.splice(0)) {
        if (!EXPECTED_NOISE.test(error)) await note('page error', error.replace(/^fuzz: /, ''), person);
      }
      for (const error of serverErrors.splice(0)) await note('server error', error, person);
    }
    for (const bot of bots) bot.close();
    await person.close();
  } finally {
    await browser.close();
    await server.stop();
  }

  const report = { seed: opts.seed, steps: step - 1, phone: opts.phone, findings: [...findings.values()] };
  const reportPath = join(opts.out, `seed${opts.seed}${opts.phone ? '-phone' : ''}.json`);
  writeFileSync(reportPath, JSON.stringify({ ...report, log }, null, 2));
  console.log(`seed ${opts.seed}${opts.phone ? ' (phone)' : ''}: ${report.steps} steps, ${report.findings.length} findings; report ${reportPath}`);
  for (const f of report.findings) console.log(`  [${f.rule}] ${f.detail} (step ${f.step}, after: ${f.after}, seen ${f.times} times)`);
  process.exitCode = report.findings.length ? 1 : 0;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) await main();
