// Drift: the public rooms. Everyone starts in the main room, their
// country's and city's rooms and a room for each tag on their card; the
// server puts them there on arrival and says which to show first
// (internal/chat/places.go). The Lounge shows one room at a time; its
// title opens the Rooms sheet, where people switch, join the rooms admins
// opened, and leave the ones they do not want. The room on screen is
// state.feed; the others keep their lines here and count what was missed.

import { $, focusedKey, h, icon, refocus, toast } from '../core/dom.js';
import { sheet } from '../ui/controls.js';
import { sendForReply } from '../core/socket.js';
import { FEED_KEEP, MAIN_ROOM, screen, state } from '../core/state.js';
import { t } from '../core/words.js';
import { redrawFeed, showLine } from './feed.js';
import { showView } from './layout.js';
import { ROOM_REPLY, cancelReply } from './reply.js';
import { countTap } from '../core/events.js';
import { forgetAllRoomPeople, forgetRoomPeople } from '../core/roompeople.js';

// own are this device's place rooms (state.places) then its tag rooms
// (tagRooms), from hello; both change when the city is hidden or a tag
// comes off the card (the places frame).
// joined are the rooms the server sends lines for; feeds are the lines of
// joined rooms not on screen.
let own = [];
let tagRooms = [];
const joined = new Set();
const feeds = new Map();
// unseen counts lines that came to a joined room while another was shown.
const unseen = new Map();
// roomsSheet is the open Rooms sheet (its list, and how to draw it), or
// null. A line or a room change that comes while it is open shows on it at
// once: drawn only on opening, it missed a line that arrived a moment
// later, and kept offering a room an admin had closed (F83 in
// docs/test-plan.md).
let roomsSheet = null;

// allRooms is every room this person can pick: their own first (city,
// country, tags), then the main room and admins' rooms.
const allRooms = () => [...own, ...state.rooms];
const isOpen = (id) => allRooms().some((r) => r.id === id);
const nameOf = (id) => allRooms().find((r) => r.id === id)?.name ?? '';

// enterRooms runs on hello. The server has already put this device in the
// rooms hello lists as in: the main room, its own rooms not left, and rooms
// joined before, so a Leave or Join outlasts a reconnect. The Lounge is the
// one it says to show first.
export function enterRooms(f) {
  state.rooms = f.rooms || [];
  state.places = f.places || [];
  tagRooms = f.tag_rooms || [];
  own = [...state.places, ...tagRooms];
  joined.clear();
  feeds.clear();
  unseen.clear();
  forgetAllRoomPeople();
  for (const id of f.in || [MAIN_ROOM, ...own.map((r) => r.id)]) joined.add(id);
  state.roomId = isOpen(f.first_room) ? f.first_room : MAIN_ROOM;
  state.feed = [];
  if (!joined.has(state.roomId)) join(state.roomId);
  redrawRoomHead();
  redrawRoomsSheet();
}

// A refused Leave or Join comes back as an error frame that names the
// command and the room: too fast, or a room this person can no longer
// pick. The page took the step before the answer, so it puts the room back
// as the server has it (review note 71). Only that frame counts: a refused
// message in the meantime is another step's (F128).
const isRoomRefusal = (command, id) => (f) => f.type === 'error' && f.command === command && f.room_id === id;

// LEAVE_ANSWER_MS is how long a Leave waits for a refusal: the server
// sends nothing for one it takes, and a later refusal is another step's.
const LEAVE_ANSWER_MS = 3000;

function join(id) {
  joined.add(id);
  const isRefusal = isRoomRefusal('join', id);
  const isAnswer = (f) => (f.type === 'history' && f.room_id === id) || isRefusal(f);
  sendForReply({ type: 'join', room_id: id }, isAnswer, (f) => {
    if (f?.type !== 'error') return false;
    joined.delete(id);
    redrawRoomsSheet();
    return false; // the refusal still shows as a note
  });
}

// showRoom puts room id on screen. It never leaves a room: the others keep
// their lines and count what was missed. A desk room not joined yet is
// joined, and its history fills the feed.
function showRoom(id) {
  if (id === state.roomId) return;
  countTap('room_switch');
  cancelReply(ROOM_REPLY); // the line being answered is in the room I am leaving
  if (isOpen(state.roomId)) feeds.set(state.roomId, state.feed);
  state.roomId = id;
  state.feed = feeds.get(id) || [];
  feeds.delete(id);
  unseen.delete(id);
  if (!joined.has(id)) join(id);
  redrawFeed();
  redrawRoomHead();
}

// showMention puts the line that mentioned me on screen, for a tap on its
// note: the Lounge tab, the line's room, then the line. That tap once fell
// through to whatever was under the note and opened a private chat
// (finding F118). A room left or closed since, or a line no longer kept,
// gets a note saying so instead of a jump to the wrong line.
export function showMention(roomId, lineId) {
  if (!screen.is('room')) return;
  showView('room');
  if (joined.has(roomId) && isOpen(roomId)) showRoom(roomId);
  if (roomId !== state.roomId || !showLine(lineId)) toast(t('mentionGone'), false, 'mention');
}

// keepHistory takes a room's history; it reports whether that room is on
// screen, for the caller to draw it.
export function keepHistory(roomId, oldestFirst) {
  if (roomId === state.roomId) return true;
  feeds.set(roomId, oldestFirst);
  return false;
}

// keepLine keeps a line for a joined room that is not on screen, and
// stays quiet: only the Lounge's own room is on screen.
export function keepLine(ev) {
  if (!joined.has(ev.room_id)) return;
  const lines = feeds.get(ev.room_id) || [];
  lines.push(ev);
  if (lines.length > FEED_KEEP) lines.shift();
  feeds.set(ev.room_id, lines);
  unseen.set(ev.room_id, (unseen.get(ev.room_id) || 0) + 1);
  if (roomsSheet) showUnseen(roomsSheet.list, ev.room_id);
}

// forgetLine drops a removed message from the rooms not on screen.
// A removed line that was one of the counted ones (the newest unseen of
// its room) lowers the count, so "1 new" never names a line that is gone
// (review note 70).
export function forgetLine(id) {
  for (const [room, lines] of feeds) {
    const at = lines.findIndex((m) => m.id === id);
    if (at < 0) continue;
    feeds.set(room, lines.filter((m) => m.id !== id));
    const counted = unseen.get(room) || 0;
    if (at < lines.length - counted) continue;
    if (counted > 1) unseen.set(room, counted - 1);
    else unseen.delete(room);
    if (roomsSheet) showUnseen(roomsSheet.list, room);
  }
}

// forgetRoomsGone forgets the joined rooms this person can no longer
// pick, which the server has already taken them out of, and reports
// whether the room on screen was one of them.
function forgetRoomsGone() {
  for (const id of joined) {
    if (isOpen(id)) continue;
    joined.delete(id);
    feeds.delete(id);
    unseen.delete(id);
    forgetRoomPeople(id);
  }
  return !isOpen(state.roomId);
}

// followRooms takes the server's new list of desk rooms. Someone looking
// at a room that closed is told and moved to the main room.
export function followRooms(rooms) {
  const name = nameOf(state.roomId);
  state.rooms = rooms;
  if (forgetRoomsGone()) {
    showRoom(MAIN_ROOM);
    toast(t('roomClosed', { name, main: nameOf(MAIN_ROOM) }), false, 'room-closed');
  } else {
    redrawRoomHead();
  }
  redrawRoomsSheet();
}

// followPlaces takes this person's new own rooms (the places frame):
// hiding the city takes its room away at once, and so does taking a tag
// off the card. Someone looking at one moves to the main room, without a
// toast: they changed their card or setting themselves.
export function followPlaces(places, tags) {
  state.places = places;
  tagRooms = tags;
  own = [...places, ...tags];
  if (forgetRoomsGone()) showRoom(MAIN_ROOM);
  else redrawRoomHead();
  redrawRoomsSheet();
}

// roomHead is the Lounge's title: which public room this is. It is also
// the way to the other rooms.
export function roomHead() {
  return h('h2', { id: 'room-head' },
    h('button', { class: 'room-switch', type: 'button', 'aria-haspopup': 'dialog', onclick: openRooms },
      h('span', { class: 'room-name' }, loungeName()), icon('down', 16)));
}

// leaveRoom stops the lines of one room. The main room is where everyone
// can always talk, so it cannot be left; leaving the room on screen goes
// back to the main room.
function leaveRoom(id) {
  if (id === MAIN_ROOM || !joined.has(id)) return;
  const sent = sendForReply({ type: 'leave', room_id: id }, isRoomRefusal('leave', id), (f) => {
    if (!f) return false;
    joined.add(id);
    redrawRoomsSheet();
    return false;
  }, LEAVE_ANSWER_MS);
  if (!sent) return;
  joined.delete(id);
  feeds.delete(id);
  unseen.delete(id);
  forgetRoomPeople(id);
  if (id === state.roomId) showRoom(MAIN_ROOM);
}

// openRooms is the Rooms sheet: the rooms you are in first, then the
// rooms you could join. Each row opens its room; Leave and Join sit apart
// at the end of the row.
function openRooms() {
  countTap('rooms_open');
  const draw = () => {
    const focus = focusedKey(list);
    // The main room first: it is the one everyone shares.
    const rooms = [...state.rooms.filter((r) => r.id === MAIN_ROOM), ...own, ...state.rooms.filter((r) => r.id !== MAIN_ROOM)];
    const mine = rooms.filter((r) => joined.has(r.id));
    const others = rooms.filter((r) => !joined.has(r.id));
    list.replaceChildren(
      h('h4', { class: 'rooms-title' }, t('roomsIn')),
      ...mine.map((r) => roomRow(r, true)),
      ...(others.length ? [h('h4', { class: 'rooms-title' }, t('roomsMore')), ...others.map((r) => roomRow(r, false))] : []));
    if (focus) keepFocus(list, focus);
  };
  const roomRow = (room, isIn) => {
    const n = unseen.get(room.id) || 0;
    const here = room.id === state.roomId;
    return h('div', { class: `room-row${here ? ' here' : ''}`, 'data-room': room.id },
      h('button', {
        class: 'room-open', type: 'button', 'aria-current': here ? 'true' : null, 'data-key': `open-room-${room.id}`,
        onclick: () => { d.close(); showRoom(room.id); },
      },
      h('span', { class: 'room-label' }, roomLabel(room)),
      here ? h('small', {}, t('roomHere')) : n ? unseenNote(n) : null),
      room.id === MAIN_ROOM ? null : h('button', {
        // One key for Leave and Join: focus stays on this room's button
        // when a press moves the row to the other list.
        class: 'btn sm', type: 'button', 'data-key': `leave-join-room-${room.id}`,
        // A held Enter repeats, and focus stays here: each repeat would
        // turn the room over again and send one more leave or join.
        onkeydown: (e) => { if (e.repeat && e.key === 'Enter') e.preventDefault(); },
        onclick: () => {
          if (isIn) leaveRoom(room.id);
          else join(room.id);
          draw();
          redrawRoomHead();
        },
      }, isIn ? t('leaveRoom') : t('joinRoom')));
  };
  const list = h('div', { class: 'rooms-list' });
  const d = sheet(h('div', { class: 'dlg rooms-sheet' }, h('h3', {}, t('rooms')), h('p', { class: 'fine' }, t('roomsHelp')), list));
  roomsSheet = { list, draw };
  d.addEventListener('close', () => { if (roomsSheet?.list === list) roomsSheet = null; });
  draw();
}

// keepFocus gives focus back to the control with key after the sheet's
// list was drawn again. When that control's room is gone (closed, or no
// longer the person's own), focus goes to the room on screen instead of
// falling out of the sheet. Either way it is scrolled into view: Leave and
// Join move a row to the other list, and a long list scrolls.
function keepFocus(list, key) {
  refocus(list, key);
  if (!list.contains(document.activeElement)) list.querySelector('.room-row.here .room-open')?.focus({ preventScroll: true });
  if (list.contains(document.activeElement)) document.activeElement.scrollIntoView({ block: 'nearest' });
}

// unseenNote is a row's count of the lines its room had while not shown.
const unseenNote = (n) => h('small', { class: 'room-new' }, t('roomNew', { n }));

// showUnseen puts room id's count on its row of the open sheet in place.
// Only that row changes: drawing the whole list for every line would build
// every row again and give focus to a new node each time, which a screen
// reader announces again.
function showUnseen(list, id) {
  const open = list.querySelector(`[data-room="${CSS.escape(String(id))}"] .room-open`);
  if (!open) return;
  const old = open.querySelector('.room-new');
  const n = unseen.get(id);
  if (!n) old?.remove();
  else if (old) old.replaceWith(unseenNote(n));
  else open.append(unseenNote(n));
}

// redrawRoomsSheet draws the open Rooms sheet again after its rooms
// changed under it: one opened or closed, the person's places or tags, or
// a reconnect.
const redrawRoomsSheet = () => roomsSheet?.draw();

// roomLabel is a room's name as the sheet shows it: the main room by its
// Lounge name, places as "London lounge", tags and admin rooms as named.
const roomLabel = (room) => (room.id === MAIN_ROOM ? t('lounge')
  : state.places.some((p) => p.id === room.id) ? t('placeLounge', { place: room.name }) : room.name);

// roomTitle names room id as the Rooms sheet does, for a mention toast
// about a room not on screen; '' for a room this device does not know.
export function roomTitle(id) {
  const room = allRooms().find((r) => r.id === id);
  return room ? roomLabel(room) : '';
}

// loungeName names the room the Lounge shows: "London lounge" for a place,
// plain "Lounge" for the main room.
export const loungeName = () => (state.roomId === MAIN_ROOM || !nameOf(state.roomId)
  ? t('lounge') : t('placeLounge', { place: nameOf(state.roomId) }));

// redrawRoomHead swaps in the title after the room changed.
function redrawRoomHead() {
  const head = $('#room-head');
  if (!head) return;
  head.querySelector('.room-name')?.replaceChildren(loungeName());
}
