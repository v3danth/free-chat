// Calls and read receipts across browser engines: WebKit (Safari's
// engine), Firefox and Chromium each talk to the others. The owner saw
// calls from iPhone Safari to Firefox fail on the first try.

import { assert, never, seen, until } from '../lib/check.mjs';
import { getCloser, openDoor, writeInChat } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const phone = (p, peer) => p.page.locator(`.convo[data-peer="${peer.id}"] .call-btn`);

const hearsAudio = (p) => p.page.evaluate(() => {
  const tracks = document.getElementById('call-audio')?.srcObject?.getAudioTracks() ?? [];
  return tracks.some((track) => track.readyState === 'live');
});

// talk has caller ring callee, callee answer, both hear each other, and
// caller hang up. It does it twice: the first call must work too.
async function talk(caller, callee) {
  for (let round = 1; round <= 2; round++) {
    const start = Date.now();
    await phone(caller, callee.user).click();
    await callee.page.locator('#call-screen .call-round.go').click();
    for (const p of [caller, callee]) await seen(p.page, '.call-bar', { text: 'On a call', timeout: 30000 });
    console.log(`call ${round}: ${Date.now() - start} ms`);
    await until(() => hearsAudio(caller), 'the caller hears the callee');
    await until(() => hearsAudio(callee), 'the callee hears the caller');
    await caller.page.locator('.call-bar .end').click();
    for (const p of [caller, callee]) await until(async () => (await p.page.locator('.call-bar').count()) === 0, 'the call ends');
  }
}

const pairs = [
  ['webkit', 'firefox'],
  ['firefox', 'webkit'],
  ['webkit', 'chromium'],
  ['chromium', 'firefox'],
];

export default [
  ...pairs.map(([from, to]) => test(`browsers: ${from} calls ${to}, twice`, ['CALL-1', 'CALL-3', 'CALL-4'], async (t) => {
    const a = await t.person({ label: 'Ana', engine: from });
    const b = await t.person({ label: 'Ben', engine: to });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    await talk(a, b);
  })),

  // Which engines can choose a speaker changes with their versions, so
  // the test asks the page and checks the menu agrees. The list without
  // speakers (CALL-17) is forced in 15-calls.mjs.
  ...['webkit', 'firefox'].map((engine) => test(`browsers: the sound menu in ${engine}`, ['CALL-13', 'CALL-14'], async (t) => {
    const a = await t.person({ label: 'Ana', engine });
    const b = await t.person({ label: 'Ben', engine: 'chromium' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    await phone(a, b.user).click();
    await b.page.locator('#call-screen .call-round.go').click();
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call', timeout: 30000 });
    await until(() => hearsAudio(b), 'Ben hears Ana');

    await a.page.locator('.call-bar .call-sound').click();
    await seen(a.page, '#sound-menu');
    const mics = a.page.locator('#sound-menu [role="radiogroup"][aria-label="Microphone"] .choice');
    await until(async () => (await mics.count()) >= 1, 'a microphone in the list');
    const marked = a.page.locator('#sound-menu [role="radiogroup"][aria-label="Microphone"] .choice[aria-checked="true"]');
    await until(async () => (await marked.count()) === 1, 'the microphone in use marked');
    const canPick = await a.page.evaluate(() => 'setSinkId' in HTMLMediaElement.prototype);
    const speakers = await a.page.locator('#sound-menu [role="radiogroup"][aria-label="Speaker"] .choice').count();
    console.log(`${engine}: ${await mics.count()} microphones, ${speakers} speakers, setSinkId ${canPick}`);
    if (!canPick || speakers === 0) await seen(a.page, '#sound-menu .fine', { text: 'Your phone picks the speaker' });

    t.step('picking a microphone keeps the call up and heard');
    await mics.last().click();
    await until(async () => (await mics.last().getAttribute('aria-checked')) === 'true', 'the picked microphone marked');
    await until(() => hearsAudio(b), 'Ben still hears Ana');
    await never(async () => (await a.page.locator('#toasts .toast', { hasText: 'could not be used' }).count()) > 0, 'a failed switch', 1500);
    await a.page.keyboard.press('Escape');
    await until(async () => (await a.page.locator('#sound-menu').count()) === 0, 'the menu closed');
    await seen(a.page, '.call-bar', { text: 'On a call' });
    await a.page.locator('.call-bar .end').click();
  })),

  test('browsers: webkit and firefox read receipts', ['RECEIPT-2', 'RECEIPT-1'], async (t) => {
    const a = await t.person({ label: 'Cy', engine: 'webkit' });
    const b = await t.person({ label: 'Di', engine: 'firefox' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(a.page, 'before close');
    await seen(b.page, '.msg', { text: 'before close' });
    await never(async () => (await a.page.locator('.seen-line').count()) > 0, 'Seen before getting closer');
    await getCloser(a, b, a.user, b.user);
    await writeInChat(a.page, 'from safari');
    await until(async () => (await a.page.locator('.seen-line').evaluate((el) => el.previousElementSibling?.textContent).catch(() => '')).includes('from safari'), 'Seen in webkit');
    await writeInChat(b.page, 'from firefox');
    await until(async () => (await b.page.locator('.seen-line').evaluate((el) => el.previousElementSibling?.textContent).catch(() => '')).includes('from firefox'), 'Seen in firefox');
  }),

  // The test browsers must never be heard on the machine running them
  // (owner, 2026-12-13 and 2026-12-14). Chromium and Firefox have no
  // sound device at all; WebKit has no such switch, so the page silencer
  // (lib/browser.mjs) is what keeps it quiet. This proves the silencer
  // holds in each engine for the two ways a page makes sound.
  ...['chromium', 'firefox', 'webkit'].map((engine) => test(`browsers: ${engine} test pages make no sound`, [], async (t) => {
    const p = await t.person({ label: 'Hush', kind: 'visitor', engine });
    await p.page.goto('/robots.txt');
    const heard = await p.page.evaluate(async () => {
      const out = [];
      const ctx = new AudioContext();
      if (ctx.destination instanceof AudioDestinationNode) out.push('Web Audio reaches the speaker');
      // One second of a quiet 440 Hz tone, as a WAV, so every engine can play it.
      const rate = 8000;
      const data = new Uint8Array(44 + rate);
      const view = new DataView(data.buffer);
      [...'RIFF'].forEach((c, i) => view.setUint8(i, c.charCodeAt(0)));
      view.setUint32(4, 36 + rate, true);
      [...'WAVEfmt '].forEach((c, i) => view.setUint8(8 + i, c.charCodeAt(0)));
      view.setUint32(16, 16, true); view.setUint16(20, 1, true); view.setUint16(22, 1, true);
      view.setUint32(24, rate, true); view.setUint32(28, rate, true); view.setUint16(32, 1, true); view.setUint16(34, 8, true);
      [...'data'].forEach((c, i) => view.setUint8(36 + i, c.charCodeAt(0)));
      view.setUint32(40, rate, true);
      for (let i = 0; i < rate; i++) data[44 + i] = 128 + Math.round(20 * Math.sin((2 * Math.PI * 440 * i) / rate));
      const url = URL.createObjectURL(new Blob([data], { type: 'audio/wav' }));
      // An element that starts by itself, as the call audio does.
      const auto = Object.assign(document.createElement('audio'), { autoplay: true, src: url });
      document.body.append(auto);
      // An element the page plays, as a voice note does.
      const played = new Audio(url);
      await played.play().catch(() => {});
      await new Promise((done) => { setTimeout(done, 600); });
      if (!auto.muted) out.push('an autoplay element plays out loud');
      if (!played.muted) out.push('a played element plays out loud');
      return out;
    });
    assert(heard.length === 0, `${engine}: ${heard.join('; ')}`);
  })),
];
