// Images in a private chat once both got closer (the Lounge is text
// only): Share, the send sheet, failed uploads, blur, the viewer, and
// view-once photos, which every photo sent from the app now is.

import { assert, clearToasts, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  clickBesidePhoto, dialogOpen, exactToastSeen, formErrorSeen, getCloser, openChatFromList, openDoor, openShare, pickSharePhoto,
  pressScreenshotKeys, sendPlainPhoto, sendRaw, uploadAs, viewerPoint,
} from '../lib/drift.mjs';
import { animatedGif, heicPhoto, hugeImage, notAnImage, photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const sheet = 'dialog[open] .send-sheet';
const viewer = 'dialog.lightbox[open]';
const lineCount = (page) => page.locator('.bubbles .msg').count();

// The line under Open once. The server puts the viewer's name on every
// copy of a still photo, but not on a moving GIF (finding F86).
const STILL_ONCE_HELP = 'View once: they can open it one time, for 10 seconds. Screenshots can\'t be blocked on the web, so every copy carries their name.';
const GIF_ONCE_HELP = 'View once: they can open it one time, for 10 seconds. Screenshots can\'t be blocked on the web, and a moving GIF does not carry their name.';
const GIF_KEEP_HELP = 'They can look again: it stays blurred in the chat and shows while held. Screenshots can\'t be blocked on the web, and a moving GIF does not carry their name.';

// onceHelpOf is the line under Open once on the send sheet, once the
// upload is done and the server has said what the picture is.
async function onceHelpOf(page) {
  await seen(page, `${sheet} button:not([disabled])`, { text: 'Send photo', timeout: 20000 });
  return page.locator(`${sheet} > p.fine`).textContent();
}

// MARKED is the viewer's line for a copy that carries the viewer's name.
const MARKED = 'Marked with your name';
const viewerFoot = (page) => page.locator(`${viewer} .viewer-foot`).textContent();

// closeChat makes two people with an open chat in which both got closer,
// so photos and voice notes can be shared.
async function closeChat(t, aLabel, bLabel) {
  const a = await t.person({ label: aLabel });
  const b = await t.person({ label: bLabel });
  await openDoor(a, b, a.user, b.user);
  await getCloser(a, b, a.user, b.user);
  return { a, b };
}

// sendPhoto shares a photo from the chat's Share sheet and sends it, with
// Open once on, as it is by default.
async function sendPhoto(page, file) {
  await pickSharePhoto(page, file);
  const help = await onceHelpOf(page);
  assert(help === STILL_ONCE_HELP, `a still photo's Open once line says "${help}"`);
  assert(await page.locator(`${sheet} .switch-row`, { hasText: 'Open once' }).locator('input').isChecked(), 'Open once is not on by default');
  await page.locator(`${sheet} button`, { hasText: 'Send photo' }).click();
  await unseen(page, sheet);
}

export default [
  test('images: a photo in a close chat, the viewer, and Report photo', [
    'UPLOAD-1', 'UPLOAD-2', 'UPLOAD-6', 'PHOTO-3', 'PHOTO-4', 'PHOTO-5', 'PHOTO-6', 'PHOTO-7', 'PHOTO-13',
    'PHOTO-14', 'PHOTO-17', 'REPORT-1', 'REPORT-5', 'ROOM-11',
  ], async (t) => {
    const { a, b } = await closeChat(t, 'Lin', 'Mo');
    b.expectHttpError('/thumb');
    await b.page.route('**/media/t/**/thumb', (route) => route.abort('failed'));
    // The viewer and Report photo are for photos that are not view once,
    // which only a raw frame sends now.
    await sendPlainPhoto(t.base, a, b.user.id, photoFile(41));
    t.step('mine is never held; a click on the photo keeps the viewer open');
    const mine = await seen(a.page, '.bubbles .msg.mine .shot-btn:not(.veiled)');
    await mine.click();
    await seen(a.page, `${viewer} canvas.viewer-photo`);
    // The server sends the owner the photo as it is, with no name on it.
    assert(!(await viewerFoot(a.page)).includes(MARKED), 'my own photo says it is marked with my name');
    const mid = await viewerPoint(a.page, 'photo');
    await a.page.mouse.click(mid.x, mid.y);
    await never(async () => !(await a.page.locator(viewer).count()), 'a click on the photo closed the viewer');
    const backdrop = await viewerPoint(a.page, 'backdrop');
    await a.page.mouse.click(backdrop.x, backdrop.y);
    await unseen(a.page, viewer);
    await mine.click();
    await clickBesidePhoto(a.page);
    await unseen(a.page, viewer);
    await mine.click();
    await a.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Close' }).click();
    await unseen(a.page, viewer);
    t.step('a thumbnail that cannot load leaves a placeholder');
    const theirs = '.bubbles .msg:not(.mine) .shot-btn';
    await seen(b.page, `${theirs} canvas.shot.broken`);
    await b.page.unroute('**/media/t/**/thumb');
    t.step('Report photo from the viewer; their copy carries my name');
    await b.page.locator(theirs).last().click();
    await seen(b.page, `${viewer} .viewer-foot`, { text: MARKED });
    await b.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Report photo' }).click();
    await dialogOpen(b.page, 'What is wrong?');
    await b.page.locator('dialog[open] .chip', { hasText: 'Nudity' }).click();
    await b.page.locator('dialog[open] button', { hasText: 'Send report' }).click();
    await toastSeen(b.page, 'Thanks. A moderator will look at it.');
    t.step('a photo that cannot load');
    b.expectHttpError('/media/t/');
    await b.page.route('**/media/t/**/full', (route) => route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"image not found"}' }));
    await b.page.locator(theirs).last().click();
    await exactToastSeen(b.page, 'Image not found.');
    await unseen(b.page, viewer);
    t.step('the Lounge refuses a photo sent anyway');
    const up = await uploadAs(t.base, a, photoFile(47));
    await sendRaw(a.page, { type: 'chat', room_id: 1, media_id: up.id });
    // The server's words as a sentence (review note 72).
    await exactToastSeen(a.page, 'Rooms are text only; send photos in a private chat.');
    t.step('a photo that cannot be fetched at all says so in plain words (review note 73)');
    b.expectHttpError('/media/t/');
    await b.page.route('**/media/t/**/full', (route) => route.abort('internetdisconnected'));
    await b.page.locator(theirs).last().click();
    await exactToastSeen(b.page, 'Could not reach Drift. Check your internet connection and try again.');
  }),

  test('images: the same photo over and over mutes the sender', ['PHOTO-18'], async (t) => {
    const { a, b } = await closeChat(t, 'Rae', 'Rio');
    // The app uploads afresh for every photo it sends, so only a client
    // that sends one upload's id again and again can do this.
    const up = await sendPlainPhoto(t.base, a, b.user.id, photoFile(56));
    for (let i = 0; i < 2; i++) await sendRaw(a.page, { type: 'dm', to: b.user.id, media_id: up.id });
    const copies = () => b.page.locator('.bubbles .msg:not(.mine) .shot-btn').count();
    await until(async () => (await copies()) >= 3, 'three copies of the photo');
    t.step('the fourth copy mutes, and never reaches them');
    await sendRaw(a.page, { type: 'dm', to: b.user.id, media_id: up.id });
    await toastSeen(a.page, 'You sent the same message over and over');
    await never(async () => (await copies()) > 3, 'the fourth copy reached them');
  }),

  test('images: Share, failed uploads and Cancel send nothing', ['SHARE-1', 'SHARE-2', 'SHARE-4', 'UPLOAD-3', 'UPLOAD-4', 'UPLOAD-5', 'UPLOAD-7', 'UPLOAD-15'], async (t) => {
    const { a } = await closeChat(t, 'Oto', 'Oya');
    a.expectHttpError('/media/upload');
    const before = await lineCount(a.page);
    t.step('Share is one word button: Photo, Voice note, Cancel');
    const share = await openShare(a.page);
    for (const label of ['Photo', 'Voice note', 'Cancel']) await seen(a.page, 'dialog[open] .sheet-item', { text: label });
    await share.locator('.sheet-item', { hasText: 'Cancel' }).click();
    await unseen(a.page, 'dialog[open] .sheet-list');
    await pickSharePhoto(a.page, notAnImage());
    await exactToastSeen(a.page, 'Only JPEG, PNG, GIF and WebP images are allowed.');
    // A huge photo is shrunk on the phone before upload (UPLOAD_MAX_SIDE),
    // so it now goes through instead of being refused.
    await pickSharePhoto(a.page, hugeImage());
    await seen(a.page, `${sheet} button:not([disabled])`, { text: 'Send photo', timeout: 20000 });
    await a.page.locator(`${sheet} button`, { hasText: 'Cancel' }).click();
    await unseen(a.page, sheet);
    // The server can still refuse a size (a huge GIF is not shrunk): its
    // words are shown and the sheet closes.
    await a.page.route('**/media/upload', (route) => route.fulfill({ status: 413, contentType: 'application/json', body: '{"error":"image is too large"}' }));
    await pickSharePhoto(a.page, photoFile(41));
    await exactToastSeen(a.page, 'Image is too large.');
    await unseen(a.page, sheet);
    await a.page.unroute('**/media/upload');
    await pickSharePhoto(a.page, heicPhoto());
    await toastSeen(a.page, 'HEIC photos are not supported yet. Choose a JPEG or PNG.');
    await a.page.route('**/media/upload', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await pickSharePhoto(a.page, photoFile(42));
    await toastSeen(a.page, 'Something went wrong on our side');
    await a.page.unroute('**/media/upload');
    await pickSharePhoto(a.page, photoFile(43));
    await seen(a.page, sheet);
    await a.page.locator(`${sheet} button`, { hasText: 'Cancel' }).click();
    await unseen(a.page, sheet);
    await never(async () => (await lineCount(a.page)) !== before, 'a cancelled photo was sent');
  }),

  test('images: the sheet opens before a slow upload ends; Open once off lets them look again', ['UPLOAD-17', 'UPLOAD-13'], async (t) => {
    const { a, b } = await closeChat(t, 'Upa', 'Upb');
    // A slow network: the upload answers after 2 seconds.
    await a.page.route('**/media/upload', async (route) => { await new Promise((r) => setTimeout(r, 2000)); await route.continue(); });
    await pickSharePhoto(a.page, photoFile(47));
    await seen(a.page, `${sheet} .send-status.working`, { text: 'Uploading...', timeout: 1500 });
    assert(await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).isDisabled(), 'Send works before the upload ended');
    await seen(a.page, `${sheet} button:not([disabled])`, { text: 'Send photo', timeout: 10000 });
    await a.page.unroute('**/media/upload');
    t.step('Open once off: the help changes, and the photo stays to look at again');
    await a.page.locator(`${sheet} .switch-row`, { hasText: 'Open once' }).locator('input').uncheck();
    await seen(a.page, sheet, { text: 'They can look again' });
    await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).click();
    await unseen(a.page, sheet);
    await seen(b.page, `.convo[data-peer="${a.user.id}"] .shot-btn`);
    assert(!(await b.page.locator(`.convo[data-peer="${a.user.id}"] .once-bubble, .convo[data-peer="${a.user.id}"] .once`).count()), 'a kept photo arrived as view once');
    t.step('the choice is remembered for the next photo');
    await pickSharePhoto(a.page, photoFile(48));
    assert(!(await a.page.locator(`${sheet} .switch-row`, { hasText: 'Open once' }).locator('input').isChecked()), 'Open once was not remembered');
    await a.page.locator(`${sheet} .switch-row`, { hasText: 'Open once' }).locator('input').check();
    await a.page.locator(`${sheet} button`, { hasText: 'Cancel' }).click();
  }),

  test('images: blur in the browser, the whole photo, and back', ['UPLOAD-8', 'UPLOAD-9', 'UPLOAD-11', 'UPLOAD-12', 'UPLOAD-16'], async (t) => {
    const { a } = await closeChat(t, 'Ori', 'Oki');
    // The detector runs in a worker, so the page never freezes (UPLOAD-16).
    const worker = a.page.waitForEvent('worker', { predicate: (w) => w.url().endsWith('/blur-worker.js'), timeout: 15000 });
    await pickSharePhoto(a.page, photoFile(45));
    await worker;
    await seen(a.page, sheet);
    const stored = a.page.waitForResponse((r) => r.url().includes('/blurred') && r.status() === 201, { timeout: 30000 });
    const blur = a.page.locator(`${sheet} .switch-row`, { hasText: 'Blur faces' }).locator('input');
    await blur.check();
    // The test photos are drawn, not real faces: the detector runs in the
    // page and finds none, and the copy is still made and stored.
    await seen(a.page, `${sheet} .send-status`, { text: 'No faces found.', timeout: 30000 });
    await stored;
    t.step('the whole photo');
    await a.page.locator(`${sheet} button`, { hasText: 'Blur the whole photo' }).click();
    await seen(a.page, `${sheet} .send-status`, { text: 'Whole photo blurred.', timeout: 30000 });
    t.step('blur off shows the original, and it sends');
    await blur.uncheck();
    await until(async () => (await a.page.locator(`${sheet} .send-status`).textContent()) === '', 'the status cleared');
    const before = await lineCount(a.page);
    await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).click();
    await until(async () => (await lineCount(a.page)) > before, 'the photo reached the chat');
  }, { timeout: 90000 }),

  test('images: a moving GIF carries no name and cannot be blurred; blur fails closed', [
    'UPLOAD-8', 'UPLOAD-10', 'UPLOAD-13', 'UPLOAD-14', 'ONCE-3',
  ], async (t) => {
    const { a, b } = await closeChat(t, 'Pim', 'Pom');
    t.step('a GIF of one frame arrives as a still photo: it can be blurred, so the help does not say otherwise (review note 74)');
    await pickSharePhoto(a.page, animatedGif(1));
    assert(await onceHelpOf(a.page) === STILL_ONCE_HELP, 'a one-frame GIF was taken as moving');
    await unseen(a.page, `${sheet} .switch-row small`, { text: 'can\'t be blurred', timeout: 1000 });
    assert(!(await a.page.locator(`${sheet} .switch-row`, { hasText: 'Blur faces' }).locator('input').isDisabled()), 'a still GIF\'s blur switch is off limits');
    await a.page.keyboard.press('Escape');
    await unseen(a.page, sheet);
    t.step('a moving GIF: the server puts no name on it, so the sheet does not promise one');
    await pickSharePhoto(a.page, animatedGif());
    await seen(a.page, `${sheet} .switch-row small`, { text: 'Moving GIFs can\'t be blurred' });
    const onceHelp = await onceHelpOf(a.page);
    assert(onceHelp === GIF_ONCE_HELP, `a moving GIF's Open once line says "${onceHelp}"`);
    assert(await a.page.locator(`${sheet} .switch-row`, { hasText: 'Blur faces' }).locator('input').isDisabled(), 'GIF blur switch is enabled');
    const once = a.page.locator(`${sheet} .switch-row`, { hasText: 'Open once' }).locator('input');
    await once.uncheck();
    const keepHelp = await a.page.locator(`${sheet} > p.fine`).textContent();
    assert(keepHelp === GIF_KEEP_HELP, `with Open once off, a moving GIF's line says "${keepHelp}"`);
    await once.check();
    await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).click();
    await unseen(a.page, sheet);
    t.step('the viewer of a moving GIF does not say it is marked with their name');
    await (await seen(b.page, '.bubbles .once-bubble[data-state="sealed"]')).click();
    await seen(b.page, `${viewer} canvas.viewer-photo`);
    assert(!(await viewerFoot(b.page)).includes(MARKED), 'a moving GIF says it is marked with their name');
    await b.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Close' }).click();
    await unseen(b.page, viewer);
    t.step('no detector in the browser, and no server fallback: blur fails closed, and the red box says why');
    await a.page.route('**/vendor/mediapipe/**', (route) => route.abort());
    a.expectHttpError('/vendor/mediapipe');
    await pickSharePhoto(a.page, photoFile(44));
    await seen(a.page, sheet);
    const blur = a.page.locator(`${sheet} .switch-row`, { hasText: 'Blur faces' }).locator('input');
    await blur.check();
    await formErrorSeen(a.page, `${sheet} .error-text`, 'This browser can\'t blur photos. Send without blur, or try another browser.', { exact: true });
    assert(await a.page.locator(`${sheet} .send-status`).textContent() === '', 'the refusal is also in the status line');
    assert(!(await blur.isChecked()), 'the blur switch stayed on after blur failed');
    assert(await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).isEnabled(), 'Send stayed disabled after blur failed');
    await a.page.locator(`${sheet} button`, { hasText: 'Cancel' }).click();
  }),

  test('images: a view-once photo opens once, then never again', [
    'UPLOAD-13', 'ONCE-1', 'ONCE-3', 'ONCE-4', 'ONCE-5', 'ONCE-6', 'ONCE-7', 'ONCE-8', 'ONCE-9',
  ], async (t) => {
    const { a, b } = await closeChat(t, 'Sol', 'Tam');
    // sendOnce posts a view-once photo and returns the selector of its bubble.
    const sendOnce = async (seed) => {
      const count = await a.page.locator('.bubbles .msg.mine .once-bubble').count();
      await sendPhoto(a.page, photoFile(seed));
      await until(async () => (await a.page.locator('.bubbles .msg.mine .once-bubble').count()) > count, 'my view-once bubble');
      const id = await a.page.locator('.bubbles .msg.mine .once-bubble').last().getAttribute('data-once');
      return `.bubbles .once-bubble[data-once="${id}"]`;
    };
    const first = await sendOnce(51);
    await seen(a.page, `${first}[data-state="sent"]`, { text: 'Sent' });
    const sealed = await seen(b.page, `${first}[data-state="sealed"]`, { text: 'Tap to open' });
    t.step('no answer: nothing is claimed, it stays sealed');
    b.expectHttpError('/media/t/');
    await b.page.route('**/media/t/**', (route) => route.abort('internetdisconnected'));
    await sealed.click();
    await seen(b.page, '#toasts .toast.bad');
    await seen(b.page, `${first}[data-state="sealed"]:not([disabled])`, { text: 'Tap to open' });
    await b.page.unroute('**/media/t/**');
    t.step('open, close: spent on both sides; a still photo carries their name');
    await sealed.click();
    await seen(b.page, `${viewer} canvas.viewer-photo`);
    await seen(b.page, `${viewer} .viewer-foot`, { text: MARKED });
    await b.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Close' }).click();
    await unseen(b.page, viewer);
    await seen(b.page, `${first}[data-state="spent"]`, { text: 'Opened' });
    await seen(a.page, `${first}[data-state="opened"]`, { text: 'Opened' });
    t.step('a reload keeps it spent');
    await b.page.reload();
    await openChatFromList(b.page, a.user.id);
    await seen(b.page, `${first}[data-state="spent"][disabled]`);
    t.step('the server refuses a second open, even with the device forgetting');
    await b.page.evaluate(() => { for (const k of Object.keys(localStorage)) if (k.startsWith('drift.spent.')) localStorage.removeItem(k); });
    await b.page.reload();
    await openChatFromList(b.page, a.user.id);
    await (await seen(b.page, `${first}[data-state="sealed"]`)).click();
    // The server's words, made a sentence (finding F85).
    await exactToastSeen(b.page, 'Already opened. View-once photos and play-once voice notes open one time.');
    await seen(b.page, `${first}[data-state="spent"]`);
    t.step('a screenshot shortcut spends it');
    await clearToasts(b.page);
    const second = await sendOnce(52);
    await (await seen(b.page, `${second}[data-state="sealed"]`)).click();
    await seen(b.page, `${viewer} canvas.viewer-photo`);
    await pressScreenshotKeys(b.page);
    await unseen(b.page, viewer);
    await seen(b.page, `${second}[data-state="spent"]`);
    t.step('a tap opens it, no holding, and it closes itself after ten seconds');
    const third = await sendOnce(53);
    await (await seen(b.page, `${third}[data-state="sealed"]`)).click();
    await seen(b.page, `${viewer} canvas.viewer-photo`);
    assert(!(await b.page.locator(`${viewer} .viewer-stage`).count()), 'a view-once photo asked to be held');
    await seen(b.page, `${viewer} .viewer-count`, { text: '9' });
    await unseen(b.page, viewer, { timeout: 14000 });
    await seen(b.page, `${third}[data-state="spent"]`);
  }, { timeout: 90000 }),
  test('images: GIFs from the Share sheet', ['UPLOAD-19', 'UPLOAD-20', 'UPLOAD-21', 'UPLOAD-22'], async (t) => {
    const a = await t.person({ label: 'Gia' });
    const b = await t.person({ label: 'Hal' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    // The suite's server has no GIF library (GIF_PROVIDER is empty), so the
    // page's two GIF requests are answered here: a search gives two tiles,
    // and an import uploads a real GIF, as the server does after its
    // download.
    const preview = `data:image/gif;base64,${animatedGif().buffer.toString('base64')}`;
    const searches = [];
    await a.page.route('**/gifs?*', (route) => {
      searches.push(new URL(route.request().url()).searchParams.get('q'));
      return route.fulfill({ json: { provider: 'giphy', next: '', results: [
        { id: 'g1', title: 'eye roll', preview_url: preview, width: 200, height: 150 },
        { id: 'g2', title: 'slow clap', preview_url: preview, width: 200, height: 200 },
      ] } });
    });
    await a.page.route('**/gifs/import', async (route) => {
      const up = await uploadAs(t.base, a, animatedGif());
      return route.fulfill({ status: 201, json: up });
    });
    const picker = 'dialog[open] .gif-picker';
    t.step('Share, GIF opens trending GIFs with the credit (UPLOAD-19)');
    const share = await openShare(a.page);
    await share.locator('.sheet-item', { hasText: /^GIF$/ }).click();
    await seen(a.page, `${picker} .gif-credit`, { text: 'Powered by GIPHY' });
    await until(async () => (await a.page.locator(`${picker} button.gif-tile`).count()) === 2, 'two trending tiles');
    assert(searches[0] === '', `the first load searched for "${searches[0]}", want trending`);
    t.step('typing searches once after a pause; arrows move between tiles (UPLOAD-20)');
    await a.page.locator(`${picker} input[type="search"]`).pressSequentially('mon', { delay: 30 });
    await until(async () => searches.at(-1) === 'mon', 'a search for "mon"');
    assert(searches.length === 2, `typing three letters searched ${searches.length - 1} times: ${searches.join(', ')}`);
    await a.page.locator(`${picker} button.gif-tile`).first().focus();
    await a.page.keyboard.press('ArrowRight');
    assert(await a.page.evaluate(() => document.activeElement.getAttribute('aria-label')) === 'slow clap', 'ArrowRight did not move to the next tile');
    t.step('a tap sends it and closes the picker; the other side gets it (UPLOAD-21)');
    const before = await lineCount(b.page);
    await a.page.locator(`${picker} button.gif-tile`).first().click();
    await unseen(a.page, picker);
    await until(async () => (await lineCount(b.page)) === before + 1, 'the GIF to reach the other side');
    t.step('no GIF library: the picker says so, and Share leaves GIF out (UPLOAD-22)');
    await a.page.unroute('**/gifs?*');
    a.expectHttpError('/gifs');
    await (await openShare(a.page)).locator('.sheet-item', { hasText: /^GIF$/ }).click();
    await seen(a.page, `${picker} .gif-status`, { text: 'GIFs are not set up on this server yet.' });
    await a.page.keyboard.press('Escape');
    await unseen(a.page, picker);
    const again = await openShare(a.page);
    assert(!(await again.locator('.sheet-item', { hasText: /^GIF$/ }).count()), 'Share still offers GIF after the server said it has none');
  }, { timeout: 60000 }),
];
