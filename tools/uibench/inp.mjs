// inp measures how fast Drift answers taps and typing in Chromium, Firefox
// and WebKit (Safari's engine), with the same fake server as uibench.mjs.
// It reads Event Timing, the API behind INP (Interaction to Next Paint),
// which all three engines have now (Chrome 96, Firefox 144, Safari 26.2).
// uibench.mjs measures more, but through Chrome's debugging protocol and
// Long Animation Frames, which only Chromium has.
//
// Usage: node tools/uibench/inp.mjs [--online 1000] [--rounds 5] [--out file]
//        [--engine webkit]  (one engine, to rerun a number quickly)
//
// Numbers are this machine's, without CPU throttling (only Chromium can
// throttle), so compare engines with each other and runs with each other,
// not with a phone.

import { chromium, firefox, webkit } from 'playwright-core';
import { writeFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { ME, ORIGIN, VIEWPORT, createFileReader, installFakeServer, routePage } from './uibench.mjs';
import { QUIET, silenceSound } from '../e2e/lib/browser.mjs';

const WEB_DIR = resolve(dirname(fileURLToPath(import.meta.url)), '../../web');
const ENGINES = { chromium, firefox, webkit };

// INP_GOOD and INP_POOR are web.dev's bands: good up to 200 ms, poor over 500.
const INP_GOOD = 200;
const INP_POOR = 500;

function parseArgs(argv) {
  const opts = { online: 1000, rounds: 5, out: '', engines: Object.keys(ENGINES) };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--online') opts.online = Number(argv[++i]);
    else if (a === '--rounds') opts.rounds = Number(argv[++i]);
    else if (a === '--out') opts.out = argv[++i];
    else if (a === '--engine') opts.engines = [argv[++i]];
    else throw new Error(`unknown argument ${a}`);
  }
  for (const name of opts.engines) if (!ENGINES[name]) throw new Error(`unknown engine ${name}`);
  return opts;
}

// watchInteractions runs in the page: it keeps the longest Event Timing
// entry of each interaction, by what was pressed. 16 ms is the lowest
// threshold the spec allows; the default (104 ms) would hide most taps.
function watchInteractions() {
  window.__inp = { byId: new Map(), label: '', supported: false };
  try {
    if (!PerformanceObserver.supportedEntryTypes.includes('event')) return;
    window.__inp.supported = true;
    const keep = (entries) => {
      for (const e of entries) {
        if (!e.interactionId) continue;
        const was = window.__inp.byId.get(e.interactionId);
        if (!was || e.duration > was.duration) {
          window.__inp.byId.set(e.interactionId, { duration: e.duration, label: window.__inp.label, type: e.name });
        }
      }
    };
    const observer = new PerformanceObserver((list) => keep(list.getEntries()));
    observer.observe({ type: 'event', durationThreshold: 16, buffered: true });
    // Entries arrive after the next paint, so they are taken before the
    // label changes, or the next action would get them.
    window.__inp.flush = () => keep(observer.takeRecords());
  } catch { /* Event Timing not supported */ }
}

// ACTIONS are the taps and typing people do most. Each closes what it
// opened, so the next starts from the same screen.
// showTab switches the main pane (Tonight, Lounge, Chats), itself a tap.
const showTab = (page, name) => page.locator('.main-tabs .tab:visible', { hasText: name }).click();

const ACTIONS = [
  ['switch to Tonight', (page) => showTab(page, 'Tonight')],
  ['open a card', async (page) => { await page.click('.pcard .photo'); await page.waitForSelector('dialog[open]'); await page.keyboard.press('Escape'); }],
  ['switch to Lounge', (page) => showTab(page, 'Lounge')],
  ['open Me', async (page) => { await page.click('.me-pill'); await page.waitForSelector('dialog[open]'); await page.keyboard.press('Escape'); }],
  ['open Rooms', async (page) => { await page.click('#room-head .room-switch'); await page.waitForSelector('dialog[open]'); await page.keyboard.press('Escape'); }],
  ['type and send', async (page) => { await page.fill('#room-input', ''); await page.type('#room-input', 'hello there'); await page.press('#room-input', 'Enter'); }],
];

// label names what is pressed next. The last action's entries come in
// after its paint: wait two frames and take them first.
async function label(page, text) {
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(done, 50)))));
  await page.evaluate((t) => { window.__inp.flush(); window.__inp.label = t; }, text);
}

// runEngine opens the room with online people, does every action rounds
// times, then the same while the room gets 40 lines a second.
async function runEngine(name, opts, webFile) {
  const browser = await ENGINES[name].launch(QUIET[name]);
  try {
    const context = await browser.newContext({ viewport: VIEWPORT });
    await context.addInitScript(silenceSound);
    const page = await context.newPage();
    const errors = [];
    page.on('pageerror', (e) => errors.push(String(e)));
    await routePage(page, webFile, new Set(), new Set(), new Set());
    await page.addInitScript(installFakeServer, { me: ME, autoHello: 0 });
    await page.addInitScript(watchInteractions);
    await page.goto(`${ORIGIN}/`);
    await page.waitForFunction(() => window.__bench?.isReady());
    if (!await page.evaluate(() => window.__inp.supported)) return { name, supported: false, errors };
    await page.evaluate((n) => window.__bench.hello(n), opts.online);
    // The app opens on the Lounge; Tonight is drawn under it, out of sight.
    await page.waitForSelector('.pcard .photo', { state: 'attached' });
    await page.waitForTimeout(500);

    for (let round = 0; round < opts.rounds; round++) {
      for (const [what, act] of ACTIONS) {
        await label(page, what);
        await act(page);
      }
    }
    // The same while the room is busy: taps compete with arriving lines.
    const busy = page.evaluate(() => window.__bench.busyRoom(40, 6, 40));
    for (let round = 0; round < opts.rounds; round++) {
      for (const [what, act] of ACTIONS) {
        await label(page, `${what} (busy room)`);
        await act(page);
      }
    }
    await busy;
    await label(page, '');
    const entries = await page.evaluate(() => [...window.__inp.byId.values()]);
    return { name, supported: true, entries, errors, version: browser.version() };
  } finally {
    await browser.close();
  }
}

// inpOf is INP as web.dev defines it: the worst interaction, but with 50 or
// more interactions the 98th percentile, so one outlier does not decide it.
function inpOf(durations) {
  const sorted = [...durations].sort((a, b) => b - a);
  return sorted[Math.min(sorted.length - 1, Math.floor(sorted.length / 50))] ?? 0;
}

const median = (xs) => {
  const s = [...xs].sort((a, b) => a - b);
  return s.length ? s[Math.floor(s.length / 2)] : 0;
};

const band = (ms) => (ms <= INP_GOOD ? 'good' : ms <= INP_POOR ? 'needs work' : 'poor');

function report(results, opts) {
  const lines = [`INP by engine: ${opts.online} people online, ${opts.rounds} rounds of each action, then the same in a busy room (40 lines/s).`, ''];
  lines.push('| Engine | Interactions | INP | Median | Band |', '|---|---|---|---|---|');
  for (const r of results) {
    if (!r.supported) { lines.push(`| ${r.name} | no Event Timing | - | - | - |`); continue; }
    const d = r.entries.map((e) => e.duration);
    lines.push(`| ${r.name} ${r.version} | ${d.length} | ${inpOf(d).toFixed(0)} ms | ${median(d).toFixed(0)} ms | ${band(inpOf(d))} |`);
  }
  lines.push('', 'Worst interaction per action (ms):', '');
  const actions = [...new Set(results.flatMap((r) => (r.entries || []).map((e) => e.label)))];
  lines.push(`| Action | ${results.map((r) => r.name).join(' | ')} |`, `|---|${results.map(() => '---').join('|')}|`);
  for (const a of actions) {
    const cells = results.map((r) => {
      const d = (r.entries || []).filter((e) => e.label === a).map((e) => e.duration);
      return d.length ? Math.max(...d).toFixed(0) : '-';
    });
    lines.push(`| ${a} | ${cells.join(' | ')} |`);
  }
  for (const r of results) if (r.errors?.length) lines.push('', `${r.name} page errors: ${r.errors.slice(0, 3).join(' | ')}`);
  return lines.join('\n');
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  const webFile = createFileReader(WEB_DIR);
  const results = [];
  for (const name of opts.engines) {
    process.stderr.write(`${name}...\n`);
    results.push(await runEngine(name, opts, webFile));
  }
  const text = report(results, opts);
  console.log(text);
  if (opts.out) writeFileSync(opts.out, `${text}\n`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
