// Drift: swipe right to leave a chat on a phone, as in WhatsApp. The chat
// follows the finger and closes past a third of the screen or on a quick
// flick; otherwise it springs back. Only transform moves, once per frame.
// A swipe starting at the very left edge is left to the browser: iOS
// Safari's own edge swipe goes Back, which already closes the chat
// (core/back.js). Up-and-down drags stay scrolling (touch-action: pan-y).

const EDGE_PX = 24; // the browser's own back swipe starts here
const DECIDE_PX = 10; // how far a finger moves before the drag is read
const CLOSE_SHARE = 1 / 3; // of the width, to close
const FLICK_PX_PER_MS = 0.5;

export const phoneLike = () => matchMedia('(pointer: coarse) and (max-width: 768px)').matches;
const stillMotion = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

// swipeToClose makes a rightward swipe on el call onClose.
export function swipeToClose(el, onClose) {
  if (!phoneLike()) return;
  let start = null; // { x, y, t, width }
  let sideways = false;
  let dx = 0;
  let frame = 0;
  const paint = () => {
    frame = 0;
    el.style.transform = `translateX(${Math.max(0, dx)}px)`;
  };
  const reset = () => {
    start = null;
    sideways = false;
    dx = 0;
  };
  el.addEventListener('pointerdown', (e) => {
    if (e.pointerType !== 'touch' || e.clientX < EDGE_PX) return;
    // Measured once per gesture, not per move: no layout while dragging.
    start = { x: e.clientX, y: e.clientY, t: e.timeStamp, width: el.getBoundingClientRect().width };
  });
  el.addEventListener('pointermove', (e) => {
    if (!start) return;
    const mx = e.clientX - start.x;
    const my = e.clientY - start.y;
    if (!sideways) {
      if (Math.abs(my) > DECIDE_PX && Math.abs(my) > Math.abs(mx)) { reset(); return; } // scrolling
      if (mx < DECIDE_PX || Math.abs(mx) < Math.abs(my) * 1.5) return;
      sideways = true;
      el.setPointerCapture(e.pointerId);
      el.style.transition = 'none';
      el.style.willChange = 'transform';
    }
    dx = mx;
    frame ||= requestAnimationFrame(paint);
  });
  const finish = (e) => {
    if (!start) return;
    const wasSideways = sideways;
    const fast = dx / Math.max(1, e.timeStamp - start.t) > FLICK_PX_PER_MS;
    const close = wasSideways && (dx > start.width * CLOSE_SHARE || fast);
    const width = start.width;
    reset();
    cancelAnimationFrame(frame);
    frame = 0;
    if (!wasSideways) return;
    el.style.willChange = '';
    if (close) {
      if (stillMotion()) { onClose(); return; }
      el.style.transition = 'transform 0.18s ease-out';
      el.style.transform = `translateX(${width}px)`;
      el.addEventListener('transitionend', onClose, { once: true });
      return;
    }
    el.style.transition = stillMotion() ? 'none' : 'transform 0.2s ease-out';
    el.style.transform = '';
  };
  el.addEventListener('pointerup', finish);
  el.addEventListener('pointercancel', finish);
}

const BROWSE_PX = 56; // how far a finger travels before a swipe counts
const STRAIGHT = 1.5; // times further along the swipe than across it

// swipeDirection reads a finished drag of (dx, dy) as 'up', 'down' or
// 'left', or '' for a tap, a short drag, a slanted one and a drag right
// (right belongs to closing a chat and to the browser's own Back).
export function swipeDirection(dx, dy) {
  const ax = Math.abs(dx);
  const ay = Math.abs(dy);
  if (ay >= BROWSE_PX && ay > ax * STRAIGHT) return dy < 0 ? 'up' : 'down';
  if (dx <= -BROWSE_PX && ax > ay * STRAIGHT) return 'left';
  return '';
}

// swipeToBrowse calls on.up, on.down or on.left for a finger swipe on el,
// on a phone. Profiles are looked through this way (people.js). el must
// not scroll under the finger (touch-action: none), or the browser takes
// the drag and no swipe is seen.
export function swipeToBrowse(el, on) {
  if (!phoneLike()) return;
  let start = null;
  el.addEventListener('pointerdown', (e) => {
    start = e.pointerType === 'touch' && e.clientX >= EDGE_PX ? { x: e.clientX, y: e.clientY } : null;
  });
  el.addEventListener('pointerup', (e) => {
    if (!start) return;
    const direction = swipeDirection(e.clientX - start.x, e.clientY - start.y);
    start = null;
    if (direction) on[direction]?.();
  });
  el.addEventListener('pointercancel', () => { start = null; });
}
