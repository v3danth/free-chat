// Drift: answering one message, in a private chat or a room
// (docs/design/tonight/reply.html). A reply carries only the id of the
// message it answers (reply_to), never its words: each page draws the
// quote from the messages it already holds, so a removed message, one
// from someone I blocked or one older than my history shows as gone, and
// a reply can bring nothing back.

import { h, icon } from '../core/dom.js';
import { t } from '../core/words.js';

// replying maps a composer to the message being answered in it. A key is
// a peer's id for their chat, or ROOM_REPLY for the room on screen: there
// is one room composer, and switching rooms drops its reply (rooms.js),
// so a reply never follows me into another chat or room.
const replying = new Map();

export const ROOM_REPLY = 'room';

// JUMP_MS is how long the message a quote led to stays lit.
const JUMP_MS = 1500;

// quoteText is what a quote says of a message: its words, or the name of
// what it carried. A photo is named and never shown again in a quote, so
// a view-once photo cannot be seen twice through one.
export function quoteText({ content, image }) {
  if (content) return content;
  if (!image) return '';
  if (image.voice) return t('quoteVoice');
  return t(image.library ? 'gif' : 'quotePhoto');
}

// quoteBlock draws the message a reply answers: who said it and one line
// of it, red when it was mine, as a mention of me is. quoted is { mine,
// name, content, image }, or nothing when this page no longer holds the
// message. onJump shows the message; a gone one has nowhere to lead.
export function quoteBlock(quoted, onJump) {
  if (!quoted) return h('span', { class: 'quote gone' }, h('span', {}, t('quoteGone')));
  return h('button', { class: `quote${quoted.mine ? ' me' : ''}`, type: 'button', onclick: onJump },
    h('span', { class: 'sr' }, `${t('inReplyTo')} `),
    h('b', {}, quoted.mine ? t('quoteYou') : quoted.name),
    h('span', { class: 'sr' }, ': '),
    h('span', {}, quoteText(quoted)));
}

// replyButtons keeps one finished Reply button per look. A busy room
// draws 40 lines a second and each has this button: copying a built one
// skips parsing the icon again for every line (docs/perf/README.md,
// "Replies").
const replyButtons = new Map();

function builtReplyButton(cls) {
  let built = replyButtons.get(cls);
  if (!built) {
    built = h('button', { class: `icon-btn bare ${cls}`, type: 'button', 'aria-label': t('reply'), title: t('reply') }, icon('reply', 16));
    replyButtons.set(cls, built);
  }
  return built.cloneNode(true);
}

// replyButton is Reply beside a message: always there on a phone, on
// hover with a mouse, like Report next to it.
export function replyButton(key, quoted, cls) {
  const button = builtReplyButton(cls);
  button.onclick = () => startReply(key, quoted);
  return button;
}

// startReply makes the next message from key's composer an answer to
// quoted ({ id, mine, name, content, image }) and puts the cursor there.
export function startReply(key, quoted) {
  replying.set(key, quoted);
  drawSlot(key)?.nextElementSibling?.querySelector('.input')?.focus();
}

export function cancelReply(key) {
  if (replying.delete(key)) drawSlot(key);
}

// replySlot is where the "Replying to" bar sits, just above key's
// composer. It is drawn from state, so a chat or room redrawn while I
// write keeps the bar.
export function replySlot(key) {
  return h('div', { class: 'reply-slot', 'data-reply': key }, replyBar(key));
}

function replyBar(key) {
  const quoted = replying.get(key);
  if (!quoted) return null;
  return h('div', { class: 'reply-bar' },
    h('div', { class: `quote${quoted.mine ? ' me' : ''}` },
      h('b', {}, quoted.mine ? t('replyingToYou') : t('replyingTo', { name: quoted.name })),
      h('span', {}, quoteText(quoted))),
    h('button', { class: 'icon-btn bare', type: 'button', 'aria-label': t('cancelReply'), title: t('cancelReply'), onclick: () => cancelReply(key) }, icon('x', 18)));
}

// drawSlot redraws key's slot on screen, if it is there, and returns it.
function drawSlot(key) {
  const slot = document.querySelector(`.reply-slot[data-reply="${CSS.escape(String(key))}"]`);
  if (!slot) return null;
  const bar = replyBar(key);
  if (bar) slot.replaceChildren(bar);
  else slot.replaceChildren();
  return slot;
}

// withReply wraps a composer's onText (see submitText): send gets the
// words and the id being answered, or undefined. The reply is done once
// the message went; a message that did not go keeps it, like its words.
export function withReply(key, send) {
  return (content) => {
    const sent = send(content, replying.get(key)?.id);
    if (sent !== false) cancelReply(key);
    return sent;
  };
}

// replyField is reply_to for a frame, or nothing: a plain message stays
// as small as it was.
export const replyField = (replyTo) => (replyTo == null ? {} : { reply_to: replyTo });

// cancelOnEscape lets Escape in key's composer drop the reply, and only
// then: with no reply, Escape keeps doing what it did.
export function cancelOnEscape(key) {
  return (e) => {
    if (e.key !== 'Escape' || !replying.has(key)) return;
    e.preventDefault();
    e.stopPropagation();
    cancelReply(key);
  };
}

// showQuoted scrolls the row a quote names into view inside list and
// lights it for a moment. It reports whether the row is still drawn.
// focusRow moves focus to a message a quote led to, so a keyboard or
// screen reader user lands where the eye does, and reads it next.
export function focusRow(row) {
  row.tabIndex = -1;
  row.focus({ preventScroll: true });
}

export function showQuoted(list, selector) {
  const row = list?.querySelector(selector);
  if (!row) return false;
  row.scrollIntoView({ block: 'center' });
  focusRow(row);
  row.classList.add('jumped');
  setTimeout(() => row.classList.remove('jumped'), JUMP_MS);
  return true;
}
