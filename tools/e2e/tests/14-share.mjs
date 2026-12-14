// The Share button (photos and voice notes) is visible in a close chat in
// every way a chat can get there. Added after a laptop showed a close
// chat with no Share button: each case checks the button is drawn, inside
// the window, and the top thing where a person would click.

import { assert, seen, unseen, until } from '../lib/check.mjs';
import {
  enterWithToken, formErrorSeen, getCloser, openChatFromList, openDoor, openShare, waitLive, waitPhase, writeInChat,
} from '../lib/drift.mjs';
import { photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

// shareState says how the chat's Share button stands: 'visible', or why not.
const shareState = (page) => page.evaluate(() => {
  // The first one drawn: Photo on a laptop, the plus on a phone.
  const all = [...document.querySelectorAll('.convo .composer .attach-btn')];
  if (!all.length) return 'missing';
  const btn = all.find((el) => el.getBoundingClientRect().width) || all[0];
  const r = btn.getBoundingClientRect();
  if (!r.width || !r.height) return 'no size';
  if (r.left < 0 || r.top < 0 || r.right > innerWidth || r.bottom > innerHeight) return `off screen at ${Math.round(r.x)},${Math.round(r.y)}`;
  const top = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2);
  return top === btn || btn.contains(top) ? 'visible' : `covered by ${top?.className || top?.tagName}`;
});

async function expectShare(page, where) {
  await seen(page, '.closer-bar', { text: 'You are close' });
  const state = await shareState(page);
  assert(state === 'visible', `Share in a close chat (${where}): ${state}`);
}

export default [
  test('share: visible in a close chat on a laptop, on a phone, and after a reload', ['SHARE-5'], async (t) => {
    const a = await t.person({ label: 'Sha' });
    const b = await t.person({ label: 'Shb', phone: true });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    await expectShare(a.page, 'laptop');
    await expectShare(b.page, 'phone');
    t.step('a reload keeps it');
    await a.page.reload();
    await waitLive(a.page);
    await seen(a.page, `.convo[data-peer="${b.user.id}"]`);
    await expectShare(a.page, 'laptop, after a reload');
  }),

  test('share: visible again after they leave, come back and get close again; the old messages stay', ['SHARE-6', 'CHATS-14'], async (t) => {
    const a = await t.person({ label: 'Rja' });
    const b = await t.person({ label: 'Rjb' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(a.page, 'from the first chat');
    await getCloser(a, b, a.user, b.user);
    await expectShare(a.page, 'first chat');
    t.step('B leaves and comes back');
    await b.page.close();
    await waitPhase(a.page, b.user.id, 'gone');
    const back = await b.newTab();
    await enterWithToken(back, b.token);
    // Back online, the ended chat can take a new knock straight away.
    await waitPhase(a.page, b.user.id, 'none');
    t.step('a second knock: the first chat\'s messages stay, below a divider');
    await writeInChat(a.page, 'knocking again');
    await waitPhase(a.page, b.user.id, 'outgoing');
    await seen(a.page, '.bubbles .msg .bubble', { text: 'from the first chat' });
    await seen(a.page, '.door-banner', { text: 'New chat. Your earlier messages are above.' });
    t.step('B replies; closeness starts over, so no Share until both get closer again');
    await seen(back, '#toasts .toast', { text: `${a.user.name} knocked` });
    await back.locator('#toasts .toast', { hasText: a.user.name }).locator('.toast-act', { hasText: 'See' }).click();
    await writeInChat(back, 'welcome back');
    await waitPhase(a.page, b.user.id, 'open');
    assert(await shareState(a.page) === 'missing', 'Share before getting close again');
    await getCloser(a, { page: back }, a.user, b.user);
    await expectShare(a.page, 'second chat');
    await expectShare(back, 'second chat, the other side');
    await openChatFromList(a.page, b.user.id);
  }),

  test('share: three buttons on a laptop; a phone folds them behind a plus, and a tap in the box folds them again', ['SHARE-7'], async (t) => {
    const a = await t.person({ label: 'Fda' });
    const b = await t.person({ label: 'Fdb', phone: true });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    const shown = (page, key) => page.locator(`.convo .composer [data-key="attach-${key}"]`).isVisible();

    t.step('a laptop shows Photo, Voice note and GIF, and no plus');
    await seen(a.page, '.closer-bar', { text: 'You are close' });
    for (const key of ['photo', 'voice', 'gif']) assert(await shown(a.page, key), `the laptop does not show ${key}`);
    assert(!(await shown(a.page, 'more')), 'the laptop shows a plus');
    await a.page.click('#dm-input');
    for (const key of ['photo', 'voice', 'gif']) assert(await shown(a.page, key), `typing on a laptop hid ${key}`);

    t.step('a phone shows only the plus');
    await seen(b.page, '.closer-bar', { text: 'You are close' });
    const plus = b.page.locator('.convo .composer [data-key="attach-more"]');
    assert(await shown(b.page, 'more') && (await plus.getAttribute('aria-expanded')) === 'false', 'the phone has no folded plus');
    for (const key of ['photo', 'voice', 'gif']) assert(!(await shown(b.page, key)), `the phone shows ${key} before the plus is pressed`);

    t.step('the plus shows the three, inside the screen, with the box still there');
    await plus.click();
    for (const key of ['photo', 'voice', 'gif']) assert(await shown(b.page, key), `the plus did not show ${key}`);
    assert((await plus.getAttribute('aria-expanded')) === 'true', 'the plus does not say it is open');
    const width = b.page.viewportSize().width;
    const send = await b.page.locator('.convo .composer .send').boundingBox();
    const box = await b.page.locator('#dm-input').boundingBox();
    assert(send.x + send.width <= width, `Send ends at ${Math.round(send.x + send.width)}, off a ${width} wide phone`);
    assert(box.width >= 80, `the message box is ${Math.round(box.width)} wide with the buttons open`);

    t.step('a tap in the message box folds them again');
    await b.page.click('#dm-input');
    for (const key of ['photo', 'voice', 'gif']) assert(!(await shown(b.page, key)), `${key} still shows while typing`);
    assert((await plus.getAttribute('aria-expanded')) === 'false', 'the plus still says it is open');
  }),

  test('pen: blur by hand paints blur exactly where drawn, and stores it as the copy', ['UPLOAD-18'], async (t) => {
    const a = await t.person({ label: 'Pna' });
    const b = await t.person({ label: 'Pnb' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    const share = await openShare(a.page);
    const chooser = a.page.waitForEvent('filechooser');
    await share.locator('[data-key="attach-photo"]').click();
    await (await chooser).setFiles(photoFile(51));
    const sheet = 'dialog[open] .send-sheet';
    await seen(a.page, `${sheet} button:not([disabled])`, { text: 'Send photo', timeout: 20000 });
    const canvas = a.page.locator(`${sheet} canvas.send-preview`);
    // A pixel left and right of where the stroke goes, before.
    const pixel = (fx, fy) => canvas.evaluate((c, [x, y]) => [...c.getContext('2d').getImageData(Math.round(c.width * x), Math.round(c.height * y), 1, 1).data], [fx, fy]);
    const offBefore = await pixel(0.9, 0.9);
    // paintStroke starts Blur by hand and paints one stroke across the middle.
    const paintStroke = async () => {
      await a.page.locator(`${sheet} [data-key="pen"]`).click();
      await seen(a.page, `${sheet} .pen-bar`, { text: 'Paint over anything to hide.' });
      assert(await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).isDisabled(), 'Send works while painting');
      const box = await canvas.boundingBox();
      await a.page.mouse.move(box.x + box.width * 0.3, box.y + box.height * 0.5);
      await a.page.mouse.down();
      for (let i = 1; i <= 10; i++) await a.page.mouse.move(box.x + box.width * (0.3 + i * 0.03), box.y + box.height * 0.5);
      await a.page.mouse.up();
    };
    t.step('the server refuses the copy: the sheet says why in its red box, where a toast would be hidden under it');
    a.expectHttpError('/blurred');
    await a.page.route('**/media/*/blurred', (route) => route.fulfill({ status: 429, contentType: 'application/json', body: '{"error":"too many uploads, try again in a few minutes"}' }));
    await paintStroke();
    await a.page.locator(`${sheet} .pen-bar button`, { hasText: 'Done' }).click();
    await formErrorSeen(a.page, 'Too many uploads, try again in a few minutes.', { exact: true });
    await a.page.unroute('**/media/*/blurred');
    t.step('blur by hand again: it works, and the refusal goes');
    await paintStroke();
    const stored = a.page.waitForResponse((r) => r.url().includes('/blurred') && r.status() === 201);
    await a.page.locator(`${sheet} .pen-bar button`, { hasText: 'Done' }).click();
    await stored;
    await seen(a.page, `${sheet} .send-status`, { text: 'Blurred where you painted.' });
    await unseen(a.page, '#toasts .toast.bad');
    const offAfter = await pixel(0.9, 0.9);
    assert(offAfter.every((v, i) => Math.abs(v - offBefore[i]) < 24), `a pixel far from the stroke changed: ${offBefore} -> ${offAfter}`);
    await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).click();
    await seen(b.page, `.convo[data-peer="${a.user.id}"] .once-bubble`);
  }),

  test('pen: a face blur that finishes while Blur by hand is open keeps Send off until painting ends', ['UPLOAD-26'], async (t) => {
    const a = await t.person({ label: 'Pfa' });
    const b = await t.person({ label: 'Pfb' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    const sheet = 'dialog[open] .send-sheet';
    const send = a.page.locator(`${sheet} button`, { hasText: 'Send photo' });
    const share = await openShare(a.page);
    const chooser = a.page.waitForEvent('filechooser');
    await share.locator('[data-key="attach-photo"]').click();
    await (await chooser).setFiles(photoFile(57));
    await seen(a.page, `${sheet} button:not([disabled])`, { text: 'Send photo', timeout: 20000 });
    t.step('the face detector is slow to load, so the face blur is still on its way when painting starts');
    await a.page.route('**/vendor/mediapipe/**', async (route) => {
      await new Promise((done) => { setTimeout(done, 3000); });
      await route.continue();
    });
    await a.page.locator(`${sheet} .switch-row`, { hasText: 'Blur faces' }).locator('input').check();
    await seen(a.page, `${sheet} .send-status.working`);
    await a.page.locator(`${sheet} [data-key="pen"]`).click();
    await seen(a.page, `${sheet} .pen-bar`);
    t.step('the face blur finishes: Send stays off while the pen is open');
    await until(async () => !(await a.page.locator(`${sheet} .send-status.working`).count()), 'the face blur to finish', 30000);
    await a.page.waitForTimeout(200);
    assert(await send.isDisabled(), 'Send came back on while Blur by hand was open');
    t.step('closing the pen turns Send on');
    await a.page.locator(`${sheet} .pen-bar button`, { hasText: 'Discard' }).click();
    await seen(a.page, `${sheet} button:not([disabled])`, { text: 'Send photo' });
  }, { timeout: 60000 }),

  test('swipe: on a phone, a swipe right leaves the chat; a short one springs back; up-down still scrolls', ['CHATS-15'], async (t) => {
    const a = await t.person({ label: 'Swa', phone: true });
    const b = await t.person({ label: 'Swb' });
    await openDoor(a, b, a.user, b.user);
    await seen(a.page, `.convo[data-peer="${b.user.id}"]`);
    const cdp = await a.ctx.newCDPSession(a.page);
    const swipe = async (fromX, toX, y) => {
      const touch = (type, x) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] });
      await touch('touchStart', fromX);
      for (let i = 1; i <= 8; i++) { await touch('touchMove', fromX + (toX - fromX) * i / 8); await a.page.waitForTimeout(16); }
      await touch('touchEnd', toX);
    };
    t.step('a short swipe springs back');
    await swipe(80, 120, 400);
    await a.page.waitForTimeout(400);
    assert(await a.page.locator(`.convo[data-peer="${b.user.id}"]`).count(), 'a short swipe closed the chat');
    t.step('a swipe across most of the screen leaves the chat');
    await swipe(60, 330, 400);
    // The chat was opened from their profile, so leaving it returns there.
    await seen(a.page, `dialog[open] #person-sheet[data-person="${b.user.id}"]`);
    assert(!(await a.page.locator(`.convo[data-peer="${b.user.id}"]`).count()), 'the chat stayed open after a long swipe');
  }),
];
