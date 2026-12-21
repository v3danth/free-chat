// Drift: building blocks for the DOM. Every node the app draws goes
// through h(), which turns strings into text nodes, so text from the
// network is never parsed as HTML.

import { t } from './words.js';

// debounce runs fn once calls stop for ms, so a burst of messages or
// keystrokes costs one write or one request.
export function debounce(fn, ms) {
  let timer = 0;
  return (...args) => { clearTimeout(timer); timer = setTimeout(() => fn(...args), ms); };
}

// whenIdle runs fn once the browser has nothing more urgent to do, or
// after IDLE_WAIT_MS at the latest, so work put off for idle time still
// finishes in a busy room. Safari has no requestIdleCallback.
const IDLE_WAIT_MS = 500;
export function whenIdle(fn) {
  if (window.requestIdleCallback) requestIdleCallback(fn, { timeout: IDLE_WAIT_MS });
  else setTimeout(fn, 0);
}

// h builds DOM nodes. Strings become text nodes, so network text is inert.
export function h(tag, props = {}, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'value') el.value = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  append(el, children);
  return el;
}

// append adds children the way h() does: nested arrays flatten, null and
// false are skipped, strings become text nodes.
export function append(el, children) {
  for (const c of children.flat(Infinity)) {
    if (c == null || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

export const $ = (sel, root = document) => root.querySelector(sel);

// partKey names a part among its siblings, so a part that moved in a list
// is still found: the person it is about, its key, its id, or its class.
const partKey = (node) => node.dataset?.peer || node.dataset?.key || node.id || node.className || node.nodeName;

function hasSameAttributes(a, b) {
  if (a.attributes.length !== b.attributes.length) return false;
  for (const { name, value } of a.attributes) if (b.getAttribute(name) !== value) return false;
  return true;
}

// settled is the tree to show in place of old, given fresh, the same pane
// drawn again from state. A pane drawn again used to replace every node,
// and a press that began on a button swapped out before the finger lifted
// was lost, along with a half-typed line's cursor (finding F183). A part
// that draws the same is kept as it is. A shell (isShell: a part that
// only holds other parts) is kept and settled part by part. Anything else
// that changed is the fresh one, after carry moves what the old one had
// already loaded into it.
export function settled(old, fresh, isShell, carry) {
  if (!old || old.nodeType !== fresh.nodeType || old.nodeName !== fresh.nodeName) return fresh;
  if (old.isEqualNode(fresh)) return old;
  if (old.nodeType !== Node.ELEMENT_NODE) return fresh;
  if (!isShell(fresh) || !hasSameAttributes(old, fresh)) {
    carry(old, fresh);
    return fresh;
  }
  const parts = Map.groupBy(old.childNodes, partKey);
  old.replaceChildren(...[...fresh.childNodes].map((part) => settled(parts.get(partKey(part))?.shift(), part, isShell, carry)));
  return old;
}

// A scroller within this many pixels of its end counts as at the end, so a
// new line keeps it pinned there.
const NEAR_BOTTOM_PX = 80;

export const isNearBottom = (el) => el.scrollHeight - el.scrollTop - el.clientHeight < NEAR_BOTTOM_PX;

// focusedKey is the data-key of the control focused inside root, so a
// pane rebuilt from state can give focus back to the same control.
export const focusedKey = (root) => (root.contains(document.activeElement) ? document.activeElement.dataset.key : null);

export function refocus(root, key) {
  if (key) root.querySelector(`[data-key="${CSS.escape(key)}"]`)?.focus({ preventScroll: true });
}

// Icons are inline SVG strings we wrote ourselves (no network content).
const ICONS = {
  photo: '<rect x="3" y="5" width="18" height="14" rx="2"/><circle cx="9" cy="10" r="1.6"/><path d="M21 16l-5-5-8 8"/>',
  send: '<path d="M5 12h14M13 6l6 6-6 6"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  flag: '<path d="M5 21V4M5 4h11l-2 4 2 4H5"/>',
  x: '<path d="M6 6l12 12M18 6L6 18"/>',
  check: '<path d="M5 12l4 4 10-10"/>',
  reply: '<path d="M10 7l-5 5 5 5M5 12h9a5 5 0 0 1 5 5v1"/>',
  forward: '<path d="M14 7l5 5-5 5M19 12h-9a5 5 0 0 0-5 5v1"/>',
  checks: '<path d="M2 12l4 4 10-10M12 16l10-10"/>',
  eye: '<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
  back: '<path d="M15 6l-6 6 6 6"/>',
  shield: '<path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z"/>',
  trash: '<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13"/>',
  more: '<circle cx="5" cy="12" r="1.3"/><circle cx="12" cy="12" r="1.3"/><circle cx="19" cy="12" r="1.3"/>',
  bell: '<path d="M6 16V11a6 6 0 0 1 12 0v5l2 2H4z"/><path d="M10 20a2 2 0 0 0 4 0"/>',
  bellOff: '<path d="M6 16V11a6 6 0 0 1 9.5-4.9M18 11v5l2 2H8"/><path d="M10 20a2 2 0 0 0 4 0M4 4l16 16"/>',
  play: '<path d="M8 5l11 7-11 7z"/>',
  pause: '<path d="M8 5v14M16 5v14"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="2"/>',
  mic: '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3"/>',
  down: '<path d="M6 9l6 6 6-6"/>',
  alert: '<circle cx="12" cy="12" r="9"/><path d="M12 7v6M12 16.5h.01"/>',
  door: '<path d="M6 21V4h10v17M4 21h16M13 12h.01"/>',
  at: '<circle cx="12" cy="12" r="4"/><path d="M16 12v1.5a2.5 2.5 0 0 0 5 0V12a9 9 0 1 0-3.5 7.1"/>',
  heart: '<path d="M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10z" fill="currentColor"/>',
  spark: '<path d="M12 3v4M12 17v4M3 12h4M17 12h4M6 6l2.5 2.5M15.5 15.5L18 18M6 18l2.5-2.5M15.5 8.5L18 6"/>',
  letter: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 7l9 6 9-6"/>',
  phone: '<path d="M5 4h4l2 5-2.5 1.5a11 11 0 0 0 5 5L15 13l5 2v4a2 2 0 0 1-2 2A16 16 0 0 1 3 6a2 2 0 0 1 2-2z"/>',
  phoneEnd: '<path d="M3 14c5-5 13-5 18 0l-2 3-4-1v-3a10 10 0 0 0-6 0v3l-4 1z"/>',
  micOff: '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3M4 4l16 16"/>',
};

export function icon(name, size = 20) {
  const span = document.createElement('span');
  span.style.display = 'inline-flex';
  span.innerHTML = `<svg aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${ICONS[name]}</svg>`;
  return span;
}

const TOAST_MS = 4200;

// toast shows a note for a few seconds. Notes with the same
// key replace each other, so a burst of knocks is one toast that keeps count.
// A note takes the taps that land on it: a tap on its words once fell
// through to the page under it, such as the first chat row on a phone,
// and opened that chat (findings F118, F126). action adds one button:
// { label, go } makes the whole note go somewhere, as a mention to its
// line; { label, run }, such as Undo, acts only from its button, since a
// stray tap must never undo, keeps the note up longer so there is time to
// press it, and gets a close button, so it never hides what is under it
// for that long. Any other note closes when tapped. Notes show over an
// open sheet too: a note under the sheet's backdrop closed the sheet when
// tapped, and an unsaved letter with it (placeToasts).
export function toast(text, bad = false, key = null, action = null, ms = 0) {
  let el = key && $(`#toasts [data-key="${CSS.escape(key)}"]`);
  if (el) {
    clearTimeout(el.timer);
  } else {
    el = h('div', { 'data-key': key });
    holdWhileUsed(el);
    $('#toasts').append(el);
  }
  const note = el;
  const close = () => leaveNote(note);
  // An error stays until it is closed, or its form fixed (closeToast): read
  // slowly, or with a screen magnifier, it was gone in 4 seconds (WCAG
  // 2.2.1, docs/design/accessibility.md). Calm notes still go by themselves.
  const stays = bad && !ms;
  note.className = `toast${bad ? ' bad' : ''}${action?.run || stays ? ' with-act' : ''}${action?.go ? ' go' : ''}`;
  note.setAttribute('role', bad ? 'alert' : 'status');
  note.toggleAttribute('data-stays', stays);
  note.replaceChildren(...toastBody(text, action, close, stays));
  // The note goes before the action runs, so a note the action shows under
  // the same key is a new one, not this one on its way out.
  note.onclick = action?.run ? null : () => { close(); action?.go(); };
  note.timer = stays ? 0 : setTimeout(close, ms || (action?.run ? 2 * TOAST_MS : TOAST_MS));
  markNoteShowing();
  placeToasts();
}

// retellToast changes the words of the note under key without the screen
// reader saying it again: a countdown ("Undo, 7 s") that ticks every
// second was read out every second. The note is quiet while its words
// change; its role comes back after, with nothing new to say.
export function retellToast(key, text) {
  const words = $(`#toasts [data-key="${CSS.escape(key)}"] > span`);
  if (!words) return false;
  const note = words.parentElement;
  const role = note.getAttribute('role');
  note.removeAttribute('role');
  words.textContent = text;
  requestAnimationFrame(() => note.setAttribute('role', role));
  return true;
}

// holdWhileUsed keeps a note up while the pointer is on it or focus is in
// it: someone reading slowly, or tabbing to Undo, must not lose it on a
// timer (WCAG 2.2.1). It closes a while after they move off.
function holdWhileUsed(note) {
  const hold = () => clearTimeout(note.timer);
  const release = () => {
    if (note.hasAttribute('data-stays') || note.matches(':hover') || note.contains(document.activeElement)) return;
    clearTimeout(note.timer);
    note.timer = setTimeout(() => leaveNote(note), TOAST_MS);
  };
  note.addEventListener('pointerenter', hold);
  note.addEventListener('focusin', hold);
  note.addEventListener('pointerleave', release);
  note.addEventListener('focusout', () => setTimeout(release));
}

// closeToast takes the note under key away now, such as a form's error
// once the field is fixed.
export function closeToast(key) {
  const note = $(`#toasts [data-key="${CSS.escape(key)}"]`);
  if (!note) return;
  clearTimeout(note.timer);
  leaveNote(note);
}

// NOTE_CLOSE_MS is the length of the closing animation (note-close in
// style.css), which mirrors the opening one.
const NOTE_CLOSE_MS = 200;
const wantsNoMotion = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

// leaveNote takes a note away the way it came: it shrinks back into the
// bar. The note itself is removed at once, so code and tests that look
// for a note never find one on its way out. What shrinks is a copy, put
// exactly where the note was, that takes no taps and is not read out. A
// timer removes the copy, so it can never stay stuck on screen. With
// motion turned off there is no copy.
function leaveNote(el) {
  const home = $('#toasts')?.parentNode;
  const box = el.isConnected && home && !wantsNoMotion() ? el.getBoundingClientRect() : null;
  el.remove();
  markNoteShowing();
  if (!box?.width) return;
  const copy = el.cloneNode(true);
  copy.removeAttribute('data-key');
  copy.removeAttribute('role');
  Object.assign(copy.style, { left: `${box.left}px`, top: `${box.top}px`, width: `${box.width}px`, height: `${box.height}px` });
  const out = h('div', { class: 'toasts-out', 'aria-hidden': 'true' }, copy);
  home.append(out);
  setTimeout(() => out.remove(), NOTE_CLOSE_MS);
}

// holdNote shows el in the same place as the notes and keeps it there
// until dropNote: a ringing call lasts as long as it rings, has buttons,
// and must not be cleared with the passing notes. It goes first, so a
// note that arrives meanwhile sits under it.
export function holdNote(el) {
  el.classList.add('toast', 'hold');
  $('#toasts').prepend(el);
  markNoteShowing();
  placeToasts();
}

export function dropNote(el) {
  el.remove();
  markNoteShowing();
}

// markNoteShowing tells the page a note is up, so a phone's bar makes room
// (style.css). A class, not a :has() on body: that selector is checked
// again on every change anywhere in the page.
function markNoteShowing() {
  document.body.classList.toggle('has-note', !!$('#toasts')?.firstElementChild);
}

// placeToasts keeps the notes inside the open sheet, if any, else on the
// page. A sheet opened with showModal sits over every z-index and makes
// the rest of the page take no taps, so a note outside it shows under its
// backdrop and a tap there closes the sheet. Inside it, the note still
// shows at the top of the screen (#toasts is position: fixed). Called when
// a note shows and when a sheet opens or closes (ui/controls.js dialog).
export function placeToasts() {
  const box = $('#toasts');
  if (!box) return;
  const host = [...document.querySelectorAll('dialog[open]')].at(-1) || document.body;
  if (box.parentElement !== host) host.append(box);
  fitToastsInBar(box);
}

// fitToastsInBar keeps the notes in the top bar's free space: right of
// the brand and the tabs, left of Me, whose width changes with the name.
// One layout read per note shown, never in a loop.
function fitToastsInBar(box) {
  const bar = $('.topbar');
  const before = bar?.querySelector('.top-tabs')?.getBoundingClientRect().right || bar?.querySelector('.brand')?.getBoundingClientRect().right;
  // The front page's bar has only the brand: the free space runs to the edge.
  const after = bar?.querySelector('.right')?.getBoundingClientRect().left ?? innerWidth;
  if (!before) return;
  let left = Math.round(before) + 12;
  let right = Math.round(innerWidth - after) + 12;
  // The note sits in the middle of the screen, as a phone's island does:
  // the same gap on both sides, the wider of the two.
  left = right = Math.max(left, right);
  box.style.setProperty('--bar-free-left', `${left}px`);
  box.style.setProperty('--bar-free-right', `${right}px`);
}

// The free space in the bar changes with the window: a phone turned on
// its side, or a laptop window pulled narrow, while a note or a ringing
// call shows. Without this the note kept the old gaps and was squeezed
// off a narrow screen (found by tools/e2e/fuzz.mjs). Once per frame.
let refitFrame = 0;
addEventListener('resize', () => {
  refitFrame ||= requestAnimationFrame(() => {
    refitFrame = 0;
    const box = $('#toasts');
    if (box?.children.length) fitToastsInBar(box);
  });
});

// clearToasts removes every note, for the end of a session: what it said
// belongs to the session that ended.
export function clearToasts() {
  for (const note of document.querySelectorAll('#toasts .toast:not(.hold)')) {
    clearTimeout(note.timer);
    note.remove();
  }
  markNoteShowing();
}

// toastBody is a note's words and its button, if it has one. A go
// button acts through the note's own tap (toast), so it needs no handler.
function toastBody(text, action, close, stays) {
  const closer = () => h('button', { class: 'toast-close', type: 'button', 'aria-label': t('close'), title: t('close'), onclick: (e) => { e.stopPropagation(); close(); } }, icon('x', 14));
  if (!action) return stays ? [h('span', {}, text), closer()] : [h('span', {}, text)];
  if (!action.run) return [h('span', {}, text), h('button', { class: 'toast-act', type: 'button' }, action.label)];
  return [
    h('span', {}, text),
    h('button', { class: 'toast-act', type: 'button', onclick: () => { action.run(); close(); } }, action.label),
    closer(),
  ];
}
