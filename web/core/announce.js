// Drift: what a screen reader says when something arrives. One calm voice
// for the whole app, so a busy room never floods the listener
// (docs/design/accessibility.md, docs/research/accessibility.md).
//
// Why not a live region on each message list: the Lounge can take dozens
// of lines a second, a list drawn again (history, a room switch) is read
// out again in some screen readers, and each line's Reply and Report
// buttons are read with it. Here the app chooses the words and the pace.

import { h } from './dom.js';
import { readJSON, writeJSON } from './store.js';
import { t } from './words.js';

// A live region must be on the page before its words change, or NVDA
// misses the first change. index.html has one for the page, and every
// sheet gets its own when it opens (ui/controls.js dialog): a sheet opened
// with showModal hides everything outside it from screen readers.
export const liveRegion = () => h('div', { class: 'sr say', 'aria-live': 'polite' });

const regionNow = () => {
  const top = [...document.querySelectorAll('dialog[open]')].at(-1);
  return (top || document.body).querySelector(':scope > .say');
};

// SAY_GAP_MS is the least time between two things said. BURST is how many
// lines from one place are read one by one in that time; more than that
// are summed up ("5 new lines in the Lounge").
const SAY_GAP_MS = 1500;
const BURST = 3;
// KEEP_SAID is how many past announcements stay in the region. Old ones
// are removed (removals are not read), so it never grows.
const KEEP_SAID = 3;

let waiting = [];
let timer = 0;
let lastSaid = 0;

// say queues words for the screen reader. group names where they came
// from, so a burst from one place can be summed up as manyText(n).
export function say(text, { group = '', manyText = null } = {}) {
  if (!text) return;
  waiting.push({ text, group, manyText });
  if (timer) return;
  timer = setTimeout(sayWaiting, Math.max(0, lastSaid + SAY_GAP_MS - performance.now()));
}

function sayWaiting() {
  timer = 0;
  const region = regionNow();
  const batch = waiting;
  waiting = [];
  if (!region || !batch.length) return;
  lastSaid = performance.now();
  region.append(h('p', {}, spoken(batch)));
  while (region.children.length > KEEP_SAID) region.firstElementChild.remove();
}

// spoken is one sentence for a batch: each line as it is, except that a
// group with more than BURST lines is said once as its sum.
function spoken(batch) {
  const groups = Map.groupBy(batch, (item) => item.group);
  const parts = [];
  for (const items of groups.values()) {
    if (items.length > BURST && items[0].manyText) parts.push(items[0].manyText(items.length));
    else for (const item of items) parts.push(item.text);
  }
  return parts.join('. ');
}

// The room can be read out line by line, only when it names me, or not at
// all. Screen reader users choose in Me; sighted people never hear it.
export const ROOM_SAY_KEY = 'drift.sayRoom';
export const ROOM_SAY = ['all', 'mentions', 'off'];
export function roomSay() {
  const mode = readJSON(ROOM_SAY_KEY);
  return ROOM_SAY.includes(mode) ? mode : 'all';
}
export const setRoomSay = (mode) => writeJSON(ROOM_SAY_KEY, mode);

// spokenWords is what a message says, or what it carries when it has no
// words: a file's name is never read out.
function spokenWords(m) {
  if (m.content) return m.content;
  if (m.image?.voice) return t('aVoiceNote');
  return m.image?.library ? t('aGif') : t('aPhoto');
}

// sayRoomLine reads a room line that just arrived, if the person wants it.
export function sayRoomLine(name, line, atMe) {
  const mode = roomSay();
  if (mode === 'off' || (mode === 'mentions' && !atMe)) return;
  const words = spokenWords(line);
  say(t(atMe ? 'saidToYou' : 'saidBy', { name, words }), { group: 'room', manyText: (n) => t('newRoomLines', { n }) });
}

// PEER_QUIET_MS is how long a chat that is not open stays quiet after it
// was announced once: "New message from Sam" once, not for every line.
const PEER_QUIET_MS = 10000;
const peerSaidAt = new Map();

// sayPrivate reads a private message: in full in the chat on screen, as a
// short notice for any other chat.
export function sayPrivate(peerId, name, message, viewing) {
  if (viewing) {
    const words = spokenWords(message);
    say(t('saidBy', { name, words }), { group: `dm${peerId}`, manyText: (n) => t('newMessagesFrom', { n, name }) });
    return;
  }
  const now = performance.now();
  if (now - (peerSaidAt.get(peerId) ?? -Infinity) < PEER_QUIET_MS) return;
  peerSaidAt.set(peerId, now);
  say(t('newMessageFrom', { name }));
}
