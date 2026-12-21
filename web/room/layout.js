// Drift: which tab is on screen: Tonight (the people pane, the home tab),
// the Lounge (the public room) or Chats. One tab shows at a time on every
// screen size (docs/design/tonight/README.md); this module moves between
// them and answers "is X showing?". It asks for the side pane through
// redraw.js, since the panes import it.

import { pushLayer } from '../core/back.js';
import { setTab, tabButton } from '../ui/controls.js';
import { $ } from '../core/dom.js';
import { PLACE_KEY } from '../core/keys.js';
import { refreshHereCount, renderSide } from '../core/redraw.js';
import { movePlace, screen, state } from '../core/state.js';
import { VIEWS } from '../core/place.js';
import { t } from '../core/words.js';
import { convo } from './convos.js';
import { countTap } from '../core/events.js';
import { isPeoplePaneCurrent } from './people.js';

const BASE_TITLE = document.title;

// isRoomVisible: the Lounge tab is on screen.
export function isRoomVisible() {
  return screen.is('room') && document.visibilityState === 'visible' && state.view === 'room';
}

// isSideShowing: pane ('people' or 'chats') is the tab showing.
export const isSideShowing = (pane) => state.side === pane && state.view === pane;

// isPeopleShowing: the people pane is on screen right now.
export function isPeopleShowing() {
  return screen.is('room') && isSideShowing('people') && !document.hidden;
}

// isViewing: peerId's chat is on screen right now.
export function isViewing(peerId) {
  return state.active === peerId && isSideShowing('chats') && document.visibilityState === 'visible';
}

function unreadTotal() {
  let n = 0;
  for (const c of state.convos.values()) n += c.unread;
  return n;
}

// updateTitle puts what is waiting in the tab title, like "(3) Drift".
// The title also names the tab showing, so a screen reader user switching
// browser tabs hears where they are (WCAG 2.4.2).
function updateTitle() {
  const n = unreadTotal() + state.mentions;
  const view = { room: t('lounge'), people: t('tonight'), chats: t('chats') }[state.view];
  const title = view ? `${view} · ${BASE_TITLE}` : BASE_TITLE;
  document.title = n ? `(${n}) ${title}` : title;
}

// unseenCount is the red count on the Chats tab: chats with unread
// messages or a knock not looked at yet.
function unseenCount() {
  return unreadTotal() || null;
}

// renderTabs draws the three tabs: in the top bar on a wide screen, along
// the bottom on a phone. Both are the same buttons; CSS shows one.
// renderTabs brings the tabs in line with state. The buttons are built
// once and then changed in place (setTab), so a press is never lost to a
// redraw.
export function renderTabs() {
  updateTitle();
  const tabs = mainTabs();
  for (const nav of document.querySelectorAll('.main-tabs')) {
    if (nav.children.length !== tabs.length) {
      nav.replaceChildren(...tabs.map((tab) => tabButton(tab.label, state.view === tab.view, () => showView(tab.view), tab.badge, tab.spoken)));
      continue;
    }
    tabs.forEach((tab, i) => setTab(nav.children[i], state.view === tab.view, tab.badge, tab.spoken));
  }
}

// mainTabs is what each tab says now. The Lounge is first and is where
// the app opens: a room with people talking greets a newcomer better than
// a grid of cards (owner, 2026-12-13).
function mainTabs() {
  return [
    { view: 'room', label: t('lounge'), badge: state.mentions ? `@${state.mentions}` : null, spoken: t('mentionsOfYou', { n: state.mentions }) },
    { view: 'people', label: t('tonight'), badge: null },
    { view: 'chats', label: t('chats'), badge: unseenCount(), spoken: t('unreadN', { n: unseenCount() }) },
  ];
}

// The tab and the open chat are kept for a reload of this browser tab
// (sessionStorage: another tab starts fresh). Only ids, nothing said.
let placeRestored = false;

// savePlace notes where this tab is; storage may be off (private mode).
export function savePlace() {
  try { sessionStorage.setItem(PLACE_KEY, JSON.stringify({ view: state.view, active: state.active })); } catch { /* no storage */ }
}

// savedPlace is what savePlace kept for this tab, or null.
function savedPlace() {
  try { return JSON.parse(sessionStorage.getItem(PLACE_KEY)); } catch { return null; }
}

// restoreTab puts a reloaded page on its saved tab before the first draw,
// so it does not show the first tab for the second until hello arrives (seen on
// a laptop). The open chat itself waits for hello (restorePlace), since
// the chats come from the server.
export function restoreTab() {
  const saved = savedPlace();
  movePlace('show', saved?.view);
}

// restorePlace puts a reloaded page back on its tab and its open chat,
// once per page load: a reconnect's hello later must not move anyone. A
// chat that ended while the page was away opens on the Chats list instead.
export function restorePlace() {
  if (placeRestored) return;
  placeRestored = true;
  const saved = savedPlace();
  if (saved?.active != null && state.convos.has(saved.active)) showChat(saved.active);
  else if (VIEWS.includes(saved?.view) && saved.view !== state.view) showView(saved.view);
}

// showView switches to the Tonight (people), Lounge (room) or Chats tab.
export function showView(view) {
  movePlace('show', view);
  const shown = view === 'chats' ? state.convos.get(state.active) : null;
  if (shown) shown.unread = 0;
  if (view === 'room') state.mentions = 0;
  const stage = $('#stage');
  if (stage) stage.dataset.view = view;
  // Building Tonight again sorts everyone and rebuilds its cards: with
  // 5,000 online that made the tab switch take 290 ms in WebKit (Safari)
  // (docs/perf/browser-research-2026-12.md). A pane that missed nothing
  // while hidden is shown as it is.
  if (!(view === 'people' && isPeoplePaneCurrent())) renderSide();
  renderTabs();
  savePlace();
}

export function refreshCounts() {
  refreshHereCount();
  renderTabs();
}

// afterChat is where Back from a chat leads when the chat was opened from
// a profile: back to that profile, so the person can go on to the next
// one. Opening any other chat forgets it, and says so (lost).
let afterChat = null;

// openChatFrom opens the chat with peerId and remembers the way back.
export function openChatFrom(peerId, back, lost) {
  openChat(peerId);
  afterChat = { peerId, back, lost };
}

// forgetWayBack drops the way back to a profile when the chat with peerId
// ends for good (Leave chat, a pass, a block): Back then leads to the
// list. Left in place, a later visit to that chat from the list jumped
// to the profile on Back. With no peer it drops whatever way back there
// is: the session ended, and the next person here never opened it.
export function forgetWayBack(peerId = afterChat?.peerId) {
  if (!afterChat || afterChat.peerId !== peerId) return;
  afterChat.lost?.();
  afterChat = null;
}

// returnFromChat takes the way back a closed chat was opened with, once.
export function returnFromChat() {
  const origin = afterChat;
  afterChat = null;
  origin?.back();
}

export function showChat(peerId) {
  if (afterChat && afterChat.peerId !== peerId) {
    afterChat.lost?.();
    afterChat = null;
  }
  // Back closes an open chat, back to the list, like any chat app.
  if (state.active == null) pushLayer(() => { movePlace('close'); savePlace(); renderSide(); returnFromChat(); }, () => state.active != null);
  movePlace('open', peerId);
  const c = state.convos.get(peerId);
  if (c) c.knockSeen = true;
  showView('chats');
}

// openChat goes to a live chat with peerId. Someone online gets a live one
// even if a past chat with them is kept, so knocking again is possible.
export function openChat(peerId) {
  countTap('knock_open');
  if (state.online.has(peerId)) convo(peerId);
  showChat(peerId);
  setTimeout(() => $('#dm-input')?.focus());
}
