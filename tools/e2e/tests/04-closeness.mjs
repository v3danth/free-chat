// Inside an open chat: getting closer, profile photos only once both
// get closer, private photos held to view, letters, the Leave sheet, and
// blocking.

import { assert, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  cardOf, clickBesidePhoto, deliverFrame, dialogOpen, dropSocket, enterWithToken, getCloser, givePhoto, helloCount, leaveDrift, openChatFromList, openChatWith, openDoor, openLeave, openMe, openProfile, pickSharePhoto,
  pressOnPhoto, sendPlainPhoto, pressScreenshotKeys, said, sayInRoom, sendRaw, sheetItem, showSide, signIn, uploadAs, viewerPoint, waitLive, waitPhase, writeInChat,
} from '../lib/drift.mjs';
import { photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const closerBar = (peerId) => `.convo[data-peer="${peerId}"] .closer-bar`;

// expectGoneFromLists waits until peer is in neither Chats nor Tonight,
// as after a block.
async function expectGoneFromLists(page, peerId) {
  await showSide(page, 'Chats');
  await unseen(page, `.convo-item[data-peer="${peerId}"]`);
  await showSide(page, 'Tonight');
  await unseen(page, `[data-key="card-${peerId}"]`);
}

// openBlocked opens Me, Blocked people.
const openBlocked = (page) => openMe(page, 'Blocked people');

// backgroundOf is the picture a card's face shows: a blob: URL is a
// photo fetched with the session, an /avatar/ URL is the drawn face.
// Any change to a person redraws their card as a new node, and a node
// already replaced reads as no picture at all (''). So the card is found
// and read in one step inside the page, again until one is there.
const backgroundOf = (page, selector) => until(() => page.evaluate((sel) => {
  const el = document.querySelector(sel);
  return el ? getComputedStyle(el).backgroundImage : '';
}, selector), `the picture of ${selector}`);

export default [
  test('closeness: getting closer, and profile photos only once both get closer', [
    'LADDER-2', 'LADDER-3', 'LADDER-6', 'LADDER-8', 'LADDER-10', 'UPLOAD-1', 'UPLOAD-2', 'UPLOAD-6',
  ], async (t) => {
    const a = await t.person({ label: 'Ana', kind: 'member' });
    const b = await t.person({ label: 'Bram', kind: 'member', card: { gender: 'male' } });
    await givePhoto(t.base, a, 21);
    await givePhoto(t.base, b, 22);
    await a.page.reload();
    await enterWithToken(a.page, a.token);
    t.step('before: faces, no photo button, photos refused');
    await cardOf(a.page, b.user.id);
    const before = await backgroundOf(a.page, `[data-key="card-${b.user.id}"]`);
    assert(before.includes('/avatar/'), `a photo showed before getting closer: ${before}`);
    await openDoor(a, b, a.user, b.user);
    assert(!(await a.page.locator('.convo .attach-btn').count()), 'Share showed before getting closer');
    const early = await uploadAs(t.base, a, photoFile(23));
    await sendRaw(a.page, { type: 'dm', to: b.user.id, media_id: early.id });
    await toastSeen(a.page, 'photos and voice notes open up once you both choose to get closer');
    t.step('the closer bar: one sentence, at most one button');
    await seen(a.page, closerBar(b.user.id), { text: 'Get closer to share photos and voice notes.' });
    await a.page.locator(`${closerBar(b.user.id)} button`, { hasText: 'Get closer' }).click();
    await seen(a.page, closerBar(b.user.id), { text: `Waiting for ${b.name}. Your ask stays until they answer.` });
    assert(!(await a.page.locator(`${closerBar(b.user.id)} button`).count()), 'a button while waiting');
    await seen(b.page, closerBar(a.user.id), { text: `${a.name} wants to get closer.` });
    await b.page.locator(`${closerBar(a.user.id)} button`, { hasText: 'Get closer' }).click();
    for (const [page, peer] of [[a.page, b.user.id], [b.page, a.user.id]]) {
      await seen(page, closerBar(peer), { text: 'You are close. Photos and voice notes are open.' });
      await seen(page, '.door-banner', { text: 'You both chose to get closer. Photos and voice notes are open.' });
    }
    t.step('after: the photo shows on the card, and photos can be sent');
    await showSide(a.page, 'Tonight');
    await until(async () => (await backgroundOf(a.page, `[data-key="card-${b.user.id}"]`)).includes('blob:'), 'the photo on the card');
    await openChatFromList(a.page, b.user.id);
    await pickSharePhoto(a.page, photoFile(24));
    await dialogOpen(a.page, 'Send photo');
    await a.page.locator('dialog[open] button', { hasText: 'Send photo' }).click();
    await seen(b.page, '.bubbles .once-bubble', { text: 'Tap to open' });
  }),

  test('closeness: a private photo shows only while held; the viewer closes only on purpose', [
    'PHOTO-8', 'PHOTO-9', 'PHOTO-10', 'PHOTO-11', 'PHOTO-12', 'PHOTO-13', 'PHOTO-14', 'PHOTO-15', 'PHOTO-16',
  ], async (t) => {
    const a = await t.person({ label: 'Cleo' });
    const b = await t.person({ label: 'Dev' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    // Photos from the app are always view once; a plain one comes only
    // from a raw frame, and is held to view.
    await sendPlainPhoto(t.base, a, b.user.id, photoFile(31));
    const held = await seen(b.page, '.bubbles .shot-btn.veiled', { text: 'Hold to view' });
    const viewer = 'dialog.lightbox[open]';
    const openViewer = async () => {
      await held.click();
      await seen(b.page, `${viewer} .viewer-stage`);
    };
    t.step('hold shows, release hides');
    await openViewer();
    await pressOnPhoto(b.page);
    await seen(b.page, '.viewer-stage[data-shown]');
    await b.page.mouse.up();
    await unseen(b.page, '.viewer-stage[data-shown]');
    t.step('a press that slides off the photo does not close it');
    await b.page.mouse.down();
    const off = await viewerPoint(b.page, 'backdrop');
    await b.page.mouse.move(off.x, off.y, { steps: 5 });
    await b.page.mouse.up();
    await never(async () => !(await b.page.locator(viewer).count()), 'the viewer closed after a hold slid off the photo');
    t.step('Enter on Close after a hold closes it');
    await b.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Close' }).focus();
    await b.page.keyboard.press('Enter');
    await unseen(b.page, viewer);
    t.step('a click beside the photo closes it');
    await openViewer();
    await clickBesidePhoto(b.page);
    await unseen(b.page, viewer);
    t.step('a click on the dark backdrop closes it');
    await openViewer();
    const backdrop = await viewerPoint(b.page, 'backdrop');
    await b.page.mouse.click(backdrop.x, backdrop.y);
    await unseen(b.page, viewer);
    t.step('a screenshot shortcut closes it and tells the sender');
    await openViewer();
    await pressScreenshotKeys(b.page);
    await unseen(b.page, viewer);
    await toastSeen(a.page, `${b.name} may have screenshotted your photo`);
  }),

  test('closeness: letters between members', [
    'LEAVE-1', 'LEAVE-4', 'LETTER-1', 'LETTER-2', 'LETTER-3', 'LETTER-4', 'LETTER-5', 'LETTER-6', 'LETTER-9',
  ], async (t) => {
    const a = await t.person({ label: 'Ezra', kind: 'member' });
    const b = await t.person({ label: 'Faye', kind: 'member' });
    await openDoor(a, b, a.user, b.user);
    t.step('write; an empty letter is not sent');
    await openLeave(a.page);
    await sheetItem(a.page, 'Write a letter').click();
    await dialogOpen(a.page, 'A letter takes a few hours to arrive.');
    await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
    await dialogOpen(a.page, 'A letter takes a few hours to arrive.');
    await a.page.fill('dialog[open] textarea', 'Dear Faye, it was good to talk.');
    await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
    await toastSeen(a.page, 'Letter sent. Arrives around');
    await unseen(a.page, 'dialog[open]');
    t.step('one waiting letter at a time: the sheet stays, with the words and the reason');
    await openLeave(a.page);
    await sheetItem(a.page, 'Write a letter').click();
    await a.page.fill('dialog[open] textarea', 'a second letter');
    await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
    await seen(a.page, '#toasts .toast.bad', { text: 'Not sent. Your last letter to them has not arrived yet.' });
    assert(await a.page.inputValue('dialog[open] textarea') === 'a second letter', 'a refused letter lost its words');
    t.step('Close leaves the sheet');
    await a.page.locator('dialog[open] button', { hasText: 'Close' }).click();
    await unseen(a.page, 'dialog[open]');
    t.step('it arrives (the server checks once a minute)');
    await toastSeen(b.page, `Letter from ${a.name}`, 150000);
    await showSide(b.page, 'Chats');
    await seen(b.page, '.letters-item .badge', { text: '1' });
    await b.page.locator('.letters-item').click();
    await dialogOpen(b.page, 'Dear Faye, it was good to talk.');
    await b.page.locator('dialog[open] button', { hasText: 'Close' }).click();
    await unseen(b.page, '.letters-item .badge');
  }, { timeout: 200000, background: true }),

  test('closeness: one letter after a chat ended, still offered after a reload', [
    'LETTER-10', 'LETTER-11', 'LETTER-12',
  ], async (t) => {
    const a = await t.person({ label: 'Iris', kind: 'member' });
    const b = await t.person({ label: 'Joel', kind: 'member' });
    await openDoor(a, b, a.user, b.user);
    t.step('they leave for good: the ended chat offers one letter');
    await b.close();
    await waitPhase(a.page, b.user.id, 'gone');
    const ended = `.convo[data-peer="${b.user.id}"] .composer.ended`;
    await seen(a.page, `${ended} button`, { text: 'Write a letter' });
    t.step('a reload keeps the offer (hello.letter_to), on the past chat');
    await a.page.reload();
    await waitLive(a.page);
    await openChatFromList(a.page, b.user.id);
    await waitPhase(a.page, b.user.id, 'past');
    await a.page.locator(`${ended} button`, { hasText: 'Write a letter' }).click();
    await dialogOpen(a.page, 'A letter takes a few hours to arrive.');
    await a.page.fill('dialog[open] textarea', 'Dear Joel, you left before I could say goodbye.');
    await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
    await toastSeen(a.page, 'Letter sent. Arrives around');
  }),

  test('closeness: the Leave sheet: no letters for guests, Report, Cancel', [
    'LEAVE-1', 'LEAVE-3', 'LEAVE-5', 'LETTER-7',
  ], async (t) => {
    const a = await t.person({ label: 'Gail' });
    const b = await t.person({ label: 'Hugo' });
    await openDoor(a, b, a.user, b.user);
    t.step('a guest chat has no letters');
    await openLeave(a.page);
    await seen(a.page, 'dialog[open] .btn.primary', { text: 'Leave chat' });
    await seen(a.page, 'dialog[open] .leave-sheet .btn', { text: `Leave and block ${b.name}` });
    assert(!(await sheetItem(a.page, 'Write a letter').count()), 'guests were offered a letter');
    t.step('Cancel changes nothing');
    await sheetItem(a.page, 'Cancel').click();
    await unseen(a.page, 'dialog[open]');
    await waitPhase(a.page, b.user.id, 'open');
    t.step('Report opens the report sheet');
    await openLeave(a.page);
    await sheetItem(a.page, `Report ${b.name}`).click();
    await dialogOpen(a.page, 'What is wrong?');
    await a.page.keyboard.press('Escape');
    await unseen(a.page, 'dialog[open]');
    await waitPhase(a.page, b.user.id, 'open');
  }),

  test('closeness: a dropped connection shows Away quietly, and the online dot', ['AWAY-1'], async (t) => {
    const a = await t.person({ label: 'Lou' });
    const b = await t.person({ label: 'Mae' });
    await openDoor(a, b, a.user, b.user);
    const head = `.convo[data-peer="${a.user.id}"] .convo-head`;
    t.step('both here: the green dot shows in the chat and the list');
    await seen(b.page, `${head} .presence-dot`);
    await seen(b.page, `.convo-item[data-peer="${a.user.id}"] .presence-dot`);
    t.step('a locked phone drops the connection: Away in the chat, no toast, no dot');
    a.expectHttpError('/me');
    a.expectHttpError('/ws');
    await dropSocket(a.page);
    await a.ctx.setOffline(true);
    await seen(b.page, `${head} small`, { text: 'Away, chat stays open', timeout: 20000 });
    await unseen(b.page, `${head} .presence-dot`);
    await never(async () => (await b.page.locator('#toasts .toast', { hasText: 'stepped away' }).count()) > 0, 'a stepped-away toast showed', 1500);
    t.step('back: the dot returns and Away goes');
    await a.ctx.setOffline(false);
    await seen(b.page, `${head} .presence-dot`, { timeout: 20000 });
    await unseen(b.page, `${head} small`, { text: 'Away' });
  }),

  test('closeness: Leave chat ends it for both and blocks nobody; either can knock again', ['PERSON-22', 'LEAVE-6', 'LEAVE-7', 'CHAT-23'], async (t) => {
    const a = await t.person({ label: 'Lea' });
    const b = await t.person({ label: 'Leb' });
    await openDoor(a, b, a.user, b.user);
    const old = said('before leaving');
    await writeInChat(a.page, old);
    await seen(b.page, '.bubbles .msg .bubble', { text: old });
    t.step('Leave, then Leave chat: the chat closes, and both are told');
    await openLeave(a.page);
    await a.page.click(`[data-key="leave-only-${b.user.id}"]`);
    await unseen(a.page, `.convo[data-peer="${b.user.id}"]`);
    await toastSeen(a.page, `You left the chat with ${b.name}.`);
    assert(!(await a.page.locator('dialog[open] #person-sheet').count()), 'leaving the chat opened their profile');
    await toastSeen(b.page, `${a.name} left the chat.`);
    await waitPhase(b.page, a.user.id, 'none');
    t.step('nobody is blocked: each still sees the other on Tonight');
    await showSide(a.page, 'Tonight');
    await cardOf(a.page, b.user.id);
    await showSide(b.page, 'Tonight');
    await cardOf(b.page, a.user.id);
    assert(!(await a.page.evaluate((id) => JSON.parse(localStorage.getItem(`drift.blocked.${id}`) || '[]').length, a.user.id)), 'Leave chat blocked someone');
    t.step('they knock again: a new chat, below the old messages');
    await openChatWith(b.page, a.user.id);
    await writeInChat(b.page, said('one more thing'));
    await waitPhase(b.page, a.user.id, 'outgoing');
    await seen(b.page, '.bubbles .msg .bubble', { text: old });
  }),

  test('closeness: Leave and block; Undo brings the chat back as it was', ['LEAVE-2', 'BLOCK-8', 'BLOCK-9'], async (t) => {
    const a = await t.person({ label: 'Pia' });
    const b = await t.person({ label: 'Rex' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    await writeInChat(b.page, 'something nobody wants to read');
    await seen(a.page, `.convo[data-peer="${b.user.id}"] .bubble`, { text: 'something nobody wants to read' });
    t.step('Leave, then Leave and block: blocked, and the chat is gone');
    await openLeave(a.page);
    await a.page.locator('dialog[open] .leave-sheet .btn', { hasText: `Leave and block ${b.name}` }).click();
    await toastSeen(a.page, `${b.name} blocked. Chat gone.`);
    await unseen(a.page, `.convo[data-peer="${b.user.id}"]`);
    t.step('the other side only sees them away, quietly in the chat');
    await seen(b.page, `.convo[data-peer="${a.user.id}"] .convo-head small`, { text: 'Away, chat stays open' });
    await unseen(b.page, '#toasts .toast', { text: 'stepped away' });
    await waitPhase(b.page, a.user.id, 'open');
    t.step('Undo brings the chat back as it was, on both sides');
    await a.page.locator('#toasts .toast .toast-act', { hasText: 'Undo' }).click();
    await waitPhase(a.page, b.user.id, 'open');
    await seen(a.page, `.convo[data-peer="${b.user.id}"] .bubble`, { text: 'something nobody wants to read' });
    await seen(a.page, closerBar(b.user.id), { text: 'You are close' });
    await writeInChat(a.page, 'sorry, wrong button');
    await seen(b.page, `.convo[data-peer="${a.user.id}"][data-phase="open"] .bubble`, { text: 'sorry, wrong button' });
    await cardOf(a.page, b.user.id);
  }),

  test('closeness: Leave and block without Undo ends the chat on both sides', ['BLOCK-10', 'BLOCK-2', 'BLOCK-3'], async (t) => {
    const a = await t.person({ label: 'Tess' });
    const b = await t.person({ label: 'Ugo' });
    await openDoor(a, b, a.user, b.user);
    t.step('Leave and block, and no Undo');
    await openLeave(a.page);
    await a.page.locator('dialog[open] .leave-sheet .btn', { hasText: `Leave and block ${b.name}` }).click();
    await toastSeen(a.page, `${b.name} blocked. Chat gone.`);
    await expectGoneFromLists(a.page, b.user.id);
    t.step('they see them away and cannot write; 15 seconds after the block the chat ends');
    await seen(b.page, `.convo[data-peer="${a.user.id}"] .convo-head small`, { text: 'Away, chat stays open' });
    await sendRaw(b.page, { type: 'dm', to: a.user.id, content: 'hello?' });
    await toastSeen(b.page, 'this person is not available');
    await seen(b.page, `.convo[data-peer="${a.user.id}"][data-phase="gone"]`, { timeout: 25000 });
    t.step('the Undo is gone, and nothing of the chat is kept on this device');
    await unseen(a.page, '#toasts .toast', { text: 'blocked. Chat gone.' });
    await a.page.reload();
    await waitLive(a.page);
    await showSide(a.page, 'Chats');
    await unseen(a.page, `.convo-item[data-peer="${b.user.id}"]`);
    await openBlocked(a.page);
    await seen(a.page, `dialog[open] .blocked-row[data-blocked="${b.user.id}"]`, { text: b.name });
  }, { background: true }), // it waits out the server's 15 seconds

  test('closeness: Undo after the other side reloaded brings the chat back ended', ['BLOCK-11', 'CHAT-17'], async (t) => {
    const a = await t.person({ label: 'Vera' });
    const b = await t.person({ label: 'Wade' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(b.page, 'before the slip');
    await seen(a.page, `.convo[data-peer="${b.user.id}"] .bubble`, { text: 'before the slip' });
    t.step('Leave and block, then they reload within the Undo time');
    await openLeave(a.page);
    await a.page.locator('dialog[open] .leave-sheet .btn', { hasText: `Leave and block ${b.name}` }).click();
    await toastSeen(a.page, `${b.name} blocked. Chat gone.`);
    await b.page.reload();
    await waitLive(b.page);
    t.step('Undo: the chat comes back ended, with its messages above a divider, and Knock works again');
    await a.page.locator('#toasts .toast .toast-act', { hasText: 'Undo' }).click();
    await waitPhase(a.page, b.user.id, 'none');
    await seen(a.page, `.convo[data-peer="${b.user.id}"] .bubble`, { text: 'before the slip' });
    await seen(a.page, `.convo[data-peer="${b.user.id}"] .door-banner`, { text: 'New chat. Your earlier messages are above.' });
    await cardOf(b.page, a.user.id);
    await writeInChat(a.page, 'a new start');
    await waitPhase(a.page, b.user.id, 'outgoing');
    await toastSeen(b.page, `${a.name} knocked`);
  }),

  test('closeness: two Leave and blocks in a row each keep their own Undo', ['BLOCK-12'], async (t) => {
    const a = await t.person({ label: 'Yara' });
    const b = await t.person({ label: 'Zeke' });
    const c = await t.person({ label: 'Abel' });
    await openDoor(a, b, a.user, b.user);
    await openDoor(a, c, a.user, c.user);
    t.step('Leave and block one, then the other, within the Undo time');
    for (const p of [b, c]) {
      await openChatFromList(a.page, p.user.id);
      await openLeave(a.page);
      await a.page.locator('dialog[open] .leave-sheet .btn', { hasText: `Leave and block ${p.name}` }).click();
      await toastSeen(a.page, `${p.name} blocked. Chat gone.`);
    }
    t.step('the first toast\'s Undo brings back the first chat; the second keeps its own');
    await a.page.locator('#toasts .toast', { hasText: `${b.name} blocked.` }).locator('.toast-act', { hasText: 'Undo' }).click();
    await waitPhase(a.page, b.user.id, 'open');
    await a.page.locator('#toasts .toast', { hasText: `${c.name} blocked.` }).locator('.toast-act', { hasText: 'Undo' }).click();
    await waitPhase(a.page, c.user.id, 'open');
  }),

  test('closeness: an Undo left by someone who left Drift does nothing for the next person', ['BLOCK-13'], async (t) => {
    const a = await t.person({ label: 'Cleo' });
    const b = await t.person({ label: 'Dov' });
    const next = await t.person({ label: 'Edda', kind: 'member', enter: false });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(b.page, 'only for the first person');
    await seen(a.page, `.convo[data-peer="${b.user.id}"] .bubble`, { text: 'only for the first person' });
    t.step('Leave and block, Leave Drift, and someone else signs in on this page within the Undo time');
    await openLeave(a.page);
    await a.page.locator('dialog[open] .leave-sheet .btn', { hasText: `Leave and block ${b.name}` }).click();
    await toastSeen(a.page, `${b.name} blocked. Chat gone.`);
    await leaveDrift(a.page);
    const hellos = await helloCount(a.page);
    await signIn(a.page, next.email, next.password);
    await waitLive(a.page, hellos);
    t.step('the old toast and its Undo are gone with the session (F126), so nothing comes back for them');
    await unseen(a.page, '#toasts .toast', { text: `${b.name} blocked.` });
    await never(async () => (await a.page.locator(`.convo[data-peer="${b.user.id}"]`).count()) > 0, 'the chat of the person who left came back');
    await showSide(a.page, 'Chats');
    await unseen(a.page, `.convo-item[data-peer="${b.user.id}"]`);
  }),

  test('closeness: block from the card and a knock; unblock from Me, and undo', [
    'CHAT-20', 'BLOCK-1', 'BLOCK-2', 'BLOCK-3', 'BLOCK-4', 'BLOCK-5', 'BLOCK-6', 'BLOCK-7', 'PERSON-4',
  ], async (t) => {
    const a = await t.person({ label: 'Iris' });
    const b = await t.person({ label: 'Jude' });
    await openDoor(a, b, a.user, b.user);
    t.step('block from their profile');
    await openProfile(a.page, b.user.id);
    await a.page.locator('dialog[open] button', { hasText: `Block ${b.name}` }).click();
    await toastSeen(a.page, 'Blocked. Undo in Me, Blocked people.');
    await expectGoneFromLists(a.page, b.user.id);
    t.step('the other side sees them leave, and cannot write');
    await waitPhase(b.page, a.user.id, 'gone');
    await sendRaw(b.page, { type: 'dm', to: a.user.id, content: 'hello?' });
    await toastSeen(b.page, 'this person is not available');
    await sayInRoom(b.page, said('jude talks to the room'));
    await showSide(a.page, 'Lounge');
    await never(() => a.page.locator('#feed .line .text', { hasText: said('jude talks to the room') }).count(), 'a blocked person\'s line reached the room');
    t.step('Me, Blocked people lists them, and Unblock brings them back at once');
    await showSide(a.page, 'Tonight');
    await openBlocked(a.page);
    const row = await seen(a.page, `dialog[open] .blocked-row[data-blocked="${b.user.id}"]`, { text: b.name });
    await row.locator('button', { hasText: 'Unblock' }).click();
    await seen(a.page, `dialog[open] .blocked-row[data-blocked="${b.user.id}"]`, { text: `${b.name} is unblocked.` });
    await until(async () => (await a.page.locator(`[data-key="card-${b.user.id}"]`).count()) > 0, 'their card back on Tonight');
    t.step('Undo in the same row blocks them again');
    await row.locator('button', { hasText: 'Undo' }).click();
    await until(async () => !(await a.page.locator(`[data-key="card-${b.user.id}"]`).count()), 'their card gone again');
    await seen(row, 'button', { text: 'Unblock' });
    t.step('the list is kept after a reload');
    await a.page.reload();
    await waitLive(a.page);
    await openBlocked(a.page);
    await (await seen(a.page, `dialog[open] .blocked-row[data-blocked="${b.user.id}"]`)).locator('button', { hasText: 'Unblock' }).click();
    await a.page.keyboard.press('Escape');
    await seen(a.page, `[data-key="card-${b.user.id}"]`);
    await openBlocked(a.page);
    await seen(a.page, 'dialog[open] .blocked-list', { text: 'You have not blocked anyone.' });
    await a.page.keyboard.press('Escape');
    t.step('block from a knock');
    const bot = await t.bot('kip');
    bot.send({ type: 'dm', to: a.user.id, content: 'hello from kip' });
    await toastSeen(a.page, `${bot.name} knocked`);
    await a.page.locator('#toasts .toast', { hasText: bot.name }).locator('.toast-act', { hasText: 'See' }).click();
    await a.page.locator('.knock-panel button', { hasText: `Block ${bot.name}` }).click();
    await unseen(a.page, `.convo[data-peer="${bot.user.id}"]`);
    await bot.waitFrame('presence', (f) => f.event === 'leave' && f.user_id === a.user.id);
  }),

  test('closeness: a tap on the note of a letter that arrived opens Letters, and the count clears', ['LETTER-14 (fake frame)'], async (t) => {
    const b = await t.person({ label: 'Pen', kind: 'member' });
    // A real letter takes a minute or more to arrive (see "letters between
    // members"), so this one is handed to the page as the server sends it.
    await deliverFrame(b.page, { type: 'letter', id: 424242, name: 'Quill', content: 'A letter for the note test.', sent_at: Math.floor(Date.now() / 1000) - 7200 });
    const note = await toastSeen(b.page, 'Letter from Quill');
    await showSide(b.page, 'Chats');
    await seen(b.page, '.letters-item .badge', { text: '1' });
    await note.locator('.toast-act').click();
    await dialogOpen(b.page, 'A letter for the note test.');
    await b.page.locator('dialog[open] button', { hasText: 'Close' }).click();
    await unseen(b.page, '.letters-item .badge');
  }),
];
