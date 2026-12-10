// Calls and read receipts across browser engines: WebKit (Safari's
// engine), Firefox and Chromium each talk to the others. The owner saw
// calls from iPhone Safari to Firefox fail on the first try.

import { never, seen, until } from '../lib/check.mjs';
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
];
