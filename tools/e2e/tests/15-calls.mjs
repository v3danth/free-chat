// Voice calls between two people who both chose to get closer
// (web/room/call.js). The suite's browsers have fake microphones
// (--use-fake-device-for-media-stream), so a real peer-to-peer
// connection forms and real audio flows between the two pages.

import { assert, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { dialogOpen, getCloser, openDoor, openMe } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const phone = (p, peer) => p.page.locator(`.convo[data-peer="${peer.id}"] .call-btn`);

// hearsAudio says whether the page is playing a live audio track from the
// other side.
const hearsAudio = (p) => p.page.evaluate(() => {
  const tracks = document.getElementById('call-audio')?.srcObject?.getAudioTracks() ?? [];
  return tracks.some((track) => track.readyState === 'live');
});

export default [
  test('call: two close people talk', ['CALL-1', 'CALL-2', 'CALL-3', 'CALL-4', 'CALL-5', 'CALL-8'], async (t) => {
    const a = await t.person({ label: 'Cal' });
    const b = await t.person({ label: 'Dee' });
    await openDoor(a, b, a.user, b.user);
    assert(await phone(a, b.user).count() === 0, 'no phone before both got closer');
    await getCloser(a, b, a.user, b.user);

    // Decline first.
    await phone(a, b.user).click();
    await seen(a.page, '#call-screen', { text: 'Ringing...' });
    // v2.css turns --danger white; hanging up must stay a red circle.
    const endColour = await a.page.locator('#call-screen .call-round.end').evaluate((el) => getComputedStyle(el).backgroundColor);
    assert(endColour === 'rgb(255, 107, 97)', `the hang-up circle is red, not ${endColour}`);
    await seen(b.page, '#call-screen', { text: 'Voice only' });
    await b.page.locator('#call-screen .call-round.end').click();
    await unseen(a.page, '#call-screen');
    await seen(a.page, '.call-line', { text: `${b.user.name} could not take the call` });

    // Then a real call: time from the tap to both pages live.
    const start = Date.now();
    await phone(a, b.user).click();
    await b.page.locator('#call-screen .call-round.go').click();
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call' });
    const setupMs = Date.now() - start;
    console.log(`call setup: ${setupMs} ms (tap to both live, same machine)`);
    await until(() => hearsAudio(a), 'Cal hears Dee');
    await until(() => hearsAudio(b), 'Dee hears Cal');

    // The chat stays usable during the call.
    await b.page.locator('.call-bar .call-mute').click();
    await seen(b.page, '.call-bar .call-mute[aria-pressed="true"]');
    assert(await b.page.evaluate(() => document.activeElement?.classList.contains('call-mute')), 'Mute keeps keyboard focus');

    await b.page.locator('.call-bar .end').click();
    for (const p of [a, b]) {
      await unseen(p.page, '.call-bar');
      await seen(p.page, '.call-line', { text: 'Voice call, 1 min' });
    }
  }),

  test('call: hanging up during the microphone prompt lets the microphone go', ['CALL-1'], async (t) => {
    const a = await t.person({ label: 'Gus' });
    const b = await t.person({ label: 'Ivy' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    // A slow microphone prompt: the stream arrives after Cancel was tapped.
    await a.page.evaluate(() => {
      const real = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
      window.mics = [];
      navigator.mediaDevices.getUserMedia = async (c) => {
        const stream = await real(c);
        window.mics.push(stream);
        await new Promise((r) => setTimeout(r, 800));
        return stream;
      };
    });
    await phone(a, b.user).click();
    await a.page.locator('#call-screen .call-round.end').click();
    await until(() => a.page.evaluate(() => window.mics.length === 1 && window.mics[0].getTracks().every((tr) => tr.readyState === 'ended')), 'the microphone is let go');
  }),

  test('call: a call that cannot connect says so on both sides', ['CALL-9'], async (t) => {
    const a = await t.person({ label: 'Jo' });
    const b = await t.person({ label: 'Kit' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    // No network candidates ever leave either page, as when both sit
    // behind NATs that block a direct call: it never connects.
    for (const p of [a, b]) {
      await p.page.evaluate(() => {
        Object.defineProperty(RTCPeerConnection.prototype, 'onicecandidate', { set() {}, get() { return null; }, configurable: true });
      });
    }
    await phone(a, b.user).click();
    await b.page.locator('#call-screen .call-round.go').click();
    for (const p of [a, b]) await seen(p.page, '.call-line', { text: 'The call could not connect', timeout: 50000 });
    for (const p of [a, b]) await unseen(p.page, '.call-bar');
  }),

  test('call: a first try that fails connects on the automatic retry', ['CALL-10'], async (t) => {
    const a = await t.person({ label: 'Lea' });
    const b = await t.person({ label: 'Max' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    // Candidates from the first round never leave either page, as when a
    // new .local name cannot be looked up yet; the ICE restart's round has
    // a new usernameFragment and goes through.
    for (const p of [a, b]) {
      await p.page.evaluate(() => {
        const real = Object.getOwnPropertyDescriptor(RTCPeerConnection.prototype, 'onicecandidate');
        Object.defineProperty(RTCPeerConnection.prototype, 'onicecandidate', {
          configurable: true,
          get() { return real.get.call(this); },
          set(handler) {
            real.set.call(this, (e) => {
              const frag = e.candidate?.usernameFragment;
              this.firstFrag ??= frag;
              if (frag && frag === this.firstFrag) return;
              handler(e);
            });
          },
        });
      });
    }
    await phone(a, b.user).click();
    await b.page.locator('#call-screen .call-round.go').click();
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call', timeout: 40000 });
    await a.page.locator('.call-bar .end').click();
    for (const p of [a, b]) await seen(p.page, '.call-line', { text: 'Voice call, 1 min' });
  }),

  test('call: the Voice calls switch hides the phone and refuses rings', ['CALL-11'], async (t) => {
    const a = await t.person({ label: 'Ned' });
    const b = await t.person({ label: 'Ola' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    await openMe(b.page, 'My card');
    await dialogOpen(b.page, 'My card');
    await b.page.locator('dialog[open] .switch-row', { hasText: 'Voice calls' }).locator('input').uncheck();
    await toastSeen(b.page, 'Saved');
    await b.page.keyboard.press('Escape');
    await until(async () => (await phone(b, a.user).count()) === 0, 'Ola has no phone with calls off');
    await phone(a, b.user).click();
    await toastSeen(a.page, 'They do not take calls.');
    await unseen(a.page, '#call-screen');
  }),

  test('call: both ring at once and still talk', ['CALL-1', 'CALL-3'], async (t) => {
    const a = await t.person({ label: 'Eli' });
    const b = await t.person({ label: 'Fay' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    // One side keeps its call, the other's page takes the ring; nobody
    // reads "could not take the call".
    await Promise.all([phone(a, b.user).click(), phone(b, a.user).click()]);
    const [keeper, taker] = a.user.id < b.user.id ? [a, b] : [b, a];
    await taker.page.locator('#call-screen .call-round.go').click();
    for (const p of [keeper, taker]) await seen(p.page, '.call-bar', { text: 'On a call' });
    for (const p of [keeper, taker]) assert(await p.page.locator('.call-line').count() === 0, 'no declined line after both rang');
    await keeper.page.locator('.call-bar .end').click();
    for (const p of [keeper, taker]) await seen(p.page, '.call-line', { text: 'Voice call, 1 min' });
  }),
];
