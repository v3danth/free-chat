// Rooms admins open and close, which room the Lounge shows, and the Rooms
// sheet behind the Lounge's title, where people switch, join and leave.
// These run against canned /admin/rooms answers (lib/fake-desk.mjs), so
// each test starts as an admin or a moderator with known rooms. Like the
// hub, the fake pushes the new room list to the page; the page itself is
// the real one, served by the real server. Real staff sign-in, against the
// real server, is in 13-staff.mjs, and internal/chat/rooms_test.go walks
// the same life against the real hub.

import { assert, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { deliverFakeFrame, deskMain, installFakeDesk, onFakeDesk } from '../lib/fake-desk.mjs';
import {
  RUN, chimeCount, deliverFrame, dropSocket, helloCount, listenForChimes, said, sayInRoom, sendRaw, showSide, waitLive,
} from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const MAIN = { id: 1, slug: 'the-room', name: 'The Room', people: 3 };

async function admin(t, label, { role = 'admin', rooms, own, path = '/#desk', before } = {}) {
  const p = await t.person({ label, kind: 'visitor' });
  const d = await installFakeDesk(p, role, { rooms, own });
  if (before) await p.ctx.addInitScript(before);
  await p.page.goto(path);
  if (path === '/') await showSide(p.page, 'Lounge');
  return { p, d };
}

const roomRow = (page, name) => page.locator(`${deskMain} #desk-rooms > *`, { hasText: name }).first();
const sent = (page) => page.evaluate(() => window.__desk.sent.filter((f) => f.type === 'join' || f.type === 'leave'));
const feedSays = (page, text) => seen(page, '#feed .line', { text });

// The @ list in the Lounge's box, and a way to ask it for a name: it is
// drawn as each key is typed, so a check for someone who has just come
// into a room types again until the list catches up.
const offered = (page, name) => page.locator('.mention-pop .mention-opt', { hasText: name });
async function typeAt(page, name) {
  await page.fill('#room-input', '');
  await page.type('#room-input', `@${name}`);
}
const offeredOnceTyped = (page, name) => until(async () => {
  await typeAt(page, name);
  return offered(page, name).count();
}, `${name} offered`);

// showRoom puts the room labelled label on screen through the Rooms
// sheet. The label must match whole: every place lounge has "lounge" in it.
async function showRoom(page, label) {
  await page.click('#room-head .room-switch');
  await page.locator('dialog[open] .room-row').filter({ has: page.getByText(label, { exact: true }) }).locator('.room-open').click();
}
const isMainOnScreen = async (page) => (await page.locator('#room-head .room-name').textContent()) === 'Lounge';

// focusedControl is the focused control's text and the label of the
// Rooms sheet row it is on. Outside the rows it gives the element's tag
// instead, so a failure says where focus went. The sheet draws itself
// again while open, and focus must stay where the person left it.
const focusedControl = (page) => page.evaluate(() => {
  const el = document.activeElement;
  const row = el?.closest('.room-row');
  return { text: row ? el.textContent : el?.tagName.toLowerCase() ?? '', row: row?.querySelector('.room-label')?.textContent ?? '' };
});

// hereLabel is the label of the open sheet's row for the room on screen,
// matched whole: every place lounge has "lounge" in it.
const hereLabel = (page) => page.locator('dialog[open] .room-row.here .room-label').textContent();

export default [
  test('rooms: an admin opens, renames and closes a room from the desk', onFakeDesk([
    'DESK-25', 'DESK-26', 'DESK-27', 'DESK-28', 'DESK-29', 'DESK-30', 'ROOM-1',
  ]), async (t) => {
    t.step('the Lounge is the main room');
    const { p } = await admin(t, 'Ada', { path: '/' });
    await seen(p.page, '#room-head', { text: 'Lounge' });

    p.expectHttpError('/admin/rooms');
    t.step('open a room');
    await p.page.goto('/#desk');
    await p.page.locator('.desk nav button', { hasText: 'Rooms' }).click();
    await seen(p.page, `${deskMain} #desk-rooms`, { text: '3 people in it now' });
    assert(!(await roomRow(p.page, 'The Room').locator('button', { hasText: 'Close' }).count()), 'the main room offers Close');
    const name = p.page.locator(`${deskMain} .room-form input[name="room-name"]`);
    await name.fill('Night owls');
    await p.page.locator(`${deskMain} .room-form button`, { hasText: 'Open room' }).click();
    await toastSeen(p.page, 'Night owls is open.');
    await seen(p.page, `${deskMain} #desk-rooms`, { text: 'Night owls' });

    t.step('a taken or bad name: the server says why in the form');
    await p.page.locator(`${deskMain} .room-form input[name="room-name"]`).fill('night OWLS');
    await p.page.locator(`${deskMain} .room-form button`, { hasText: 'Open room' }).click();
    await seen(p.page, '#toasts .toast.bad', { text: 'A room with that name is already open.' });
    await p.page.locator(`${deskMain} .room-form input[name="room-name"]`).fill('<script>');
    await p.page.locator(`${deskMain} .room-form button`, { hasText: 'Open room' }).click();
    await seen(p.page, '#toasts .toast.bad', { text: 'A room name is 2 to 32' });

    t.step('rename: a refused name keeps the sheet open');
    await roomRow(p.page, 'Night owls').locator('button', { hasText: 'Rename' }).click();
    const field = p.page.locator('dialog[open] input[name="room-name"]');
    await field.fill('The Room');
    await p.page.locator('dialog[open] button', { hasText: 'Rename' }).click();
    await seen(p.page, '#toasts .toast.bad', { text: 'A room with that name is already open.' });
    await field.fill('Early birds');
    await p.page.locator('dialog[open] button', { hasText: 'Rename' }).click();
    await toastSeen(p.page, 'Renamed to Early birds.');
    await unseen(p.page, 'dialog[open]');
    await seen(p.page, `${deskMain} #desk-rooms`, { text: 'Early birds' });

    t.step('a new room does not move the Lounge, and no picker shows');
    await p.page.locator('.topbar button', { hasText: 'Back to chat' }).click();
    await showSide(p.page, 'Lounge');
    await seen(p.page, '#room-head', { text: 'Lounge' });
    assert(!(await p.page.locator('#room-head select').count()), 'a room picker showed');

    t.step('close it, after a confirm');
    await p.page.goto('/#desk');
    await p.page.locator('.desk nav button', { hasText: 'Rooms' }).click();
    await roomRow(p.page, 'Early birds').locator('button', { hasText: 'Close' }).click();
    await seen(p.page, 'dialog[open]', { text: 'Close Early birds?' });
    await seen(p.page, 'dialog[open]', { text: 'Nobody is in it now.' });
    await p.page.locator('dialog[open] button.danger', { hasText: 'Close room' }).click();
    await toastSeen(p.page, 'Early birds is closed.');
    await until(async () => !(await roomRow(p.page, 'Early birds').count()), 'the closed room left the list');

    t.step('a moderator has no Rooms page');
    const { p: mod } = await admin(t, 'Mo', { role: 'moderator' });
    await seen(mod.page, '.overview .tiles');
    assert(!(await mod.page.locator('.desk nav button', { hasText: 'Rooms' }).count()), 'a moderator sees the Rooms tab');
  }),

  test('rooms: the Lounge shows the room the server names; it closes and you are moved', onFakeDesk([
    'ROOM-5',
  ]), async (t) => {
    const rooms = [MAIN, { id: 2, slug: 'cricket', name: 'Cricket', people: 0 }];
    const { p } = await admin(t, 'Bea', { rooms, own: { first_room: 2 }, path: '/' });
    await feedSays(p.page, 'hello from room 2');
    await seen(p.page, '#room-head', { text: 'Cricket lounge' });
    await p.page.fill('#room-input', 'is anyone watching');
    await p.page.press('#room-input', 'Enter');
    await until(() => p.page.evaluate(() => window.__desk.sent.some((f) => f.type === 'chat' && f.room_id === 2)), 'the line went to that room');
    t.step('the room closes: back in the main room, told why');
    await deliverFakeFrame(p.page, { type: 'rooms', rooms: [{ id: 1, name: 'The Room' }] });
    await toastSeen(p.page, 'Cricket closed. Back in The Room.');
    await feedSays(p.page, 'hello from room 1');
    await seen(p.page, '#room-head', { text: 'Lounge' });
    assert(!(await sent(p.page)).some((f) => f.type === 'leave'), 'a room was left; a closed one needs no leave');
  }),

  test('rooms: an open Rooms sheet follows rooms that open and close', onFakeDesk([
    'ROOM-24',
  ]), async (t) => {
    const { p } = await admin(t, 'Cy', { path: '/' });
    await feedSays(p.page, 'hello from room 1');
    await p.page.click('#room-head .room-switch');
    await seen(p.page, 'dialog[open] .room-row.here', { text: 'Lounge' });
    t.step('a room opens while the sheet is open: it shows under More rooms at once');
    await deliverFakeFrame(p.page, { type: 'rooms', rooms: [{ id: 1, name: 'The Room' }, { id: 3, name: 'Night owls' }] });
    const owls = p.page.locator('dialog[open] .room-row', { hasText: 'Night owls' });
    await seen(owls, 'button.btn', { text: 'Join' });
    t.step('a held Enter on Join joins once: focus stays on the button, and a repeat must not turn it over again');
    await owls.locator('button.btn').focus();
    for (let i = 0; i < 5; i++) await p.page.keyboard.down('Enter');
    await p.page.keyboard.up('Enter');
    await seen(owls, 'button.btn', { text: 'Leave' });
    const toggles = (await sent(p.page)).filter((f) => f.room_id === 3).map((f) => f.type);
    assert(toggles.join() === 'join', `a held Enter sent ${toggles.join(', ')}; want one join`);
    t.step('it closes while its row has focus: the row goes at once, and focus moves to the room on screen');
    await owls.locator('.room-open').focus();
    await deliverFakeFrame(p.page, { type: 'rooms', rooms: [{ id: 1, name: 'The Room' }] });
    await until(async () => !(await owls.count()), 'the closed room off the open sheet');
    const focus = await focusedControl(p.page);
    assert(focus.row === 'Lounge', `focus went to "${focus.row || focus.text}", not the room on screen`);
    t.step('on a phone with many rooms: Join on a low row moves it up, and its button stays in view');
    await p.page.setViewportSize({ width: 375, height: 812 });
    await deliverFakeFrame(p.page, { type: 'rooms', rooms: [{ id: 1, name: 'The Room' }, ...Array.from({ length: 20 }, (_, i) => ({ id: 100 + i, name: `Room no ${i + 1}` }))] });
    const low = p.page.locator('dialog[open] .room-row', { hasText: 'Room no 15' });
    await low.locator('button.btn').focus();
    await p.page.keyboard.press('Enter');
    await seen(low, 'button.btn', { text: 'Leave' });
    const inView = await p.page.evaluate(() => {
      const box = document.querySelector('dialog[open] .rooms-list').getBoundingClientRect();
      const at = document.activeElement.getBoundingClientRect();
      return at.top >= box.top && at.bottom <= box.bottom;
    });
    assert(inView, 'the focused Leave is out of view after Join moved its row up');
  }),

  test('rooms: in the place and tag rooms at once, the city lounge first, others quiet', onFakeDesk([
    'ROOM-10',
  ]), async (t) => {
    const own = { places: [{ id: 7, name: 'Mumbai' }, { id: 8, name: 'India' }], tag_rooms: [{ id: 9, name: '#cricket' }], first_room: 7 };
    const { p } = await admin(t, 'Dev', { own, path: '/' });
    t.step('the city room is shown first, and nothing is joined by hand');
    await feedSays(p.page, 'hello from room 7');
    await seen(p.page, '#room-head', { text: 'Mumbai lounge' });
    assert((await sent(p.page)).length === 0, 'the page joined rooms the server already put it in');
    t.step('a line in another room stays out of the Lounge');
    const line = (room, text) => deliverFakeFrame(p.page, { type: 'chat', id: 6000 + room, room_id: room, sender_id: 11, name: 'ravi', content: text });
    await line(1, 'over in the main room');
    await never(async () => (await p.page.locator('#feed .line', { hasText: 'over in the main room' }).count()) > 0, 'a line from another room showed in the Lounge');
    t.step('a mention in a room not on screen still reaches them, and names the room');
    await line(9, 'hey @staffer who is batting?');
    await toastSeen(p.page, 'ravi mentioned you in #cricket');
  }),

  test('rooms: @ offers the people the server lists for the room; hiding the city or taking off a tag leaves its room', onFakeDesk([
    'MENTION-9', 'MENTION-10', 'MENTION-11', 'ROOM-20', 'ROOM-22', 'ROOM-24',
  ]), async (t) => {
    const own = { places: [{ id: 7, name: 'Mumbai' }, { id: 8, name: 'India' }], tag_rooms: [{ id: 9, name: '#cricket' }], first_room: 7 };
    const { p } = await admin(t, 'Dev', { own, path: '/' });
    const deliver = (frame) => deliverFakeFrame(p.page, frame);
    await feedSays(p.page, 'hello from room 7');
    t.step('before its list comes, the city lounge offers nobody');
    await typeAt(p.page, 'ma');
    await never(() => offered(p.page, 'maya').count(), 'someone was offered in a room with no list yet');
    t.step('its list: maya is offered, rahul, online but not in it, is not');
    await deliver({ type: 'room_people', room_id: 7, ids: [1, 10] });
    await offeredOnceTyped(p.page, 'maya');
    await typeAt(p.page, 'ra');
    await never(() => offered(p.page, 'rahul').count(), 'rahul, not in the room, was offered');
    t.step('rahul comes in and maya goes out');
    await deliver({ type: 'room_people', room_id: 7, in: [11], out: [10] });
    await offeredOnceTyped(p.page, 'rahul');
    await typeAt(p.page, 'ma');
    await never(() => offered(p.page, 'maya').count(), 'maya, who went out, was offered');
    t.step('a line naming maya, now out of the room, does not mark her');
    await p.page.fill('#room-input', '');
    await deliver({ type: 'chat', id: 6100, room_id: 7, sender_id: 11, name: 'rahul', content: 'ask @maya or @staffer' });
    await seen(p.page, '#feed .line .mention.me', { text: '@staffer' });
    assert(!(await p.page.locator('#feed .line .mention', { hasText: '@maya' }).count()), 'maya was marked in a room she is not in');
    t.step('someone who goes offline leaves the list, and coming back online alone does not bring them back');
    await deliver({ type: 'presence', event: 'leave', user_id: 11 });
    await deliver({ type: 'presence', event: 'join', user_id: 11, user: { id: 11, kind: 'guest', role: 'user', name: 'rahul', gender: 'male', age: 31, tags: [] } });
    await typeAt(p.page, 'ra');
    await never(() => offered(p.page, 'rahul').count(), 'rahul was offered after leaving the room by going offline');
    t.step('the main room offers everyone online');
    await p.page.fill('#room-input', '');
    await showRoom(p.page, 'Lounge');
    await until(() => isMainOnScreen(p.page), 'the main room on screen');
    await offeredOnceTyped(p.page, 'maya');
    t.step('hiding the city with the sheet open: its lounge leaves the open sheet at once, the page moves to the main room, and sends no leave');
    await p.page.fill('#room-input', '');
    await showRoom(p.page, 'Mumbai lounge');
    await seen(p.page, '#room-head', { text: 'Mumbai lounge' });
    await p.page.click('#room-head .room-switch');
    await until(async () => (await hereLabel(p.page)) === 'Mumbai lounge', 'the city lounge shown on the open sheet');
    await deliver({ type: 'places', places: [{ id: 8, name: 'India' }], tag_rooms: [{ id: 9, name: '#cricket' }] });
    await until(async () => !(await p.page.locator('dialog[open] .room-row', { hasText: 'Mumbai' }).count()), 'the hidden city off the open sheet');
    await until(async () => (await hereLabel(p.page)) === 'Lounge', 'the open sheet shows the main room on screen');
    await p.page.keyboard.press('Escape');
    await until(() => isMainOnScreen(p.page), 'back in the main room');
    await feedSays(p.page, 'hello from room 1');
    await p.page.click('#room-head .room-switch');
    await seen(p.page, 'dialog[open] .room-row', { text: 'India lounge' });
    await seen(p.page, 'dialog[open] .room-row', { text: '#cricket' });
    assert(!(await p.page.locator('dialog[open] .room-row', { hasText: 'Mumbai' }).count()), 'the city lounge is still on the sheet');
    await p.page.keyboard.press('Escape');
    t.step('taking #cricket off the card: its room leaves the sheet the same way, with no leave sent');
    await showRoom(p.page, '#cricket');
    await seen(p.page, '#room-head', { text: '#cricket' });
    await deliver({ type: 'places', places: [{ id: 8, name: 'India' }], tag_rooms: [] });
    await until(() => isMainOnScreen(p.page), 'back in the main room');
    await p.page.click('#room-head .room-switch');
    await seen(p.page, 'dialog[open] .room-row', { text: 'India lounge' });
    assert(!(await p.page.locator('dialog[open] .room-row', { hasText: '#cricket' }).count()), 'the tag room is still on the sheet');
    assert(!(await sent(p.page)).some((f) => f.type === 'leave'), 'the page sent a leave; the server has already left the rooms');
  }),
  test('rooms: the Rooms sheet switches, leaves and joins a room', [
    'ROOM-13', 'ROOM-14', 'ROOM-15', 'ROOM-16', 'ROOM-17', 'ROOM-18', 'ROOM-19', 'ROOM-23', 'ROOM-24',
  ], async (t) => {
    const p = await t.person({ label: 'Rua', card: { tags: ['night owl'] } });
    const other = await t.person({ label: 'Sid', card: { tags: ['night owl'] } });
    // The server puts each newcomer in their rooms just after hello; a
    // history per room (main and the tag room) says it is done. A line sent
    // before that arrives as history, not as a new line, and is not counted.
    for (const who of [p, other]) {
      await until(() => who.page.evaluate(() => (window.__e2e.frames.history || 0) >= 2), 'both room histories');
    }
    const sheetRow = (name) => p.page.locator('dialog[open] .room-row', { hasText: name }).first();
    t.step('the title opens the sheet: the Lounge and the tag room are yours, the Lounge shows');
    await p.page.click('#room-head .room-switch');
    await seen(p.page, 'dialog[open] .rooms-sheet');
    await seen(p.page, 'dialog[open] .room-row.here', { text: 'Lounge' });
    await seen(p.page, 'dialog[open] .room-row', { text: 'night owl' });
    assert(!(await sheetRow('Lounge').locator('button.btn').count()), 'the main room offers Leave');
    await p.page.keyboard.press('Escape');
    t.step('a line in the tag room stays quiet and is counted on the open sheet at once');
    await other.page.click('#room-head .room-switch');
    await other.page.locator('dialog[open] .room-open', { hasText: 'night owl' }).click();
    await seen(other.page, '#room-head', { text: 'night owl' });
    // The sheet opens first and the line comes after: before F83 it was
    // drawn once, on opening, and never counted this line.
    await p.page.click('#room-head .room-switch');
    await seen(p.page, 'dialog[open] .room-row', { text: 'night owl' });
    assert(!(await sheetRow('night owl').locator('.room-new').count()), 'the tag room counted a line before any was sent');
    await sheetRow('night owl').locator('.room-open').focus();
    await other.page.fill('#room-input', 'owls only here');
    await other.page.press('#room-input', 'Enter');
    await seen(p.page, 'dialog[open] .room-row .room-new', { text: '1 new' });
    const counted = await focusedControl(p.page);
    assert(counted.row.includes('night owl'), `the count moved the focus to "${counted.row}"`);
    await p.page.keyboard.press('Escape');
    await p.page.click('#room-head .room-switch');
    await seen(p.page, 'dialog[open] .room-row .room-new', { text: '1 new' });
    t.step('a reconnect with the sheet open draws it again: hello starts the counts over, and the open sheet shows that');
    const dropped = await helloCount(p.page);
    await dropSocket(p.page);
    await waitLive(p.page, dropped);
    await seen(p.page, 'dialog[open] .rooms-sheet');
    await seen(sheetRow('night owl'), '.room-open');
    await until(async () => !(await sheetRow('night owl').locator('.room-new').count()), 'the cleared count off the open sheet');
    t.step('tapping it shows that room and its lines');
    await sheetRow('night owl').locator('.room-open').click();
    await seen(p.page, '#room-head', { text: 'night owl' });
    await seen(p.page, '#feed .line', { text: 'owls only here' });
    t.step('Leave the room on screen, by keyboard: back in the Lounge, the room moves to More rooms, focus stays on its button');
    await p.page.click('#room-head .room-switch');
    await sheetRow('night owl').locator('button.btn', { hasText: 'Leave' }).focus();
    await p.page.keyboard.press('Enter');
    await seen(p.page, 'dialog[open] .rooms-title', { text: 'More rooms' });
    await seen(p.page, '#room-head', { text: 'Lounge' });
    const left = await focusedControl(p.page);
    assert(left.text === 'Join' && left.row.includes('night owl'), `focus went to "${left.text}" in "${left.row}", not the room's Join`);
    t.step('a reconnect keeps it left, and the server sends no lines from it');
    await p.page.keyboard.press('Escape');
    const before = await helloCount(p.page);
    await dropSocket(p.page);
    await waitLive(p.page, before);
    await p.page.click('#room-head .room-switch');
    await seen(sheetRow('night owl'), 'button.btn', { text: 'Join' });
    await p.page.keyboard.press('Escape');
    await other.page.fill('#room-input', 'nobody who left hears this');
    await other.page.press('#room-input', 'Enter');
    await seen(other.page, '#feed .line', { text: 'nobody who left hears this' });
    await p.page.click('#room-head .room-switch');
    await never(() => sheetRow('night owl').locator('.room-new').count(), 'a room that was left counted new lines', 1500);
    t.step('Join it again from More rooms; a reconnect keeps it joined');
    await sheetRow('night owl').locator('button.btn', { hasText: 'Join' }).click();
    await seen(sheetRow('night owl'), 'button.btn', { text: 'Leave' });
    await p.page.keyboard.press('Escape');
    const again = await helloCount(p.page);
    await dropSocket(p.page);
    await waitLive(p.page, again);
    await p.page.click('#room-head .room-switch');
    await seen(sheetRow('night owl'), 'button.btn', { text: 'Leave' });
  }),

  test('rooms: a removed line leaves the count; a refused Leave or Join is put back (review notes 70, 71)', ['ROOM-25', 'ROOM-26'], async (t) => {
    const tag = `larks ${RUN}`;
    const p = await t.person({ label: 'Vio', card: { tags: [tag] } });
    const other = await t.person({ label: 'Wim', card: { tags: [tag] } });
    for (const who of [p, other]) {
      await until(() => who.page.evaluate(() => (window.__e2e.frames.history || 0) >= 2), 'both room histories');
    }
    const row = () => p.page.locator('dialog[open] .room-row', { hasText: tag }).first();
    t.step('a line in the tag room counts as 1 new; its removal takes the count away');
    await other.page.click('#room-head .room-switch');
    await other.page.locator('dialog[open] .room-open', { hasText: tag }).click();
    await seen(other.page, '#room-head', { text: tag });
    const words = said('a lark line');
    await sayInRoom(other.page, words);
    const id = Number(await (await seen(other.page, '#feed .line', { text: words })).getAttribute('data-id'));
    await p.page.click('#room-head .room-switch');
    await seen(row(), '.room-new', { text: '1 new' });
    await deliverFrame(p.page, { type: 'removed', message_id: id });
    await unseen(row(), '.room-new', { timeout: 1000 });
    t.step('a Leave the server refuses: the room stays joined');
    // The frames never reach the server, so it keeps its own view; the
    // refusal is the one it would send.
    await p.page.evaluate(() => {
      const ws = window.__e2e.sockets.at(-1);
      const send = ws.send.bind(ws);
      ws.send = (data) => { if (!['leave', 'join'].includes(window.__wire.command(data).type)) send(data); };
    });
    const roomId = Number(await row().getAttribute('data-room'));
    const slowDown = { type: 'error', code: 'RATE_LIMITED', error: 'slow down, you are sending too fast' };
    await row().locator('button.btn', { hasText: 'Leave' }).click();
    await seen(row(), 'button.btn', { text: 'Join' });
    await deliverFrame(p.page, { ...slowDown, command: 'leave', room_id: roomId });
    await seen(row(), 'button.btn', { text: 'Leave' });
    t.step('a refusal of something else while a Leave waits leaves the Leave as it is (F128)');
    await row().locator('button.btn', { hasText: 'Leave' }).click();
    await seen(row(), 'button.btn', { text: 'Join' });
    await deliverFrame(p.page, slowDown); // a refused message: no command, no room
    await deliverFrame(p.page, { ...slowDown, command: 'leave', room_id: roomId + 1000 });
    await never(async () => (await row().locator('button.btn', { hasText: 'Leave' }).count()) > 0, 'another refusal undid the Leave', 1500);
    await new Promise((r) => setTimeout(r, 2000)); // the Leave's wait for a refusal ends: it was taken
    t.step('a Join the server refuses: the room goes back to More rooms; another refusal does not');
    await row().locator('button.btn', { hasText: 'Join' }).click();
    await seen(row(), 'button.btn', { text: 'Leave' });
    await deliverFrame(p.page, { type: 'error', code: 'NOT_FOUND', error: 'they are not available' });
    await never(async () => (await row().locator('button.btn', { hasText: 'Join' }).count()) > 0, 'another refusal undid the Join', 1000);
    await deliverFrame(p.page, { type: 'error', code: 'NOT_FOUND', error: 'that room does not exist', command: 'join', room_id: roomId });
    await seen(row(), 'button.btn', { text: 'Join' });
  }),

  test('rooms: @ offers and marks only the people in the room on screen', [
    'MENTION-9', 'MENTION-10', 'MENTION-11', 'MENTION-12', 'REPLY-9', 'ROOM-21',
  ], async (t) => {
    // A tag of this run's own, so its room holds only these people.
    const tag = `stars ${RUN}`;
    const tagRoom = `#${tag}`;
    const rua = await t.person({ label: 'Rua', card: { tags: [tag] } });
    const sid = await t.person({ label: 'Sid', card: { tags: [tag] } });
    const tia = await t.person({ label: 'Tia' });
    await until(() => rua.page.locator(`[data-person="${tia.user.id}"]`).count(), 'Tia on Rua\'s list');
    t.step('in the tag room, @ offers Sid, who is in it, and never Tia, who is not');
    await showRoom(rua.page, tagRoom);
    await seen(rua.page, '#room-head', { text: tagRoom });
    await offeredOnceTyped(rua.page, sid.name);
    await typeAt(rua.page, tia.name);
    await never(() => offered(rua.page, tia.name).count(), 'Tia, who is not in the room, was offered');
    t.step('a line there marks Sid and not Tia; Sid is told which room, Tia hears nothing');
    await rua.page.fill('#room-input', `@${sid.name} @${tia.name} ${said('look up')}`);
    await rua.page.press('#room-input', 'Enter');
    await seen(rua.page, '#feed .line .mention', { text: `@${sid.name}` });
    assert(!(await rua.page.locator('#feed .line .mention', { hasText: `@${tia.name}` }).count()), 'Tia was marked in a room she is not in');
    await toastSeen(sid.page, `${rua.name} mentioned you in ${tagRoom}`);
    await never(() => tia.page.locator('#toasts .toast', { hasText: 'mentioned you' }).count(), 'Tia was told of a line in a room she is not in');
    t.step('a reply half-made in this room does not follow me to another (REPLY-9)');
    await rua.page.locator('#feed .line .mention', { hasText: `@${sid.name}` }).locator('xpath=ancestor::div[contains(concat(" ", @class, " "), " line ")][1]').locator('[aria-label="Reply"]').click();
    await seen(rua.page, '.reply-slot .reply-bar');
    t.step('in the Lounge, everyone online is offered');
    await showRoom(rua.page, 'Lounge');
    await unseen(rua.page, '.reply-slot .reply-bar');
    await until(() => isMainOnScreen(rua.page), 'the main room on screen');
    await offeredOnceTyped(rua.page, tia.name);
    t.step('Sid leaves the tag room: there, @ offers him no more');
    await sid.page.click('#room-head .room-switch');
    await sid.page.locator('dialog[open] .room-row', { hasText: tag }).locator('button.btn', { hasText: 'Leave' }).click();
    await seen(sid.page, 'dialog[open] .rooms-title', { text: 'More rooms' });
    await sid.page.keyboard.press('Escape');
    await rua.page.fill('#room-input', '');
    await showRoom(rua.page, tagRoom);
    await seen(rua.page, '#room-head', { text: tagRoom });
    await until(async () => {
      await typeAt(rua.page, sid.name);
      return !(await offered(rua.page, sid.name).count());
    }, 'Sid, who left the room, no longer offered');
    t.step('a join by hand for a tag room that is not yours is refused as if it did not exist');
    await rua.page.fill('#room-input', '');
    await rua.page.click('#room-head .room-switch');
    const tagRoomId = Number(await rua.page.locator('dialog[open] .room-row', { hasText: tag }).getAttribute('data-room'));
    await rua.page.keyboard.press('Escape');
    await sendRaw(tia.page, { type: 'join', room_id: tagRoomId });
    await toastSeen(tia.page, 'that room does not exist');
  }),

  test('rooms: another room on screen takes the jump button away (finding F126)', ['FEED-10'], async (t) => {
    const tag = `moths ${RUN}`;
    const yul = await t.person({ label: 'Yul', card: { tags: [tag] } });
    const zed = await t.person({ label: 'Zed', card: { tags: [tag] } });
    t.step('Zed reads up in the Lounge, made short so a few lines scroll');
    if (!(await isMainOnScreen(zed.page))) await showRoom(zed.page, 'Lounge');
    await zed.page.evaluate(() => { document.querySelector('#feed').style.maxHeight = '24px'; });
    for (let i = 0; i < 3; i++) {
      const line = said(`filler ${i} from yul`);
      await sayInRoom(yul.page, line);
      await seen(zed.page, '#feed .line .text', { text: line });
    }
    await zed.page.evaluate(() => {
      const feed = document.querySelector('#feed');
      feed.scrollTop = 0;
      feed.dispatchEvent(new Event('scroll'));
    });
    await sayInRoom(yul.page, said('news while zed reads'));
    await seen(zed.page, '#feed-jump', { text: '1 new message' });
    t.step('the tag room on screen: no jump button left over from the Lounge');
    await showRoom(zed.page, `#${tag}`);
    await seen(zed.page, '#room-head', { text: `#${tag}` });
    await unseen(zed.page, '#feed-jump', { timeout: 1000 });
  }),

  test('rooms: a click on a mention note puts its room and line on screen', ['MENTION-25'], async (t) => {
    const tag = `comets ${RUN}`;
    const tagRoom = `#${tag}`;
    const wyn = await t.person({ label: 'Wyn', card: { tags: [tag] } });
    const xan = await t.person({ label: 'Xan', card: { tags: [tag] } });
    const clickMiddle = async (note) => {
      const box = await note.boundingBox();
      await xan.page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
    };
    t.step('Xan has the main room on screen; Wyn mentions Xan in the tag room');
    if (!(await isMainOnScreen(xan.page))) await showRoom(xan.page, 'Lounge');
    await until(() => isMainOnScreen(xan.page), 'the main room on screen');
    await showRoom(wyn.page, tagRoom);
    await seen(wyn.page, '#room-head', { text: tagRoom });
    const words = said(`over here @${xan.name}`);
    await wyn.page.fill('#room-input', words);
    await wyn.page.press('#room-input', 'Enter');
    t.step('a click anywhere on the note puts that room on screen, at the line (finding F118)');
    await clickMiddle(await toastSeen(xan.page, `${wyn.name} mentioned you in ${tagRoom}`));
    await seen(xan.page, '#room-head', { text: tagRoom });
    await seen(xan.page, '#feed .line.jumped', { text: words });
    t.step('a line no longer kept: the note says so instead of a jump');
    await showSide(xan.page, 'Tonight');
    const later = said(`again @${xan.name}`);
    await wyn.page.fill('#room-input', later);
    await wyn.page.press('#room-input', 'Enter');
    const note = await toastSeen(xan.page, `${wyn.name} mentioned you`);
    await xan.page.locator('#feed .line', { hasText: later }).evaluate((line) => line.remove());
    await clickMiddle(note);
    await toastSeen(xan.page, 'That message is gone.');
    await seen(xan.page, '#room-head', { text: tagRoom });
  }),

  test('rooms: @any highlights a line for everyone in the room, once in a while', [
    'MENTION-13', 'MENTION-14', 'MENTION-15', 'MENTION-16', 'MENTION-18', 'MENTION-19',
  ], async (t) => {
    // A tag of this run's own, so no other test spends this room's minute.
    const tag = `calls ${RUN}`;
    const tagRoom = `#${tag}`;
    const una = await t.person({ label: 'Una', card: { tags: [tag] } });
    const vic = await t.person({ label: 'Vic', card: { tags: [tag] } });
    const wes = await t.person({ label: 'Wes', card: { tags: [tag] } });
    for (const p of [una, vic, wes]) {
      // A history per room (main and the tag room) says the server has put
      // them in it; a line sent before that would not reach them.
      await until(() => p.page.evaluate(() => (window.__e2e.frames.history || 0) >= 2), 'both room histories');
      await showRoom(p.page, tagRoom);
      await seen(p.page, '#room-head', { text: tagRoom });
    }
    await showSide(wes.page, 'Tonight');
    for (const p of [vic, wes]) await listenForChimes(p.page);
    const highlighted = (page, text) => page.locator('#feed .line.call-any', { hasText: text }).count();
    const anyChime = async () => (await chimeCount(vic.page)) + (await chimeCount(wes.page)) > 0;

    t.step('the whole word "@all" never offers @all to someone who is not staff');
    await typeAt(una.page, 'all');
    await never(async () => await offered(una.page, '@all').count(), '@all offered to someone who is not staff');
    t.step('"@a" offers @any first, and says what it does');
    await typeAt(una.page, 'a');
    await seen(una.page, '.mention-pop .mention-opt.call:first-child', { text: '@any' });
    await seen(una.page, '.mention-pop .mention-opt.call:first-child', { text: 'Highlight for everyone here' });
    t.step('Enter picks it; the line is highlighted for everyone in the room, with no chime, badge or toast');
    await una.page.press('#room-input', 'Enter');
    assert(await una.page.inputValue('#room-input') === '@any ', 'picking @any did not write "@any "');
    const first = said('who is up for a walk');
    await una.page.type('#room-input', first);
    await una.page.press('#room-input', 'Enter');
    await seen(vic.page, '#feed .line.call-any .mention.call', { text: '@any' });
    await seen(vic.page, '#feed .line.call-any', { text: first });
    await seen(una.page, '#feed .line.call-any', { text: first });
    await never(async () => await anyChime()
      || await wes.page.locator('.main-tabs .tab:visible .badge', { hasText: '@' }).count()
      || await vic.page.locator('#toasts .toast', { hasText: una.name }).count(), '@any rang, counted or toasted');

    t.step('her second @any within ten minutes goes out plain, and she is told why');
    const second = said('anyone at all');
    await una.page.fill('#room-input', `@any ${second}`);
    await una.page.press('#room-input', 'Enter');
    await seen(vic.page, '#feed .line', { text: second });
    await toastSeen(una.page, 'You can use @any once every 10 minutes');
    assert(!(await highlighted(vic.page, second)), 'a second @any within ten minutes was highlighted');
    t.step('Vic\'s first @any, within a minute of hers, goes out plain: one highlight a minute in a room');
    const third = said('me too');
    await vic.page.fill('#room-input', `@any ${third}`);
    await vic.page.press('#room-input', 'Enter');
    await seen(una.page, '#feed .line', { text: third });
    await toastSeen(vic.page, 'This room had one less than a minute ago');
    assert(!(await highlighted(una.page, third)), 'a second highlight in the room within the minute');

    t.step('@all from someone who is not staff is a plain line: no mark and no chime');
    const fourth = said('wake up');
    await una.page.fill('#room-input', `@all ${fourth}`);
    await una.page.press('#room-input', 'Enter');
    await seen(vic.page, '#feed .line', { text: fourth });
    assert(!(await vic.page.locator('#feed .line.call-all, #feed .line.at-me').count()), '@all from someone who is not staff was marked');
    await never(anyChime, '@all from someone who is not staff rang');

    t.step('a reload: the room\'s history keeps the highlight, quietly');
    await vic.page.reload();
    await waitLive(vic.page);
    await showRoom(vic.page, tagRoom);
    await seen(vic.page, '#feed .line.call-any', { text: first });
    await never(async () => (await chimeCount(vic.page)) > 0, 'the history rang');
  }),

  test('rooms: a held Enter on Leave leaves once; it does not flip between Leave and Join', ['ROOM-28'], async (t) => {
    const p = await t.person({ label: 'Hel', card: { tags: ['night owl'] } });
    await until(() => p.page.evaluate(() => (window.__e2e.frames.history || 0) >= 2), 'both room histories');
    await p.page.evaluate(() => {
      const ws = window.__e2e.sockets.at(-1);
      const send = ws.send.bind(ws);
      window.__turns = [];
      ws.send = (frame) => {
        const { type } = window.__wire.command(frame);
        if (type === 'leave' || type === 'join') window.__turns.push(type);
        return send(frame);
      };
    });
    const row = p.page.locator('dialog[open] .room-row', { hasText: 'night owl' }).first();
    await p.page.click('#room-head .room-switch');
    await row.locator('button.btn', { hasText: 'Leave' }).focus();
    // A key held down sends keydown again and again before one keyup.
    for (let i = 0; i < 6; i++) await p.page.keyboard.down('Enter');
    await p.page.keyboard.up('Enter');
    await seen(row, 'button.btn', { text: 'Join' });
    await p.page.waitForTimeout(300);
    const turns = await p.page.evaluate(() => window.__turns);
    assert(turns.join() === 'leave', `a held Enter sent ${turns.join(', ') || 'nothing'}, want one leave`);
    await seen(row, 'button.btn', { text: 'Join' });
  }),
];
