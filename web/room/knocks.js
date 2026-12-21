// Drift: knocks for you. A knock waits at the top of Chats with the red
// count on the tab; when it arrives, one toast says who knocked with See
// (docs/design/tonight/README.md: one place to find knocks, no floating
// cards over the screen).

import { retellToast, toast } from '../core/dom.js';
import { redrawChatsSoon } from '../core/redraw.js';
import { send } from '../core/socket.js';
import { movePlace, state } from '../core/state.js';
import { t } from '../core/words.js';
import { forgetWayBack, openChat, savePlace } from './layout.js';

// PASS_UNDO_MS is how long Pass can be undone. The toast counts it down
// and lives exactly as long, so Undo is there for the whole time.
const PASS_UNDO_MS = 30000;

// passing maps a knocker to { timer, ticker }: the pass to send, and the
// countdown on its toast.
const passing = new Map();

// isPassing says the knock from peerId was passed on and may still be
// undone; Chats hides it meanwhile.
export const isPassing = (peerId) => passing.has(peerId);

// passKnock turns down a knock, with Undo first. The knock leaves the
// screen at once, but the server hears only when the undo time runs out,
// so a mis-tap costs nothing and the knocker never sees a pass that was
// taken back. (Before, Pass was final the moment it was pressed.) Once
// sent, the knocker cannot knock again this visit; the one who passed
// still can, from the card.
export function passKnock(peerId) {
  if (passing.has(peerId)) return;
  const ends = Date.now() + PASS_UNDO_MS;
  const name = state.convos.get(peerId)?.peer.name ?? '';
  const text = () => t('passedToast', { name, left: Math.max(0, Math.ceil((ends - Date.now()) / 1000)) });
  const showLeft = () => toast(text(), false, `pass-${peerId}`, { label: t('undo'), run: () => undoPass(peerId) }, ends - Date.now());
  const tick = () => retellToast(`pass-${peerId}`, text());
  passing.set(peerId, { timer: setTimeout(() => sendPass(peerId), PASS_UNDO_MS), ticker: setInterval(tick, 1000) });
  forgetWayBack(peerId);
  if (movePlace('close', peerId)) savePlace();
  redrawChatsSoon();
  showLeft();
}

// undoPass takes a pass back before it was sent: the knock is as it was.
export function undoPass(peerId) {
  stopPassing(peerId);
  redrawChatsSoon();
}

function stopPassing(peerId) {
  const p = passing.get(peerId);
  clearTimeout(p?.timer);
  clearInterval(p?.ticker);
  passing.delete(peerId);
}

function sendPass(peerId) {
  stopPassing(peerId);
  send({ type: 'decline', user_id: peerId });
}

// A page closing during the undo time sends its passes now: Pass was the
// choice, and the undo time is only for taking it back.
addEventListener('pagehide', () => {
  for (const peerId of [...passing.keys()]) sendPass(peerId);
});

// announceKnock is the toast for a new knock. Its key is the knocker, so a
// second knock from the same person replaces the first toast.
export function announceKnock(peerId, name) {
  toast(t('knockedToast', { name }), false, `knock-${peerId}`, { label: t('see'), run: () => openChat(peerId) });
}
