// Drift: the direct link of one private chat as a state machine, pure data
// so the unit tests can walk it. The page (link.js) sends events; it never
// sets the state. docs/design-direct-chats.md has the reasons.
//
//   server --start--> linking --opened--> direct
//   linking --failed--> server   (no route, or it took too long)
//   direct  --closed--> server   (channel closed, peer away, chat ended,
//                                 or the server is no longer full)
//   any     --sync----> server   (the socket came back: start clean)

export const LINK = {
  server: { start: 'linking', sync: 'server' },
  linking: { opened: 'direct', failed: 'server', sync: 'server' },
  direct: { closed: 'server', sync: 'server' },
};

// nextLinkState is where event moves a link in state, or null when the
// move is not designed (a second start, an open nobody asked for), which
// the page refuses.
export function nextLinkState(state, event) {
  return LINK[state]?.[event] ?? null;
}

// goesDirect says which way a message leaves: over the channel only while
// the link is fully up. Anything less goes through the server, so a
// message is never lost to a link that is still being made.
export function goesDirect(state) {
  return state === 'direct';
}

// LINK_MS is how long a link may take to open. ICE can sit in 'checking'
// and never report 'failed', and the chat must not wait on it.
export const LINK_MS = 20000;

// mayLink says whether a chat may leave the server at all: only while the
// server says it is full, and under the rule calls already use, because a
// direct link shows each person's IP address to the other.
export function mayLink({ directMode, hasIce, phase, ladder, away }) {
  return Boolean(directMode && hasIce && phase === 'open' && ladder === 'close' && !away);
}

// offersLink says which side makes the offer, so two pages that see the
// mode change at the same moment build one link, not two.
export function offersLink(myId, theirId) {
  return myId < theirId;
}

// PIECE_BYTES is the size of one piece of a photo or voice note on the
// channel. Every browser carries 16 KB messages; larger ones are not safe
// between different engines.
export const PIECE_BYTES = 16384;

// pieceCount is how many pieces carry a file of size bytes.
export function pieceCount(size) {
  return Math.max(1, Math.ceil(size / PIECE_BYTES));
}

let made = 0;

// directId names a message the server never numbered. The 'd' keeps it
// apart from server ids (numbers); the random part keeps two devices, or
// one device after a reload, from making the same id.
export function directId(random = Math.random) {
  made += 1;
  return `d${made.toString(36)}-${Math.floor(random() * 2 ** 32).toString(36)}`;
}

// isDirectId tells a direct message from one the server numbered, for the
// parts that only work with the server's copy (reports with lines,
// moderator removal).
export function isDirectId(id) {
  return typeof id === 'string' && id.startsWith('d');
}
