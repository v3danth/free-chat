// Drift: the signed-in screen's frame: the top bar, the three tabs
// (Tonight, Lounge, Chats), the Lounge feed and its composer, and the pane
// for Tonight or Chats. It sits above every pane, so it is the one module
// that draws the side pane; lower modules ask for that through redraw.js.

import { submitText, trackTyping } from '../ui/controls.js';
import { $, focusedKey, h, icon, refocus, settled } from '../core/dom.js';
import { mentionBox } from '../ui/mentions.js';
import { keepPictures } from '../ui/person.js';
import { send } from '../core/socket.js';
import { screen, state } from '../core/state.js';
import { topbar } from '../ui/topbar.js';
import { t } from '../core/words.js';
import { chatsPane, isChatShell } from './chats.js';
import { noteFeedScroll, redrawFeed, scrollFeedToEnd } from './feed.js';
import { renderTabs } from './layout.js';
import { fillPeopleTo, peoplePane } from './people.js';
import { ROOM_REPLY, cancelOnEscape, replyField, replySlot, withReply } from './reply.js';
import { roomGifButton } from './roomgifs.js';
import { roomHead } from './rooms.js';
import { guarded } from './sendguard.js';

export function renderRoom() {
  if (!screen.send('room')) return;
  // A reconnect's hello redraws the room: keep the half-typed line.
  const draft = $('#room-input')?.value || '';
  const typing = document.activeElement?.id === 'room-input';

  const feed = h('div', {
    class: 'feed', id: 'feed', role: 'log', 'aria-live': 'off', 'aria-label': t('roomMessages'),
    onscroll: () => noteFeedScroll(feed),
  });
  const input = h('input', { class: 'input', id: 'room-input', maxlength: 1000, value: draft, placeholder: t('sayRoom'), autocomplete: 'off', 'aria-label': t('sayRoom') });
  // A room takes words and mild GIFs from the GIF search, never a photo:
  // unwanted pictures in public are the fear women name first
  // (docs/design/tonight/README.md, lounge-gifs.html).
  input.addEventListener('keydown', cancelOnEscape(ROOM_REPLY));
  const sendLine = (content, replyTo) => send({ type: 'chat', room_id: state.roomId, content, ...replyField(replyTo) });
  const composer = h('form', { class: 'composer', onsubmit: submitText(input, guarded(`room${state.roomId}`, withReply(ROOM_REPLY, sendLine))) },
    roomGifButton(),
    h('div', { class: 'input-wrap' }, input, mentionBox(input)),
    h('button', { class: 'icon-btn send', type: 'submit', 'aria-label': t('send') }, icon('send')));
  trackTyping(composer, input);

  const jump = h('button', {
    class: 'jump', id: 'feed-jump', type: 'button', hidden: true,
    onclick: () => scrollFeedToEnd(feed),
  });
  const main = h('section', { class: 'pane main' },
    h('div', { class: 'pane-head' }, roomHead(), h('small', {}, t('loungeHelp'))),
    feed, jump, replySlot(ROOM_REPLY), composer);

  const side = h('section', { class: 'pane side', id: 'side' });
  // The stage is the page's main landmark, with a heading a screen reader
  // can jump to; the sighted get the brand in the bar instead.
  const stage = h('main', { class: 'stage', id: 'stage', 'data-view': state.view }, h('h1', { class: 'sr' }, t('appHeading')), main, side);

  const phoneTabs = h('nav', { class: 'main-tabs phone-tabs', 'aria-label': t('tabs') });
  $('#app').replaceChildren(h('div', { class: 'shell' }, skipLinks(), topbar({ tabs: true }), stage, phoneTabs));
  redrawFeed();
  renderSide();
  renderTabs();
  if (typing) input.focus();
}

// skipLinks show on the first Tab only: the message box is behind about
// three stops for every Lounge line, and a keyboard user must be able to
// pass them (WCAG 2.4.1). Each goes to the one on screen now.
function skipLinks() {
  const jump = (selectors) => (e) => {
    e.preventDefault();
    const target = selectors.map((sel) => $(sel)).find((el) => el?.checkVisibility());
    if (!target) return;
    if (!target.matches('input, button, [tabindex]')) target.tabIndex = -1;
    target.focus();
  };
  return h('div', { class: 'skip-links' },
    h('a', { class: 'skip-link', href: '#stage', onclick: jump(['#dm-input', '#room-input']) }, t('skipToBox')),
    h('a', { class: 'skip-link', href: '#side', onclick: jump(['#side .convo-list', '#side .people', '#side']) }, t('skipToSide')));
}

// renderSide draws the side pane (people or chats) again from state.
export function renderSide() {
  const side = $('#side');
  if (!side) return;
  // Presence and messages re-render this pane often: keep where the reader
  // was scrolled to and which control had focus.
  const scrolls = ['.people', '.convo-list'].map((sel) => [sel, side.querySelector(sel)?.scrollTop]);
  const focusKey = focusedKey(side);
  const old = side.firstElementChild;
  let pane;
  if (state.side === 'chats') {
    pane = settled(old, chatsPane(), isChatShell, keepPictures);
  } else {
    pane = peoplePane();
    keepPictures(side, pane);
  }
  if (pane !== old) side.replaceChildren(pane);
  for (const [sel, top] of scrolls) {
    const el = side.querySelector(sel);
    if (!el || top == null) continue;
    if (sel === '.people') fillPeopleTo(el, top); // a fresh pane holds only its first cards
    el.scrollTop = top;
  }
  refocus(side, focusKey);
}
