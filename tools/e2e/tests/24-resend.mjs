// Sending a photo of mine again (web/media/resend.js): from the photo to
// another close chat, and from my gallery, the photos I sent, kept in
// this browser (web/media/gallery.js). A photo someone sent me can never
// be passed on. Each test runs at laptop size and at phone size: the
// buttons sit in different places on the two.

import { assert, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { getCloser, leaveDrift, openChatFromList, openDoor, openShare, pickSharePhoto, waitLive } from '../lib/drift.mjs';
import { photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const sendSheet = 'dialog[open] .send-sheet';
const again = 'dialog[open] .resend-sheet';
const photos = (page, peerId, side) => page.locator(`.convo[data-peer="${peerId}"] .msg${side} .shot-btn, .convo[data-peer="${peerId}"] .msg${side} .once-bubble`);

// galleryCount is how many photos this browser keeps, read from its own
// database, so the test sees what would be there after the tab closes.
const galleryCount = (page) => page.evaluate(() => new Promise((resolve, reject) => {
  const open = indexedDB.open('drift-gallery');
  open.onerror = () => reject(open.error);
  open.onsuccess = () => {
    const db = open.result;
    if (!db.objectStoreNames.contains('photos')) { db.close(); resolve(0); return; }
    const count = db.transaction('photos').objectStore('photos').count();
    count.onsuccess = () => { db.close(); resolve(count.result); };
    count.onerror = () => reject(count.error);
  };
}));

// showChat brings the chat with userId on screen. A phone shows one pane:
// a chat that is open covers the Chats list, so first go back from it.
async function showChat(page, userId) {
  if (await page.locator(`.convo[data-peer="${userId}"]`).isVisible()) return;
  const back = page.locator('.convo-head button[aria-label="Back"]');
  if (await back.isVisible()) await back.click();
  await openChatFromList(page, userId);
}

const openPhoto = async (page) => (await openShare(page)).locator('[data-key="attach-photo"]').click();

const sendAgainTest = (size, phone) => test(`resend ${size}: my photo goes to another close chat; theirs cannot be passed on`, ['RESEND-1', 'RESEND-2', 'RESEND-3', 'RESEND-6'], async (t) => {
  const a = await t.person({ label: 'Ada', phone });
  const b = await t.person({ label: 'Bo', phone });
  const c = await t.person({ label: 'Cy' });
  const d = await t.person({ label: 'Di' });
  await openDoor(a, b, a.user, b.user);
  await getCloser(a, b, a.user, b.user);
  await openDoor(a, c, a.user, c.user);
  await getCloser(a, c, a.user, c.user);
  await openDoor(a, d, a.user, d.user); // open, but not close

  t.step('with an empty gallery, Photo opens the phone picker as it always did');
  await showChat(a.page, b.user.id);
  await pickSharePhoto(a.page, photoFile(61));
  await a.page.locator(`${sendSheet} button:not([disabled])`, { hasText: 'Send photo' }).click({ timeout: 20000 });
  await until(async () => (await photos(a.page, b.user.id, '.mine').count()) === 1, 'my photo in the chat');
  await until(async () => (await photos(b.page, a.user.id, ':not(.mine)').count()) === 1, 'the photo to reach Bo');

  t.step('my photo has "Send to someone else"; theirs does not (RESEND-1, RESEND-6)');
  const mine = a.page.locator(`.convo[data-peer="${b.user.id}"] .msg.mine`).filter({ has: a.page.locator('.shot-btn, .once-bubble') });
  const again1 = mine.locator('[aria-label="Send to someone else"]');
  assert(await again1.count() === 1, 'my photo has no Send to someone else');
  const box = await again1.boundingBox();
  const view = a.page.viewportSize();
  assert(box && box.x >= 0 && box.x + box.width <= view.width, `Send to someone else is off the ${size} screen: ${JSON.stringify(box)}`);
  assert(!(await b.page.locator('.convo [aria-label="Send to someone else"]').count()), 'a photo someone sent me can be passed on');

  t.step('the sheet lists close chats to tick, and greys the chat that is not close (RESEND-2)');
  await again1.click();
  await seen(a.page, `${again} .pick-row`, { text: c.user.name });
  await seen(a.page, `${again} .pick-row.off`, { text: d.user.name });
  assert(!(await a.page.locator(`${again} .pick-row`, { hasText: b.user.name }).count()), 'the chat the photo is already in is offered');
  assert(await a.page.locator(`${again} .actions .primary`).isDisabled(), 'Send is on with nobody ticked');
  assert(await a.page.locator(`${again} input.switch`).isChecked(), 'Open once does not start on');

  t.step('ticking Cy and sending: Cy gets a photo of their own (RESEND-3)');
  await a.page.locator(`${again} .pick-row`, { hasText: c.user.name }).locator('input').check();
  await a.page.locator(`${again} .actions .primary`, { hasText: `Send to ${c.user.name}` }).click();
  await unseen(a.page, again);
  await toastSeen(a.page, `Photo sent to ${c.user.name}.`);
  await showChat(c.page, a.user.id);
  await until(async () => (await photos(c.page, a.user.id, ':not(.mine)').count()) === 1, 'the photo to reach Cy');
});

const galleryTest = (size, phone) => test(`resend ${size}: my gallery is kept in this browser until I remove it or leave`, ['RESEND-4', 'RESEND-5', 'RESEND-7', 'RESEND-8', 'RESEND-9', 'RESEND-10'], async (t) => {
  const a = await t.person({ label: 'Ada', phone });
  const b = await t.person({ label: 'Bo' });
  await openDoor(a, b, a.user, b.user);
  await getCloser(a, b, a.user, b.user);
  const got = () => photos(b.page, a.user.id, ':not(.mine)').count();

  t.step('a photo I send is kept on this device (RESEND-7)');
  await showChat(a.page, b.user.id);
  await pickSharePhoto(a.page, photoFile(62));
  await a.page.locator(`${sendSheet} button:not([disabled])`, { hasText: 'Send photo' }).click({ timeout: 20000 });
  await until(async () => (await got()) === 1, 'the photo to reach Bo');
  await until(async () => (await galleryCount(a.page)) === 1, 'the photo to be kept in the browser');

  t.step('the gallery is still there after the page is loaded again (RESEND-8)');
  await a.page.reload();
  await waitLive(a.page);
  await showChat(a.page, b.user.id);
  await openPhoto(a.page);
  await seen(a.page, `${again} .strip .strip-tile[aria-pressed="true"]`);
  await seen(a.page, `${again} .fine`, { text: 'kept on this device only' });
  const sheetBox = await a.page.locator(again).boundingBox();
  assert(sheetBox.x >= 0 && sheetBox.x + sheetBox.width <= a.page.viewportSize().width, `the gallery sheet is wider than the ${size} screen`);

  t.step('Send this one sends it here, and adds no second copy to the gallery (RESEND-4)');
  await a.page.locator(`${again} button`, { hasText: 'Send this one' }).click();
  await unseen(a.page, again);
  await until(async () => (await got()) === 2, 'the photo from the gallery to reach Bo');
  assert(await galleryCount(a.page) === 1, 'a photo sent from the gallery was kept twice');

  t.step('Choose a new photo still opens the picker (RESEND-5)');
  await openPhoto(a.page);
  const picking = a.page.waitForEvent('filechooser');
  await a.page.locator(`${again} button`, { hasText: 'Choose a new photo' }).click();
  await picking;
  await unseen(a.page, again);

  t.step('Remove from this device takes the photo out of the gallery (RESEND-9)');
  await pickSharePhoto(a.page, photoFile(63));
  await a.page.locator(`${sendSheet} button:not([disabled])`, { hasText: 'Send photo' }).click({ timeout: 20000 });
  await until(async () => (await galleryCount(a.page)) === 2, 'the second photo to be kept');
  await openPhoto(a.page);
  await until(async () => (await a.page.locator(`${again} .strip-tile`).count()) === 2, 'two photos in the gallery');
  await a.page.locator(`${again} button`, { hasText: 'Remove from this device' }).click();
  await until(async () => (await a.page.locator(`${again} .strip-tile`).count()) === 1, 'one photo left in the sheet');
  await until(async () => (await galleryCount(a.page)) === 1, 'one photo left in the browser');
  await a.page.keyboard.press('Escape');

  t.step('Leave Drift removes the gallery from this device (RESEND-10)');
  await leaveDrift(a.page);
  await until(async () => (await galleryCount(a.page)) === 0, 'the gallery to be emptied by Leave');
});

export default [
  sendAgainTest('laptop', false), sendAgainTest('phone', true),
  galleryTest('laptop', false), galleryTest('phone', true),
];
