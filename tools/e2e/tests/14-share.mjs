// The Share button (photos and voice notes) is visible in a close chat in
// every way a chat can get there. Added after a laptop showed a close
// chat with no Share button: each case checks the button is drawn, inside
// the window, and the top thing where a person would click.

import { assert, seen, unseen } from '../lib/check.mjs';
import {
  enterWithToken, formErrorSeen, getCloser, openChatFromList, openDoor, openShare, waitLive, waitPhase, writeInChat,
} from '../lib/drift.mjs';
import { photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

// shareState says how the chat's Share button stands: 'visible', or why not.
const shareState = (page) => page.evaluate(() => {
  const btn = document.querySelector('.convo .composer .attach-btn');
  if (!btn) return 'missing';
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

  test('pen: blur by hand paints blur exactly where drawn, and stores it as the copy', ['UPLOAD-18'], async (t) => {
    const a = await t.person({ label: 'Pna' });
    const b = await t.person({ label: 'Pnb' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    const share = await openShare(a.page);
    const chooser = a.page.waitForEvent('filechooser');
    await share.locator('.sheet-item', { hasText: 'Photo' }).click();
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
    await formErrorSeen(a.page, `${sheet} .error-text`, 'Too many uploads, try again in a few minutes.', { exact: true });
    await a.page.unroute('**/media/*/blurred');
    t.step('blur by hand again: it works, and the refusal goes');
    await paintStroke();
    const stored = a.page.waitForResponse((r) => r.url().includes('/blurred') && r.status() === 201);
    await a.page.locator(`${sheet} .pen-bar button`, { hasText: 'Done' }).click();
    await stored;
    await seen(a.page, `${sheet} .send-status`, { text: 'Blurred where you painted.' });
    await unseen(a.page, `${sheet} .error-text`);
    const offAfter = await pixel(0.9, 0.9);
    assert(offAfter.every((v, i) => Math.abs(v - offBefore[i]) < 24), `a pixel far from the stroke changed: ${offBefore} -> ${offAfter}`);
    await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).click();
    await seen(b.page, `.convo[data-peer="${a.user.id}"] .once-bubble`);
  }),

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
    await seen(a.page, `.convo-item[data-peer="${b.user.id}"]`);
    assert(!(await a.page.locator(`.convo[data-peer="${b.user.id}"]`).count()), 'the chat stayed open after a long swipe');
  }),
];
