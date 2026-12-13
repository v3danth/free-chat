// Drift: the client's shared mutable state, and the machines that say how
// the screen and the connection may move (docs/chat-states.md draws them).
// State that more than one module changes lives here and nowhere else;
// every other module keeps its own state private behind functions.

import { PLACE } from './place.js';
import { createMachine } from './machine.js';
import { createPhotoCache, fetchImage } from '../media/private-image.js';
import { draftFromProfile, savedProfile } from '../session/profile.js';

export const MAIN_ROOM = 1;
export const FEED_KEEP = 120;

export const state = {
  token: null,
  gifsOff: false,    // the server said it has no GIF library (404): no GIF button       // the login in this tab: boot (app.js) reads the saved one
  me: null,
  online: new Map(), // id -> Card
  rooms: [],         // { id, name }: the open rooms, as the server lists them
  places: [],        // { id, name }: my city then my country, from hello
  busy: null,        // { place_id, from_utc, to_utc }: the busiest hours, when the server has a week of data
  letterTo: new Map(), // peer id -> { name, until }: ended chats a member may still write one letter to
  roomId: MAIN_ROOM, // the room this device is in
  feed: [],          // room chat events, oldest first
  convos: new Map(), // peer id -> { peer, msgs, phase, unread, ladder, knockSeen }
  archive: new Map(), // peer id -> { peer, msgs, ts }: ended chats kept on this device
  active: null,      // peer id of the open chat
  view: 'room',      // the tab showing: room (Lounge, where the app opens) | people (Tonight) | chats
  side: 'people',    // the pane Tonight and Chats share: people | chats
  ws: null,
  retry: 0,
  pace: null,        // { lines, seconds }: the server's burst limit, from hello
  minute: null,      // { limit, seconds, left, resetAt }: the per-minute message limit (sendguard.js)
  staffReady: false, // hello says my connection may use staff powers (isStaffReady)
  directMode: false, // hello or a direct frame: the server is over its limit, so close chats may link browser to browser
  callIce: null, // hello: STUN/TURN URLs when voice calls are on (CALLS=on); null hides the call button
  keepDeletedDays: 0, // hello: days a deleted account waits before it is erased for good; 0 never (DELETED_ACCOUNT_DAYS)
  mentions: 0,       // mentions of me not yet seen in the room
  unseenFeed: 0,     // room lines that arrived while scrolled up
  unveiled: new Set(), // room image ids someone tapped to see
  spent: new Set(),  // view-once message ids I opened (or that the server says are gone)
  openedByThem: new Set(), // my view-once message ids someone opened
  lastText: null,    // the last text frame sent, to resend after RECONSIDER
  letters: [],       // { id, from, name, content, sent_at, read }
  blocked: [],       // { id, name }: people I blocked, kept on this device so I can unblock them
};

// enterDraft keeps what was typed on the enter card and the sign-in
// sheet. It outlives a session, so Leave on a shared computer resets it.
export const enterDraft = draftFromProfile(savedProfile(), new URLSearchParams(window.location.search).get('name'));

// photos holds profile photos as object URLs for CSS backgrounds.
export const photos = createPhotoCache((src) => fetchImage(src, state.token));

// SCREEN is which page is showing; each event names the page to go to.
// The desk is reachable straight from boot through a #desk link.
const SCREEN = {
  boot: { enter: 'enter', room: 'room', desk: 'desk' },
  enter: { enter: 'enter', room: 'room', desk: 'desk' },
  room: { room: 'room', enter: 'enter', elsewhere: 'elsewhere', desk: 'desk' },
  desk: { desk: 'desk', room: 'room', enter: 'enter', elsewhere: 'elsewhere' },
  elsewhere: { room: 'room', enter: 'enter', desk: 'desk' },
};
export const screen = createMachine('screen', SCREEN, 'boot');

// movePlace makes one PLACE move (place.js) and says whether anything
// changed, so the caller knows to save the place or draw again.
export function movePlace(move, ...args) {
  const was = { view: state.view, side: state.side, active: state.active };
  const now = PLACE[move](was, ...args);
  if (now === was) return false;
  state.view = now.view;
  state.side = now.side;
  state.active = now.active;
  return true;
}

// CONN is the socket's life. Only retrying and offline may reconnect on
// their own, so a backoff timer that fires after leaving finds the machine
// closed. A first drop is a blip and stays quiet; a reconnect that fails
// too means the server or the network is down, so the page says offline.
const CONN = {
  idle: { connect: 'connecting', end: 'closed' },
  connecting: { hello: 'live', drop: 'retrying', end: 'closed' },
  live: { drop: 'retrying', end: 'closed' },
  retrying: { connect: 'reconnecting', end: 'closed' },
  reconnecting: { hello: 'live', drop: 'offline', end: 'closed' },
  offline: { connect: 'reconnecting', end: 'closed' },
  closed: { connect: 'connecting', end: 'closed' },
};
export const conn = createMachine('connection', CONN, 'idle');

// CHAT is the life of a private chat, drawn in docs/chat-states.md:
// none (not knocked yet), outgoing (I knocked), incoming (they knocked),
// open, declined (they passed on my knock), gone (they left), and past (a
// chat kept on this device from an earlier visit). A past chat starts in
// past and never moves: Knock again starts a new live chat in none.
// An admin's first line opens the chat with no knock, so none and
// declined also take a message and an opening.
export const CHAT = {
  none: { knockSent: 'outgoing', knockIn: 'incoming', opened: 'open', message: 'open', left: 'gone' },
  outgoing: { opened: 'open', message: 'open', declined: 'declined', left: 'gone' },
  incoming: { opened: 'open', message: 'open', decline: 'none', left: 'gone' },
  open: { opened: 'open', message: 'open', left: 'gone' },
  declined: { knockIn: 'incoming', opened: 'open', message: 'open', left: 'gone' },
  gone: { returned: 'none', left: 'gone' },
  past: {},
};

// LADDER is the reveal ladder inside an open chat. It only climbs: face,
// then one side asks (asked by me, or invited by them), then close.
// LADDER_START is where every new chat stands: a knock, an opened door
// and a chat that starts over all begin at face. It is the one way down.
export const LADDER_START = 'face';

export const LADDER = {
  face: { face: 'face', asked: 'asked', invited: 'invited', close: 'close' },
  asked: { asked: 'asked', close: 'close' },
  invited: { invited: 'invited', close: 'close' },
  close: { close: 'close' },
};

export const isStaff = () => state.me && (state.me.role === 'moderator' || state.me.role === 'admin');
export const isAdmin = () => state.me?.role === 'admin';

// isStaffReady: my connection may use staff powers, such as @all. The
// server says so in hello (staff_ready): staff, with two-step sign-in on
// when the server asks for it. The role is read again, so a role taken
// away counts at once, as on the server (markCall in internal/chat): my
// own card brings it (meFromCard in web/core/cards.js).
export const isStaffReady = () => isStaff() && state.staffReady;

// onlineByArrival is everyone here besides me, longest here first.
export const onlineByArrival = () => [...state.online.values()].sort((a, b) => (a.online_since || 0) - (b.online_since || 0));
