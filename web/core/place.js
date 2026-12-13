// Drift: where this tab is: the tab showing, the pane Tonight and Chats
// share, and the open chat. These three were set by hand in nine places,
// and one of them forgetting the pane or the saved place was a bug each
// time. PLACE is the only way they change now (movePlace in state.js).
// Pure, so it is tested without a page (tools/e2e/unit/place.test.mjs),
// and drawn in docs/chat-states.md.

// VIEWS are the tabs: room (Lounge), people (Tonight) and chats.
export const VIEWS = ['room', 'people', 'chats'];

// PLACE says what each move does to { view, side, active }. Every tab
// leads to every tab, so the moves are functions, not a table of states:
//   show   a tab; the Lounge keeps the shared pane as it was under it
//   open   a chat, which is always on the Chats tab
//   close  the open chat; with a peer, only if that peer's chat is open
//   rekey  an open chat whose person came back under a new id
export const PLACE = {
  show: (place, view) => (VIEWS.includes(view) ? { ...place, view, side: view === 'room' ? place.side : view } : place),
  open: (place, peerId) => ({ view: 'chats', side: 'chats', active: peerId }),
  close: (place, peerId = place.active) => (place.active != null && place.active === peerId ? { ...place, active: null } : place),
  rekey: (place, from, to) => (place.active === from ? { ...place, active: to } : place),
};
