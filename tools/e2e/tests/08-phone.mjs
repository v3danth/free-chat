// The phone layout (375 px): the Tonight, Lounge and Chats tabs along the
// bottom, their badges, the knock toast clear of the composer, no
// sideways scroll on any main screen, and a long staff name cut short
// with its badge kept whole.

import { assert, clearToasts, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { cardOf, deliverFrame, dialogOpen, knock, leaveDrift, openMe, said, sayInRoom, showSide, uniqueName, waitPhase, writeInChat } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const tab = (page, label) => page.locator('.phone-tabs .tab', { hasText: label });
const view = (page) => page.locator('#stage').getAttribute('data-view');

// tapMiddle taps the middle of a note the way a finger does, landing on
// whatever is there. A locator click would refuse a note that lets taps
// through, so it could never show where the tap went.
async function tapMiddle(page, note) {
  const box = await note.boundingBox();
  await page.touchscreen.tap(box.x + box.width / 2, box.y + box.height / 2);
}

// sideways is how far the page scrolls sideways; 0 means it fits.
const sideways = (page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

async function fits(page, where) {
  const over = await sideways(page);
  assert(over <= 0, `${where} scrolls sideways by ${over} px at 375 px`);
}

const overlaps = (a, b) => a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;

// staffNameRow measures the staff name inside root: whether its badge
// sits on the same row as the name's first letter, whether the badge ends
// inside box (root itself when no box is given), so nothing cuts it off,
// and whether the name is cut short.
const staffNameRow = (root, box = null) => root.evaluate((el, boxSelector) => {
  const name = el.querySelector('.who-name');
  const badge = name.querySelector('.tag.staff').getBoundingClientRect();
  const range = document.createRange();
  range.setStart(document.createTreeWalker(name, NodeFilter.SHOW_TEXT).nextNode(), 0);
  range.setEnd(range.startContainer, 1);
  const letter = range.getBoundingClientRect();
  const text = name.querySelector('.name-text');
  return {
    sameRow: Math.abs(letter.top + letter.height / 2 - (badge.top + badge.height / 2)) < letter.height / 2,
    whole: badge.right <= (boxSelector ? el.querySelector(boxSelector) : el).getBoundingClientRect().right + 0.5,
    cut: Boolean(text) && text.scrollWidth > text.clientWidth,
  };
}, box);

export default [
  test('phone: the enter screen fits', ['PHONE-9'], async (t) => {
    const p = await t.person({ label: 'Ola', kind: 'visitor', phone: true });
    await p.page.goto('/');
    await seen(p.page, 'form.make-card');
    await fits(p.page, 'the enter screen');
  }),

  test('phone: tabs, badges, knocking and the toast', [
    'PHONE-1', 'PHONE-2', 'PHONE-3', 'PHONE-4', 'PHONE-5', 'PHONE-6', 'PHONE-7', 'PHONE-8', 'PHONE-10', 'FEED-8',
  ], async (t) => {
    const a = await t.person({ label: 'Pat', phone: true });
    const b = await t.person({ label: 'Quo', phone: true });
    await fits(a.page, 'the Lounge');
    t.step('tabs');
    await tab(b.page, 'Tonight').click();
    assert(await view(b.page) === 'people', 'the Tonight tab did not show Tonight');
    await fits(b.page, 'Tonight');
    t.step('a mention while the room is not showing');
    await sayInRoom(a.page, said(`hey @${b.name}`));
    await toastSeen(b.page, `${a.name} mentioned you in the room`);
    await seen(b.page, '.phone-tabs .tab .badge', { text: '@1' });
    await tab(b.page, 'Lounge').click();
    assert(await view(b.page) === 'room', 'the Lounge tab did not show the Lounge');
    await unseen(b.page, '.phone-tabs .tab .badge', { text: '@1' });
    t.step('a knock: the toast clears the composer, the Chats tab counts it');
    await tab(a.page, 'Tonight').click();
    await knock(a.page, b.user.id, 'knock on a phone');
    assert(await view(a.page) === 'chats', 'knocking did not show the chat');
    await fits(a.page, 'a chat');
    const toast = await toastSeen(b.page, `${a.name} knocked`);
    const box = await b.page.locator('.pane.main .composer').boundingBox();
    assert(!overlaps(await toast.boundingBox(), box), 'the knock toast covers the Lounge composer');
    await seen(b.page, '.phone-tabs .tab .badge', { text: '1' });
    t.step('Chats, the chat, Back to the list');
    await tab(b.page, 'Chats').click();
    assert(await view(b.page) === 'chats', 'the Chats tab did not show chats');
    // The knock note takes taps and may sit over the first row (F126).
    await toast.locator('.toast-close').tap();
    await b.page.click(`.convo-item[data-peer="${a.user.id}"]`);
    await waitPhase(b.page, a.user.id, 'incoming');
    await fits(b.page, 'a knock');
    await b.page.locator('.convo-head button[aria-label="Back"]').click();
    await seen(b.page, `.chats[data-open="false"] .convo-item[data-peer="${a.user.id}"]`);
    t.step('sheets fit');
    await openMe(b.page, 'My card');
    await dialogOpen(b.page, 'My card');
    await fits(b.page, 'the My card sheet');
  }),

  test('phone: a tap on a mention note opens the Lounge at that line, never the chat under it', ['MENTION-24', 'PHONE-15'], async (t) => {
    const a = await t.person({ label: 'Uma', phone: true });
    const b = await t.person({ label: 'Vic', phone: true });
    t.step('Vic has a chat in the list and the Chats tab on screen: its first row sits under the notes');
    await tab(a.page, 'Tonight').click();
    await knock(a.page, b.user.id, 'a chat under the notes');
    await toastSeen(b.page, `${a.name} knocked`);
    await tab(b.page, 'Chats').click();
    await seen(b.page, `.chats[data-open="false"] .convo-item[data-peer="${a.user.id}"]`);
    await clearToasts(b.page);
    t.step('a tap on a note with no button closes it, and never opens the chat under it (finding F118)');
    await deliverFrame(b.page, { type: 'notice', code: 'e2e_note', text: 'A note with no button.' });
    await tapMiddle(b.page, await toastSeen(b.page, 'A note with no button.'));
    await never(async () => await view(b.page) !== 'chats' || await b.page.locator('.chats[data-open="true"]').count() > 0,
      'the tap on the note opening the chat under it');
    await unseen(b.page, '#toasts .toast', { text: 'A note with no button.', timeout: 1000 });
    t.step('Uma mentions Vic in the Lounge: a tap on the note opens the Lounge at that line (finding F118)');
    const words = said(`look up @${b.name}`);
    await sayInRoom(a.page, words);
    await tapMiddle(b.page, await toastSeen(b.page, `${a.name} mentioned you in the room`));
    await until(async () => await view(b.page) === 'room', 'the Lounge on screen after the tap');
    await seen(b.page, '#feed .line.jumped', { text: words });
    assert(await b.page.locator('.chats[data-open="true"]').count() === 0, 'the tap opened a private chat');
    await unseen(b.page, '.phone-tabs .tab .badge', { text: '@1' });
  }),

  test('phone: notes with a button, over a sheet, after Leave, and the closer note (finding F126)', ['PHONE-16', 'PHONE-17', 'FEED-10', 'LADDER-11', 'SESSION-21'], async (t) => {
    const a = await t.person({ label: 'Ula', phone: true });
    const b = await t.person({ label: 'Val', phone: true });
    const c = await t.person({ label: 'Wes', phone: true });
    t.step('Val has a chat in the list, on the Chats tab: its first row sits under the notes');
    await tab(a.page, 'Tonight').click();
    await knock(a.page, b.user.id, 'a chat under the notes');
    await toastSeen(b.page, `${a.name} knocked`);
    await tab(b.page, 'Chats').click();
    await seen(b.page, `.chats[data-open="false"] .convo-item[data-peer="${a.user.id}"]`);
    await clearToasts(b.page);
    t.step('a tap on the words of a note with a button reaches nothing under it; its close button closes it (PHONE-16)');
    await tab(c.page, 'Tonight').click();
    await knock(c.page, b.user.id, 'a second knock');
    const note = await toastSeen(b.page, `${c.name} knocked`);
    await tapMiddle(b.page, note.locator('span').first());
    await never(async () => await view(b.page) !== 'chats' || await b.page.locator('.chats[data-open="true"]').count() > 0,
      'the tap on the words of a note with a button opening the chat under it');
    await note.locator('.toast-close').tap();
    await unseen(b.page, '#toasts .toast', { text: `${c.name} knocked`, timeout: 1000 });
    t.step('a note shows over an open sheet, and a tap on it leaves the sheet open (PHONE-17)');
    await openMe(b.page);
    await deliverFrame(b.page, { type: 'notice', code: 'e2e_note', text: 'A note over the sheet.' });
    const over = await toastSeen(b.page, 'A note over the sheet.');
    const onTop = await over.evaluate((el) => {
      const r = el.getBoundingClientRect();
      return el.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2));
    });
    assert(onTop, 'the note is under the sheet');
    await tapMiddle(b.page, over);
    assert(await dialogOpen(b.page), 'a tap on the note closed the sheet');
    await b.page.keyboard.press('Escape');
    t.step('Ula asks to get closer while Val is elsewhere: a tap on the note opens that chat (LADDER-11)');
    await b.page.click(`.convo-item[data-peer="${a.user.id}"]`);
    await waitPhase(b.page, a.user.id, 'incoming');
    await writeInChat(b.page, `hi ${a.name}`);
    await waitPhase(a.page, b.user.id, 'open');
    await tab(b.page, 'Tonight').click();
    await a.page.locator(`.convo[data-peer="${b.user.id}"] .closer-bar button`, { hasText: 'Get closer' }).click();
    await tapMiddle(b.page, await toastSeen(b.page, `${a.name} wants to get closer.`));
    await seen(b.page, `.convo[data-peer="${a.user.id}"] .closer-bar`, { text: `${a.name} wants to get closer.` });
    t.step('Leave Drift takes the notes away with the session (SESSION-21)');
    await deliverFrame(b.page, { type: 'notice', code: 'e2e_note', text: 'A note from the session.' });
    await toastSeen(b.page, 'A note from the session.');
    await leaveDrift(b.page);
    await unseen(b.page, '#toasts .toast', { text: 'A note from the session.', timeout: 1000 });
  }),

  test('phone: a long word and right-to-left text stay in their box', ['PHONE-11', 'PHONE-12'], async (t) => {
    const longWord = 'Supercalifragilisticexpialidocious'.repeat(3);
    const arabic = 'مرحبا بالجميع، أنا هنا للحديث!';
    const a = await t.person({ label: 'Rae', phone: true, tab: 'Tonight', card: { about: longWord } });
    const b = await t.person({ label: 'Sol', phone: true, card: { about: arabic } });
    t.step('a long word in a message wraps');
    await sayInRoom(b.page, `${longWord} ${said('long')}`);
    await fits(b.page, 'the Lounge with a long word');
    t.step('a long word in a card wraps, in the card and in its sheet');
    await showSide(b.page, 'Tonight');
    await seen(b.page, `[data-person="${a.user.id}"]`);
    await fits(b.page, 'Tonight with a long About');
    await b.page.click(`[data-key="card-${a.user.id}"]`);
    const about = await seen(b.page, 'dialog[open] .person-sheet .about');
    const box = await about.evaluate((el) => el.scrollWidth - el.clientWidth);
    assert(box <= 0, `the About line is ${box} px wider than its box`);
    await fits(b.page, 'the person sheet with a long About');
    await b.page.keyboard.press('Escape');
    t.step('Arabic reads right to left: its first letter is at the right edge');
    await showSide(a.page, 'Tonight');
    await a.page.click(`[data-key="card-${b.user.id}"]`);
    const rtl = await seen(a.page, 'dialog[open] .person-sheet .about');
    const firstLetterAtRight = await rtl.evaluate((el) => {
      const range = document.createRange();
      range.setStart(el.firstChild, 0);
      range.setEnd(el.firstChild, 1);
      const letter = range.getBoundingClientRect();
      const line = el.getBoundingClientRect();
      return line.right - letter.right < 8;
    });
    assert(firstLetterAtRight, 'Arabic text started on the left');
  }),

  test('phone: text boxes are 16 px, so iPhone Safari does not zoom in on them', ['PHONE-13'], async (t) => {
    const small = (page) => page.evaluate(() => [...document.querySelectorAll('input, textarea, select')]
      .filter((el) => !['checkbox', 'radio', 'range', 'hidden', 'file'].includes(el.type) && el.offsetParent)
      .map((el) => [el.name || el.id || el.className, parseFloat(getComputedStyle(el).fontSize)])
      .filter(([, size]) => size < 16));
    const v = await t.person({ label: 'Zed', kind: 'visitor', phone: true });
    await v.page.goto('/');
    await seen(v.page, 'form.make-card input[name=name]');
    let under = await small(v.page);
    assert(!under.length, `enter card fields under 16 px: ${JSON.stringify(under)}`);
    const a = await t.person({ label: 'Yul', phone: true });
    await seen(a.page, '#room-input');
    under = await small(a.page);
    assert(!under.length, `room fields under 16 px: ${JSON.stringify(under)}`);
  }),

  test('phone: a long staff name is cut, never its badge', ['PHONE-14 (fake frame)'], async (t) => {
    const a = await t.person({ label: 'Uma', phone: true });
    // 23 letters, then _ and 8 digits: 32, the longest name the server takes.
    const b = await t.person({ label: 'Vic', phone: true, card: { name: uniqueName('the_longest_name_anyone') } });
    t.step('Vic shows as a moderator: no staff account in the suite has a name this long');
    // Vic's real join has arrived once the card shows, so it cannot undo the fake one.
    await cardOf(a.page, b.user.id);
    await deliverFrame(a.page, { type: 'presence', event: 'join', user_id: b.user.id, user: { id: b.user.id, kind: 'guest', role: 'moderator', name: b.name, gender: 'female', age: 25, online_since: Math.floor(Date.now() / 1000) } });
    await showSide(a.page, 'Lounge');
    t.step('the line: the name is cut, the badge stays whole beside it');
    const text = said('a line from staff');
    await sayInRoom(b.page, text);
    const line = await seen(a.page, '#feed .line', { text });
    const onLine = await staffNameRow(line, '.body');
    assert(onLine.sameRow && onLine.whole && onLine.cut, `the line: ${JSON.stringify(onLine)}`);
    await fits(a.page, 'the Lounge with a long staff name');
    t.step('the @ list: the same, on one row');
    await a.page.fill('#room-input', `@${b.name.slice(0, 16)}`);
    const option = await seen(a.page, '.mention-pop .mention-opt', { text: b.name });
    const inPicker = await staffNameRow(option);
    assert(inPicker.sameRow && inPicker.whole && inPicker.cut, `the @ list: ${JSON.stringify(inPicker)}`);
    await a.page.fill('#room-input', '');
    t.step('the person sheet shows the whole name');
    await line.locator('.meta button.who-name').click();
    const heading = await seen(a.page, 'dialog[open] .person-sheet h3', { text: b.name });
    const over = await heading.evaluate((el) => el.scrollWidth - el.clientWidth);
    assert(over <= 0, `the name in the sheet is ${over} px wider than its box`);
    await a.page.keyboard.press('Escape');
    t.step('the chat header, with the chat as wide as the screen, and the chat list');
    await knock(a.page, b.user.id, said('knock on staff'));
    const head = await staffNameRow(a.page.locator(`.convo[data-peer="${b.user.id}"] .convo-head`), '.who b');
    assert(head.sameRow && head.whole && head.cut, `the chat header: ${JSON.stringify(head)}`);
    const leave = await a.page.locator(`[data-key="leave-${b.user.id}"]`).boundingBox();
    assert(leave.x + leave.width <= a.page.viewportSize().width, `Leave ends at ${Math.round(leave.x + leave.width)} px, off the screen`);
    await fits(a.page, 'a chat with a long staff name');
    // The chat was opened from their profile, so Back returns there.
    await a.page.locator('.convo-head button[aria-label="Back"]').click();
    await seen(a.page, `dialog[open] #person-sheet[data-person="${b.user.id}"]`);
    await a.page.keyboard.press('Escape');
    await showSide(a.page, 'Chats');
    const row = await seen(a.page, `.chats[data-open="false"] .convo-item[data-peer="${b.user.id}"]`);
    const inList = await staffNameRow(row, '.t b');
    assert(inList.sameRow && inList.whole && inList.cut, `the chat list: ${JSON.stringify(inList)}`);
  }),
];
