// Drift: room lines and presence notices as the app reads them. The
// socket's decoder (web/core/wire.js) hands each one here as its plain
// fields (internal/wire: Chat, Presence), and these give it the shape
// the handlers were written for.

// Ids are milliseconds since the start of 2026 above a 12-bit sequence
// (internal/id), so a line's time is in its id and is not sent. Ids stay
// below 2^53 until about 2095, so plain numbers hold them exactly.
const ID_EPOCH_MS = Date.UTC(2026, 0, 1);
const SEQ_SPAN = 4096;

// idTime is the Unix second an id was made in.
export const idTime = (id) => Math.floor((ID_EPOCH_MS + Math.floor(id / SEQ_SPAN)) / 1000);

// lineFromWire is a room line as the handlers read it: a chat frame with
// its time. Live lines and the lines of a room's history both pass here.
export function lineFromWire(line) {
  line.type = 'chat';
  line.ts = idTime(line.id);
  return line;
}

// presenceFromWire is a presence notice as the handler reads it. A join
// and a card change arrive the same, as the person's card: both store it.
// Someone leaving arrives as their id alone.
export function presenceFromWire({ card, left }) {
  if (card) return { type: 'presence', event: 'join', user_id: card.id, user: card };
  return { type: 'presence', event: 'leave', user_id: left };
}
