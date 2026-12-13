// Voice calls between two people who both chose to get closer
// (web/room/call.js). The suite's browsers have fake microphones
// (--use-fake-device-for-media-stream), so a real peer-to-peer
// connection forms and real audio flows between the two pages.

import { assert, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { dialogOpen, getCloser, openChatFromList, openDoor, openMe } from '../lib/drift.mjs';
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
    // Cancel is a white circle with a black icon (black and white only).
    const endColours = await a.page.locator('#call-screen .call-round.end').evaluate((el) => [getComputedStyle(el).backgroundColor, getComputedStyle(el).color]);
    assert(endColours.join() === 'rgb(0, 0, 0),rgb(255, 255, 255)', `Cancel in the light island is white on black, not ${endColours}`);
    await seen(b.page, '#call-screen', { text: 'Voice call' });
    // CALL-2: the ring shows in the island with the notes, inside the top
    // bar, not over the page. Ben can go on typing under it, and the ring
    // takes no keys from him.
    const pill = await b.page.locator('#toasts > #call-screen').boundingBox();
    const bar = await b.page.locator('.topbar').boundingBox();
    assert(pill.y >= bar.y && pill.y + pill.height <= bar.y + bar.height, `the ring sits inside the top bar: ${JSON.stringify(pill)} in ${JSON.stringify(bar)}`);
    const brand = await b.page.locator('.topbar .brand').boundingBox();
    const centre = pill.x + pill.width / 2;
    assert(Math.abs(centre - bar.width / 2) <= 2 && pill.x >= brand.x + brand.width, `the ring is in the middle of the bar and clear of the Drift name: ${JSON.stringify(pill)}`);
    const pillColours = await b.page.locator('#call-screen').evaluate((el) => [getComputedStyle(el).backgroundColor, getComputedStyle(el).color]);
    assert(pillColours.join() === 'rgb(255, 255, 255),rgb(0, 0, 0)', `the island is black on white, not ${pillColours}`);
    await b.page.locator('#dm-input').fill('one sec');
    assert((await b.page.locator('#dm-input').inputValue()) === 'one sec', 'Ben types under the ring');
    await b.page.locator('#dm-input').fill('');
    // Beside Answer, Decline is an outline: the two never look alike.
    const declineFill = await b.page.locator('#call-screen .call-round.end').evaluate((el) => getComputedStyle(el).backgroundColor);
    assert(declineFill === 'rgba(0, 0, 0, 0)', `Decline beside Answer has no fill, not ${declineFill}`);
    await b.page.locator('#call-screen .call-round.end').click();
    await unseen(a.page, '#call-screen');
    await seen(a.page, '.call-line', { text: `${b.user.name} could not take the call` });

    // Then a real call: time from the tap to both pages live.
    const start = Date.now();
    await phone(a, b.user).click();
    await b.page.locator('#call-screen .call-round.go').click();
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call' });
    // Under the pointer the hang-up button keeps its fill and its black
    // icon stays readable (F160): the hover wash for icon buttons once
    // won, a black icon on a black button.
    const hangUp = a.page.locator('.call-bar .end');
    await hangUp.hover();
    const hovered = await hangUp.evaluate((el) => [getComputedStyle(el).backgroundColor, getComputedStyle(el).color]);
    assert(hovered.join() === 'rgb(217, 217, 217),rgb(0, 0, 0)', `the hang-up button under the pointer is black on light grey, not ${hovered}`);
    await a.page.mouse.move(0, 0);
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

  test('call: a third person rings someone on a call', ['CALL-12'], async (t) => {
    const a = await t.person({ label: 'Ana' });
    const b = await t.person({ label: 'Ben' });
    const c = await t.person({ label: 'Cy' });
    // Cy first, so the chat Ana is left looking at is the one with Ben.
    await openDoor(c, a, c.user, a.user);
    await getCloser(c, a, c.user, a.user);
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);

    await phone(a, b.user).click();
    await b.page.locator('#call-screen .call-round.go').click();
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call' });

    t.step('the ring is turned away, and the call goes on untouched');
    await phone(c, a.user).click();
    await until(async () => (await c.page.locator(`.convo[data-peer="${a.user.id}"] .call-line`, { hasText: `${a.user.name} could not take the call` }).count()) > 0, 'Cy reads that Ana could not take the call');
    await unseen(a.page, '#call-screen');
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call' });
    assert(await hearsAudio(a) && await hearsAudio(b), 'the first call still has sound both ways');

    t.step('Ana finds the missed call in her chat with Cy');
    await a.page.locator('.call-bar .end').click();
    for (const p of [a, b]) await seen(p.page, '.call-line', { text: 'Voice call, 1 min' });
    await openChatFromList(a.page, c.user.id);
    await seen(a.page, `.convo[data-peer="${c.user.id}"] .call-line`, { text: `Missed call from ${c.user.name}` });
  }),

  test('call: another microphone and speaker, picked during the call', ['CALL-13', 'CALL-14', 'CALL-15', 'CALL-17'], async (t) => {
    const a = await t.person({ label: 'Mia' });
    const b = await t.person({ label: 'Sol' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    await phone(a, b.user).click();
    await b.page.locator('#call-screen .call-round.go').click();
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call' });
    await until(() => hearsAudio(b), 'Sol hears Mia');

    // The test browser has three fake microphones and three fake speakers.
    const micInUse = () => a.page.evaluate(() => window.__e2e.peers.at(-1).getSenders().find((s) => s.track?.kind === 'audio').track.label);
    const rows = (group) => a.page.locator(`#sound-menu [role="radiogroup"][aria-label="${group}"] .choice`);
    const before = await micInUse();

    t.step('the arrow opens both lists, the device in use marked');
    await a.page.locator('.call-bar .call-sound').click();
    await seen(a.page, '#sound-menu');
    assert((await rows('Microphone').count()) >= 2 && (await rows('Speaker').count()) >= 2, 'the menu lists microphones and speakers');
    assert((await a.page.locator('#sound-menu .choice[aria-checked="true"]').count()) === 2, 'one microphone and one speaker are marked');

    t.step('a tap switches the microphone inside the live call');
    const otherId = await a.page.locator('#sound-menu [role="radiogroup"][aria-label="Microphone"] .choice[aria-checked="false"]').last().getAttribute('data-device');
    const other = a.page.locator(`#sound-menu [role="radiogroup"][aria-label="Microphone"] .choice[data-device="${otherId}"]`);
    const otherName = await other.textContent();
    await other.click();
    await until(async () => (await micInUse()) !== before, 'another microphone on the call');
    assert((await micInUse()) === otherName, `the call uses ${await micInUse()}, not the picked ${otherName}`);
    await until(async () => (await other.getAttribute('aria-checked')) === 'true', 'the picked microphone marked');
    await until(() => hearsAudio(b), 'Sol still hears Mia');
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call' });

    t.step('a tap switches the speaker');
    const speaker = rows('Speaker').last();
    const speakerId = await speaker.getAttribute('data-device');
    await speaker.click();
    await until(() => a.page.evaluate((id) => document.getElementById('call-audio').sinkId === id, speakerId), 'the picked speaker playing the call');

    t.step('Escape closes the list; the next call starts on the same devices');
    await a.page.keyboard.press('Escape');
    await unseen(a.page, '#sound-menu');
    await a.page.locator('.call-bar .end').click();
    for (const p of [a, b]) await seen(p.page, '.call-line', { text: 'Voice call, 1 min' });
    await phone(a, b.user).click();
    await b.page.locator('#call-screen .call-round.go').click();
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call' });
    assert((await micInUse()) === otherName, `the second call uses ${await micInUse()}, not the kept ${otherName}`);
    assert(await a.page.evaluate((id) => document.getElementById('call-audio').sinkId === id, speakerId), 'the second call plays through the kept speaker');

    t.step('a browser that cannot choose a speaker lists microphones only, and says why');
    await a.page.evaluate(() => { delete HTMLMediaElement.prototype.setSinkId; });
    await a.page.locator('.call-bar .call-sound').click();
    await seen(a.page, '#sound-menu .fine', { text: 'Your phone picks the speaker' });
    assert((await rows('Speaker').count()) === 0 && (await rows('Microphone').count()) >= 2, 'microphones only');
    await a.page.keyboard.press('Escape');
    await a.page.locator('.call-bar .end').click();
  }),

  test('call: an unplugged microphone hands the call to another one', ['CALL-16'], async (t) => {
    const a = await t.person({ label: 'Ida' });
    const b = await t.person({ label: 'Lev' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    await phone(a, b.user).click();
    await b.page.locator('#call-screen .call-round.go').click();
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call' });
    await until(() => hearsAudio(b), 'Lev hears Ida');

    // A browser says a device is gone by ending its track, so the test
    // ends the track the call is sending.
    t.step('the microphone in use goes away');
    const sent = () => a.page.evaluate(() => {
      const { track } = window.__e2e.peers.at(-1).getSenders().find((s) => s.track?.kind === 'audio');
      return { id: track.id, state: track.readyState };
    });
    const before = await sent();
    await a.page.evaluate(() => {
      const { track } = window.__e2e.peers.at(-1).getSenders().find((s) => s.track?.kind === 'audio');
      track.stop();
      track.dispatchEvent(new Event('ended'));
    });
    await toastSeen(a.page, 'Your microphone was disconnected. Using');
    await until(async () => {
      const now = await sent();
      return now.id !== before.id && now.state === 'live';
    }, 'a live microphone on the call again');
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call' });
    await until(() => hearsAudio(b), 'Lev still hears Ida');
    await a.page.locator('.call-bar .end').click();
  }),

  test('call: a ringtone is picked in Sounds and kept', ['CALL-18'], async (t) => {
    const a = await t.person({ label: 'Ray' });
    await openMe(a.page, 'Sounds');
    const tunes = a.page.locator('[role="radiogroup"][aria-label="Ringtone"] .choice');
    await until(async () => (await tunes.count()) === 3, 'three ringtones');
    assert((await a.page.locator('.choice[data-tune="drift"]').getAttribute('aria-checked')) === 'true', 'Drift is the ringtone to start with');
    await a.page.locator('.choice[data-tune="bell"]').click();
    await until(async () => (await a.page.locator('.choice[data-tune="bell"]').getAttribute('aria-checked')) === 'true', 'Bell marked');
    assert((await a.page.locator('.choice[aria-checked="true"]').count()) === 1, 'one ringtone marked');
    await a.page.reload();
    await openMe(a.page, 'Sounds');
    await until(async () => (await a.page.locator('.choice[data-tune="bell"]').getAttribute('aria-checked')) === 'true', 'Bell kept after a reload');
  }),

  test('call: the Voice calls switch hides the phone and refuses rings', ['CALL-11', 'CARD-19'], async (t) => {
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

  test('call: Cancel on my ring, keys in the ring, Mute, and the sound menu on a resize', ['CALL-20', 'CALL-21', 'CALL-22', 'CALL-23'], async (t) => {
    const a = await t.person({ label: 'Mut' });
    const b = await t.person({ label: 'Key' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    const ringGone = async () => { for (const p of [a, b]) await unseen(p.page, '#call-screen'); };

    t.step('Cancel on my own ring stops theirs');
    await phone(a, b.user).click();
    await seen(b.page, '#call-screen', { text: 'Voice call' });
    await a.page.locator('#call-screen .call-round.end').click();
    await ringGone();

    t.step('a key pressed in the message box leaves the ring alone; Escape in the ring declines');
    await phone(a, b.user).click();
    await seen(b.page, '#call-screen', { text: 'Voice call' });
    await b.page.locator('#dm-input').press('Enter');
    await b.page.waitForTimeout(300);
    assert(await b.page.locator('#call-screen').count(), 'Enter in the message box answered or ended the ring');
    assert(!(await b.page.locator('.call-bar').count()), 'Enter in the message box answered the call');
    await b.page.locator('#call-screen .call-round.go').press('Escape');
    await ringGone();

    t.step('Enter on Answer picks up');
    await phone(a, b.user).click();
    await seen(b.page, '#call-screen', { text: 'Voice call' });
    await b.page.locator('#call-screen .call-round.go').press('Enter');
    for (const p of [a, b]) await seen(p.page, '.call-bar', { text: 'On a call', timeout: 30000 });

    t.step('Mute changes in place and keeps the focus; again to unmute');
    const mute = a.page.locator('.call-bar .call-mute');
    await mute.click();
    await seen(a.page, '.call-bar .call-mute[aria-pressed="true"]');
    assert(await a.page.evaluate(() => document.activeElement?.classList.contains('call-mute')), 'Mute lost the focus');
    assert(await a.page.locator('.call-bar', { hasText: 'On a call' }).count(), 'the call ended on Mute');
    await mute.click();
    await seen(a.page, '.call-bar .call-mute[aria-pressed="false"]');

    t.step('the sound menu closes when the window changes size');
    await a.page.locator('.call-bar .call-sound').click();
    await seen(a.page, '#sound-menu');
    const size = a.page.viewportSize();
    await a.page.setViewportSize({ width: size.width - 120, height: size.height - 80 });
    await unseen(a.page, '#sound-menu');
    await a.page.locator('.call-bar .end').click();
    for (const p of [a, b]) await until(async () => (await p.page.locator('.call-bar').count()) === 0, 'the call ends');
  }),
];
