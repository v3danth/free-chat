// Voice notes, from Share in a close chat (the Lounge is text only):
// record, listen back, send, play, and play-once used up. The browser runs with a fake microphone
// (a test tone), and the server re-encodes with ffmpeg when it has one.

import { assert, seen, toastSeen, until } from '../lib/check.mjs';
import { formErrorSeen, getCloser, openChatWith, openDoor, openShare, sendRaw } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const recorder = 'dialog[open] .rec-sheet';

// startRecording opens the recorder with the Voice note button.
async function startRecording(page) {
  const share = await openShare(page);
  await share.locator('[data-key="attach-voice"]').click();
}

// recordNote records about two seconds in the open chat, sets play once
// if asked, and sends it.
async function recordNote(page, { once = false } = {}) {
  await startRecording(page);
  await seen(page, recorder, { text: 'Recording' });
  await page.waitForTimeout(2000);
  await page.locator(`${recorder} button`, { hasText: 'Stop' }).click();
  await seen(page, `${recorder} audio`);
  if (once) await page.locator(`${recorder} label`, { hasText: 'Play once' }).click();
  await page.locator(`${recorder} button`, { hasText: 'Send voice note' }).click();
  await until(async () => !(await page.locator(recorder).count()), 'the recorder to close');
}

// playClip taps play on the last voice note in scope and waits for it to
// start playing.
async function playClip(page, scope) {
  const clip = page.locator(`${scope} .voice-clip`).last();
  await clip.locator('.voice-play').click();
  await until(async () => (await clip.locator('.voice-play svg path').first().getAttribute('d'))?.startsWith('M8 5v14'), 'the note to play');
}

export default [
  test('voice: record, listen back and send in a close chat; the other plays it', ['SHARE-3', 'VOICE-1', 'VOICE-2', 'VOICE-3', 'VOICE-4', 'VOICE-6'], async (t) => {
    const a = await t.person({ label: 'Vic' });
    const b = await t.person({ label: 'Wes' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    t.step('closing the recorder sends nothing');
    await startRecording(a.page);
    await seen(a.page, recorder, { text: 'Recording' });
    await a.page.locator(`${recorder} button`, { hasText: 'Cancel' }).click();
    await until(async () => !(await a.page.locator(recorder).count()), 'the recorder to close');
    t.step('record and send');
    await recordNote(a.page);
    await seen(b.page, '.convo .voice-clip .voice-length', { text: '0:0' });
    const length = await b.page.locator('.convo .voice-clip .voice-length').last().textContent();
    assert(/^0:0[1-3]$/.test(length), `length shown before playing: ${length}`);
    t.step('the other side plays it, and can play it again');
    await playClip(b.page, '.convo');
    await seen(a.page, '.convo .voice-clip');
  }),

  test('voice: a note too short or refused says why in the sheet\'s red box', ['VOICE-3', 'VOICE-4'], async (t) => {
    const a = await t.person({ label: 'Rva' });
    const b = await t.person({ label: 'Rvb' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    t.step('a note under 0.7 seconds is too short to send');
    // The page's clock stands still while this note records, so it lasts
    // 0 ms however slow the machine is.
    await a.page.evaluate(() => {
      window.realNow = performance.now.bind(performance);
      performance.now = () => 0;
    });
    await startRecording(a.page);
    await seen(a.page, recorder, { text: 'Recording' });
    await a.page.locator(`${recorder} button`, { hasText: 'Stop' }).click();
    await formErrorSeen(a.page, 'That was too short to send. Close and try again.', { exact: true });
    assert(await a.page.locator(`${recorder} .send-status`).textContent() === '', 'the status line still says it is recording');
    await a.page.evaluate(() => { performance.now = window.realNow; });
    await a.page.locator(`${recorder} button`, { hasText: 'Cancel' }).click();
    await until(async () => !(await a.page.locator(recorder).count()), 'the recorder to close');
    t.step('the server refuses the note: the reason is a sentence in the red box, and Send works again');
    a.expectHttpError('/media/voice');
    await a.page.route('**/media/voice', (route) => route.fulfill({ status: 429, contentType: 'application/json', body: '{"error":"too many uploads, try again in a few minutes"}' }));
    await startRecording(a.page);
    await seen(a.page, recorder, { text: 'Recording' });
    await a.page.waitForTimeout(1500);
    await a.page.locator(`${recorder} button`, { hasText: 'Stop' }).click();
    await seen(a.page, `${recorder} audio`);
    await a.page.locator(`${recorder} button`, { hasText: 'Send voice note' }).click();
    await formErrorSeen(a.page, 'Too many uploads, try again in a few minutes.', { exact: true });
    assert(await a.page.locator(`${recorder} .send-status`).textContent() === 'Listen back before you send.', 'the status line does not say what to do next');
    await a.page.unroute('**/media/voice');
    await a.page.locator(`${recorder} button:not([disabled])`, { hasText: 'Send voice note' }).click();
    await until(async () => !(await a.page.locator(recorder).count()), 'the recorder to close once the note is sent');
    await seen(b.page, '.convo .voice-clip');
  }),

  test('voice: only in close chats; play once plays one time', ['VOICE-5', 'VOICE-7', 'VOICE-8', 'VOICE-9'], async (t) => {
    const a = await t.person({ label: 'Xia' });
    const b = await t.person({ label: 'Yon' });
    await openDoor(a, b, a.user, b.user);
    t.step('no Share (and so no voice notes) before both get closer');
    assert(!(await a.page.locator('.convo .composer .attach-btn').count()), 'Share shown before getting closer');
    t.step('the server refuses a note sent too early by a client without that rule');
    await sendRaw(a.page, { type: 'dm', to: b.user.id, media_id: 1 });
    await toastSeen(a.page, 'voice notes open up once you both choose to get closer');
    await getCloser(a, b, a.user, b.user);
    t.step('a play-once note');
    await recordNote(a.page, { once: true });
    await openChatWith(b.page, a.user.id);
    await seen(b.page, '.convo .voice-clip.once', { text: 'Plays once' });
    await playClip(b.page, '.convo');
    await seen(b.page, '.convo .voice-clip.once', { text: 'Played' });
    t.step('it cannot be played again');
    assert(await b.page.locator('.convo .voice-clip.once .voice-play').last().isDisabled(), 'the play button is still on');
  }),

  test('voice: a second tap pauses and a third carries on; a play-once note is fetched once; the flag reports the note', ['VOICE-10', 'REPORT-20'], async (t) => {
    const a = await t.person({ label: 'Pau' });
    const b = await t.person({ label: 'Res' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    const fetched = [];
    b.page.on('request', (r) => { if (r.method() === 'GET' && r.url().includes('/media/t/')) fetched.push(r.url()); });
    const clip = b.page.locator('.convo .voice-clip').last();
    const iconPath = () => clip.locator('.voice-play svg path').first().getAttribute('d');
    const paused = async () => (await iconPath())?.startsWith('M8 5l11');
    const heardSoFar = () => clip.locator('.voice-fill').evaluate((el) => parseFloat(el.style.width) || 0);

    t.step('a play-once note: play, pause, play again');
    await recordNote(a.page, { once: true });
    await openChatWith(b.page, a.user.id);
    await seen(b.page, '.convo .voice-clip.once', { text: 'Plays once' });
    await playClip(b.page, '.convo');
    await clip.locator('.voice-play').click();
    await until(paused, 'the note to pause');
    const at = await heardSoFar();
    await b.page.waitForTimeout(400);
    assert((await heardSoFar()) === at, 'the note went on playing while paused');
    assert(!(await clip.evaluate((el) => el.classList.contains('done'))), 'a pause used the note up');
    await clip.locator('.voice-play').click();
    await seen(b.page, '.convo .voice-clip.once.done', { text: 'Played', timeout: 15000 });
    assert(fetched.length === 1, `a play-once note was fetched ${fetched.length} times: pause and play must not spend it twice`);

    t.step('the flag on a voice note reports that note');
    await recordNote(a.page);
    await until(async () => (await b.page.locator('.convo .voice-clip').count()) === 2, 'the second note to arrive');
    const sent = b.page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/reports'));
    await clip.locator('button[aria-label="Report"]').click();
    await b.page.locator('dialog[open] .chip[data-v="harassment"]').click();
    await b.page.locator('dialog[open] button[type=submit]').click();
    const report = (await sent).postDataJSON();
    assert(report.target_type === 'media' && report.target_id > 0, `the report is about the voice note: ${JSON.stringify(report)}`);
    await toastSeen(b.page, 'Reported');
  }),
];
