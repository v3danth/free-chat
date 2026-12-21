// Drift: the room feed. Lines are appended in batches once a frame, the
// reader is left where they are when scrolled up, and a removed line
// redraws the feed so groups stay right.

import { $, h, icon, isNearBottom } from '../core/dom.js';
import { FEATURES } from '../core/features.js';
import { isAtMe, richText } from '../ui/mentions.js';
import { removeMessage } from '../desk/moderation.js';
import { avatar, canReport, messageHalo, whoName } from '../ui/person.js';
import { openPhotoReport, openReport } from '../ui/report.js';
import { attachment } from '../media/attachment.js';
import { FEED_KEEP, isStaff, state } from '../core/state.js';
import { clock } from '../core/time.js';
import { genderAge, t } from '../core/words.js';
import { openPerson } from './people.js';
import { ROOM_REPLY, focusRow, quoteBlock, replyButton } from './reply.js';
import { playsRoomGifs } from './roomgifs.js';

// A line continues the one before when the same person wrote it within a
// few minutes: it drops the face and name, like a chat app groups bubbles.
// Private bubbles group the same way.
export const GROUP_SECONDS = 180;
const isContinuation = (ev, prev) => !!prev && prev.sender_id === ev.sender_id && ev.ts - prev.ts < GROUP_SECONDS;

// quotedLine is line id of the room on screen as a quote shows it, or
// undefined when the feed no longer holds it. A reply mostly answers a
// recent line, so the search starts at the newest.
function quotedLine(id) {
  const line = state.feed.findLast((l) => l.id === id);
  return line && { id: line.id, mine: line.sender_id === state.me?.id, name: line.name, content: line.content, image: line.image };
}

// answersMe says whether ev, a line of the room on screen, is someone's
// reply to a line of mine. Such a line is marked and counted like a
// mention of me (docs/design/tonight/reply.html).
export function answersMe(ev) {
  return ev.reply_to != null && ev.sender_id !== state.me?.id && quotedLine(ev.reply_to)?.mine === true;
}

function feedLine(ev, prev, atMe = isAtMe(ev) || answersMe(ev)) {
  const mine = ev.sender_id === state.me?.id;
  const person = mine ? state.me : state.online.get(ev.sender_id) || { id: ev.sender_id, name: ev.name };
  // A reply shows who it answers, so it starts a group of its own.
  const cont = ev.reply_to == null && isContinuation(ev, prev);
  const acts = h('div', { class: 'acts' });
  acts.append(replyButton(ROOM_REPLY, { id: ev.id, mine, name: ev.name, content: ev.content, image: ev.image }, ''));
  if (!mine && canReport(person)) acts.append(h('button', { class: 'icon-btn bare', type: 'button', title: t('report'), 'aria-label': t('report'), onclick: () => openReport('message', ev.id) }, icon('flag', 16)));
  if (isStaff()) acts.append(h('button', { class: 'icon-btn bare', type: 'button', title: t('remove'), 'aria-label': t('remove'), onclick: () => removeMessage(ev.id) }, icon('trash', 16)));

  // call is the server's mark on a line that called the room (@any, or
  // staff's @all): it is highlighted for everyone in the room.
  const call = ev.call || '';
  const marks = `${mine && FEATURES.myLines ? ' mine' : ''}${atMe && FEATURES.mentionLines ? ' at-me' : ''}${call ? ` call-${call}` : ''}`;
  return h('div', { class: `line${cont ? ' cont' : ''}${marks}`, 'data-id': ev.id, 'data-halo': messageHalo(person) },
    cont ? h('span', { class: 'avatar-gap', title: clock(ev.ts) }) : avatar(person, 32),
    h('div', { class: 'body' },
      // A line that continues a run shows no name or time; a screen
      // reader still needs them, and to hear that a line is to me.
      cont ? h('span', { class: 'sr' }, `${ev.name}, ${clock(ev.ts)}: `) : null,
      atMe ? h('span', { class: 'sr' }, `${t('toYou')}. `) : null,
      cont ? null : h('span', { class: 'meta' },
        // My own name opens nothing, so it is not a button to stop on.
        mine ? whoName({ ...person, name: ev.name }, 'span')
          : whoName({ ...person, name: ev.name }, 'button', { type: 'button', onclick: () => openPerson(ev.sender_id, ev.name) }),
        mine ? h('span', { class: 'you-tag' }, ` (${t('you')})`) : null,
        person.age ? ` · ${genderAge(person)}` : '',
        ` · ${clock(ev.ts)}`,
        ev.filtered ? h('span', { class: 'filtered-tag' }, ` · ${t('filtered')}`) : null),
      ev.reply_to == null ? null : quoteBlock(quotedLine(ev.reply_to), () => showLine(ev.reply_to)),
      ev.content ? h('span', { class: 'text' }, richText(ev.content, ev.room_id, call)) : null,
      ev.image ? attachment(ev.image, { id: ev.id, mine, veil: !mine && !(ev.image.library && playsRoomGifs()), onReport: mine ? null : () => openPhotoReport(ev.image, ev.id) }) : null),
    acts);
}

// Lines waiting for the next frame. Appending them together costs one
// layout and one scroll per frame instead of two layouts per line.
let feedQueue = [];
let feedFrame = 0;

// feedPinned says the reader is at the end of the feed. The scroll handler
// keeps it, so a flush never reads layout before it appends: that read
// made the browser lay out the feed twice in every frame.
let feedPinned = true;

// addFeed appends a live room line. Someone scrolled up to read is left
// where they are, with a count of what arrived below instead of a jump.
export function addFeed(ev, atMe) {
  const prev = state.feed[state.feed.length - 1];
  state.feed.push(ev);
  if (state.feed.length > FEED_KEEP) state.feed.shift();
  feedQueue.push(feedLine(ev, prev, atMe));
  if (ev.sender_id === state.me?.id) feedQueue.mine = true;
  feedFrame ||= requestAnimationFrame(flushFeed);
}

function flushFeed() {
  feedFrame = 0;
  const lines = feedQueue;
  feedQueue = [];
  const feed = $('#feed');
  if (!feed || !lines.length) return;
  feed.append(...lines);
  for (let extra = feed.children.length - FEED_KEEP; extra > 0; extra--) feed.firstElementChild.remove();
  if (feedPinned || lines.mine) {
    scrollFeedToEnd(feed);
    return;
  }
  state.unseenFeed += lines.length;
  const jump = $('#feed-jump');
  if (jump) {
    jump.hidden = false;
    jump.replaceChildren(state.unseenFeed === 1 ? t('newLine') : t('newLines', { n: state.unseenFeed }), ' ', icon('back', 14));
  }
}

// redrawFeed rebuilds the room feed from state and scrolls to the end.
export function redrawFeed() {
  feedQueue = []; // state.feed already holds them
  const feed = $('#feed');
  if (!feed) return;
  feed.replaceChildren(...state.feed.map((ev, i) => feedLine(ev, state.feed[i - 1])));
  scrollFeedToEnd(feed);
}

// scrollFeedToEnd shows the newest line and clears the count of unseen ones.
export function scrollFeedToEnd(feed) {
  feed.scrollTop = feed.scrollHeight;
  feedPinned = true;
  markFeedSeen();
}

// JUMP_RING_MS is how long the line a mention's note led to keeps its ring.
const JUMP_RING_MS = 2500;

// showLine scrolls line id into view and rings it for a moment, for a tap
// on a mention's note (rooms.js showMention), and reports whether the line
// is still kept. The reader stays there: lines that come after it count
// under the jump button instead of scrolling it away.
export function showLine(id) {
  const feed = $('#feed');
  const line = feed?.querySelector(`.line[data-id="${CSS.escape(String(id))}"]`);
  if (!line) return false;
  line.scrollIntoView({ block: 'center' });
  focusRow(line);
  feedPinned = isNearBottom(feed);
  line.classList.add('jumped');
  setTimeout(() => line.classList.remove('jumped'), JUMP_RING_MS);
  return true;
}

// noteFeedScroll runs on every scroll of the feed. Scroll events come
// right after the browser's own layout, so this read is cheap here.
export function noteFeedScroll(feed) {
  feedPinned = isNearBottom(feed);
  if (feedPinned) markFeedSeen();
}

// markFeedSeen clears the count of lines that arrived below the reader.
// The jump button shows only while that count is above zero, so with
// nothing unseen there is nothing to touch.
function markFeedSeen() {
  if (!state.unseenFeed) return;
  state.unseenFeed = 0;
  const jump = $('#feed-jump');
  if (jump) jump.hidden = true;
}
