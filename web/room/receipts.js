// Drift: read receipts. Each message of mine has one tick once the server
// took it, and two once the other person read it; one "Seen" line under
// the newest read one says when. Two ticks and Seen only in close chats
// and only while both have receipts on; the server checks both
// (internal/chat/receipts.go) and drops the rest, so anywhere else a
// message stays at one tick. Nothing is kept: after a reload the second
// ticks come back once they look again.

import { h, icon } from '../core/dom.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { clock } from '../core/time.js';
import { t } from '../core/words.js';
import { isMessage } from './convos.js';
import { isViewing } from './layout.js';
import { isDirectId } from './linkflow.js';
import { sendSeenDirect } from './linkhooks.js';

// seenByThem maps each person to { id, ts }: how far they have read mine.
const seenByThem = new Map();
// toldThem maps each person to the newest of their messages I said I saw,
// so one look sends one "seen", not one per redraw.
const toldThem = new Map();

const hasReceipts = () => state.me?.read_receipts !== false;
const isCloseChat = (c) => c?.phase === 'open' && c.ladder === 'close';

// markSeen tells peerId how far I have read, when their chat is on
// screen, the tab is in front and there is something new.
export function markSeen(peerId) {
  const c = state.convos.get(peerId);
  if (!hasReceipts() || !isCloseChat(c) || !isViewing(peerId)) return;
  const newest = c.msgs.findLast((m) => isMessage(m) && m.from === peerId);
  if (!newest) return;
  // A direct message has no number the server could check or pass on, so
  // its mark goes over the link it came by.
  if (isDirectId(newest.id)) {
    if (toldThem.get(peerId) !== newest.id && sendSeenDirect(peerId, newest.id)) toldThem.set(peerId, newest.id);
    return;
  }
  const told = toldThem.get(peerId) ?? 0;
  if (!isDirectId(told) && newest.id <= told) return;
  toldThem.set(peerId, newest.id);
  send({ type: 'seen', to: peerId, message_id: newest.id });
}

// onSeen takes their "seen" and moves the line.
export function onSeen(f) {
  seenByThem.set(f.from, { id: f.message_id, ts: f.ts });
  const bubbles = document.querySelector(`#side .convo[data-peer="${f.from}"] .bubbles`);
  if (bubbles) placeSeenLine(bubbles, f.from);
}

// tick is the mark beside a message of mine: one tick for sent, two for
// read. Its words are a label, not text, so a row still reads as the
// message alone.
export function tick(isRead = false) {
  return h('span', { class: 'tick', role: 'img', 'aria-label': t(isRead ? 'tickRead' : 'tickSent') }, icon(isRead ? 'checks' : 'check', 14));
}

// markReadUpFrom gives two ticks to row and to each message of mine above
// it. They read in order, so it stops at the first row that has them
// already: one "seen" touches only the rows it is news for.
function markReadUpFrom(row) {
  for (let above = row; above; above = above.previousElementSibling) {
    if (!above.matches('.msg.mine')) continue;
    if (above.classList.contains('read')) return;
    above.classList.add('read');
    above.querySelector('.tick')?.replaceWith(tick(true));
  }
}

// placeSeenLine puts the one "Seen" line under the newest of my messages
// they have read, in a chat already drawn, and two ticks on it and on
// those before it.
export function placeSeenLine(bubbles, peerId) {
  bubbles.querySelector('.seen-line')?.remove();
  bubbles.querySelector('.msg.seen-here')?.classList.remove('seen-here');
  const seen = seenByThem.get(peerId);
  if (!seen || !hasReceipts() || !isCloseChat(state.convos.get(peerId))) return;
  // Walk up from the newest row: the read one is almost always among the
  // last few, so this touches a handful of rows, not the whole chat, on
  // every "seen" (one per message they read).
  for (let row = bubbles.lastElementChild; row; row = row.previousElementSibling) {
    if (row.classList.contains('mine') && row.dataset.id && isSeenRow(row.dataset.id, seen.id)) {
      // "Seen 21:06" takes the place of the row's own time: the two, one
      // under the other, read as the same thing said twice (F161).
      row.classList.add('seen-here');
      markReadUpFrom(row);
      row.after(h('p', { class: 'seen-line' }, t('seenAt', { time: clock(seen.ts) })));
      return;
    }
  }
}

// isSeenRow says whether the row with rowId is the newest of mine they
// have read. A server id covers every lower one; a direct id names its
// own row, and the walk from the newest row stops there.
function isSeenRow(rowId, seenId) {
  if (isDirectId(seenId)) return rowId === seenId;
  return !isDirectId(rowId) && Number(rowId) <= seenId;
}

// forgetReceipts clears every Seen line and second tick once receipts are
// turned off: both ways means the ones already showing go too.
export function forgetReceipts() {
  if (hasReceipts()) return;
  seenByThem.clear();
  document.querySelectorAll('.seen-line').forEach((line) => line.remove());
  document.querySelectorAll('.msg.seen-here').forEach((row) => row.classList.remove('seen-here'));
  document.querySelectorAll('.msg.read').forEach((row) => {
    row.classList.remove('read');
    row.querySelector('.tick')?.replaceWith(tick());
  });
}

// A tab coming back to the front is a look at the open chat.
document.addEventListener('visibilitychange', () => {
  if (document.visibilityState === 'visible' && state.active != null) markSeen(state.active);
});
