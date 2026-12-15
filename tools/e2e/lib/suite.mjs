// How a test is declared and what it gets to work with.
//
//   export default [
//     test('report a room message', ['REPORT-1', 'REPORT-5'], async (t) => { ... }),
//   ];
//
// covers lists the plan's move ids (docs/test-plan.md) the test walks. An
// id may say how it was reached: 'DESK-4 (fake server)' or
// 'SESSION-2 (fake frame)'. opts.bug names a known open bug: the test
// asserts the right behaviour and is expected to fail until it is fixed.
// opts.background runs the test beside the others, for one that mostly
// waits (a letter takes a minute or two to arrive).

import { createPerson, launchEngine } from './browser.mjs';
import { apiFor, createBot, enterWithToken, showSide, signUpGuest, signUpMember, uniqueName } from './drift.mjs';

export function test(name, covers, run, opts = {}) {
  return {
    name, covers: covers.map(parseCover), run, timeout: opts.timeout ?? 60000, bug: opts.bug ?? null, background: !!opts.background,
  };
}

function parseCover(text) {
  const m = /^([A-Z]+-\d+)(?:\s+\((.+)\))?$/.exec(text);
  if (!m) throw new Error(`bad coverage id "${text}"`);
  return { id: m[1], via: m[2] || null };
}

// Each person gets their own /24, since sign-up limits count per network.
const RUN_OCTET = 20 + Math.floor(Math.random() * 200);
let personCount = 0;
const nextIP = () => {
  personCount++;
  return `10.${(RUN_OCTET + (personCount >> 8)) % 256}.${personCount % 256}.7`;
};

// createTestContext is the t a test receives. Everyone it makes is closed
// when the test ends, and their console errors fail the test.
export function createTestContext({ browser, base: sharedBase, startOwn }) {
  let base = sharedBase;
  const servers = [];
  const people = [];
  const bots = [];
  const engines = {};
  const steps = [];
  const t = {
    base,
    people,
    step(text) { steps.push(text); },
    // server starts a server of this test's own with extra settings, and
    // everyone the test makes after that is on it. It stops with the test.
    async server(settings) {
      const own = await startOwn(settings);
      servers.push(own);
      base = own.base;
      t.base = base;
    },
    steps,
    // person makes a test user. kind: 'visitor' (no card yet), 'guest' or
    // 'member'. enter: false makes the card but leaves the page blank.
    // tab is the tab to stand on once in: most tests talk in the Lounge,
    // so that is where they start, and it is where the app opens.
    // engine 'firefox' or 'webkit' opens the person in that browser, for
    // the tests that cross browsers; each engine starts once per test.
    // serviceWorkers 'allow' lets the page install sw.js (off otherwise).
    async person({ label, kind = 'guest', phone = false, card = {}, enter = true, tab = 'Lounge', engine = 'chromium', serviceWorkers = 'block' } = {}) {
      const name = card.name ?? uniqueName(label.toLowerCase().replace(/[^a-z]/g, '').slice(0, 10) || 'p');
      let host = browser;
      if (engine !== 'chromium') {
        engines[engine] ??= await launchEngine(engine);
        host = engines[engine];
      }
      const p = await createPerson(host, { base, ip: nextIP(), label: `${label}(${name})`, phone, engine, serviceWorkers });
      people.push(p);
      p.name = name;
      p.api = apiFor(base, p.ip);
      if (kind === 'visitor') return p;
      const made = kind === 'member'
        ? await signUpMember(base, p.ip, { ...card, name })
        : await signUpGuest(base, p.ip, { ...card, name });
      p.user = made.user;
      p.token = made.token;
      p.email = made.email;
      p.password = made.password;
      p.api = apiFor(base, p.ip, made.token);
      if (enter) {
        await enterWithToken(p.page, p.token);
        if (tab !== 'Lounge') await showSide(p.page, tab);
      }
      return p;
    },
    // bot makes a guest with a socket but no browser (see createBot).
    async bot(label) {
      const b = await createBot(base, nextIP(), uniqueName(label));
      bots.push(b);
      return b;
    },
    async closeAll() {
      for (const b of bots) b.close();
      for (const p of people) await p.close();
      for (const e of Object.values(engines)) await e.close();
      for (const s of servers) await s.stop();
    },
    errors: () => people.flatMap((p) => p.errors),
  };
  return t;
}
