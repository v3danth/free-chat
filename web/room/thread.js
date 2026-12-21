// Drift: one private chat on screen: its header with Leave, the knock
// panel or the thread of bubbles and markers, the closer bar (one
// sentence, at most one button), and the composer or the bar that
// replaces it once the chat has ended.

import { sheet, submitText, trackTyping } from '../ui/controls.js';
import { append, h, icon } from '../core/dom.js';
import { attachButtons, foldAttach } from '../media/media.js';
import { richText } from '../ui/mentions.js';
import { avatar, canReport, messageHalo, whoName } from '../ui/person.js';
import { renderSide } from '../core/redraw.js';
import { openPhotoReport, openReport } from '../ui/report.js';
import { attachment } from '../media/attachment.js';
import { canSendAgain, rememberSent, sendAgainButton } from '../media/resend.js';
import { callBar, callMarkerText, canCall, isInCallWith, startCall } from './callhooks.js';
import { markSeen, placeSeenLine, tick } from './receipts.js';
import { cancelOnEscape, cancelReply, quoteBlock, replyButton, replyField, replySlot, showQuoted, withReply } from './reply.js';
import { send } from '../core/socket.js';
import { isAdmin, movePlace, state } from '../core/state.js';
import { clock } from '../core/time.js';
import { genderAge, t } from '../core/words.js';
import { hasDoor, isEnded, isMessage, pastConvo, takeFreshMarker } from './convos.js';
import { GROUP_SECONDS } from './feed.js';
import { passKnock } from './knocks.js';
import { forgetWayBack, openChat, returnFromChat, savePlace } from './layout.js';
import { canLetterAfter, composeLetter } from './letters.js';
import { blockPerson, forgetChat, leaveAndBlock, openPerson } from './people.js';
import { guarded } from './sendguard.js';
import { isDirectId } from './linkflow.js';
import { sendDirect } from './linkhooks.js';
import { swipeToClose } from './swipe.js';

// markerText is what a marker says, in the thread and in the chat list.
// Chats kept from before may hold "pick this up tomorrow" markers, which
// say nothing now.
export function markerText(m, peerName = '') {
  if (m.call) return callMarkerText(m, peerName);
  if (m.door) return t('doorOpen');
  if (m.ladder) return t('closeBanner');
  if (m.restart) return t('chatRestarted');
  return '';
}

// earlierChat is the part of c's messages from before it started again,
// up to and including the divider; empty for a first chat.
function earlierChat(c) {
  const divider = c.msgs.findLastIndex((m) => m.restart);
  return divider < 0 ? [] : c.msgs.slice(0, divider + 1);
}

// closeChat goes back from a chat to the list: the Back button and the
// swipe right (swipe.js).
function closeChat() {
  const peerId = state.active;
  movePlace('close');
  savePlace();
  renderSide();
  returnFromChat();
  // The Back button was drawn away with the chat: focus goes to the chat's
  // row in the list, where a keyboard or screen reader user came from.
  document.querySelector(`#side .convo-item[data-peer="${CSS.escape(String(peerId))}"]`)?.focus();
}

// isOnlineNow says whether a chat shows the green dot: they are connected
// right now, not away, and the chat has not ended.
export function isOnlineNow(peerId, c) {
  return state.online.has(peerId) && !c.away && !isEnded(c) && c.phase !== 'past';
}

// withPresence puts the online dot on an avatar, like the dot messaging
// apps use, so a chat list shows at a glance who is here to answer.
export function withPresence(face, online, away = false) {
  return h('span', { class: 'presence' }, face,
    online ? h('span', { class: 'presence-dot', role: 'img', 'aria-label': t('onlineNow') })
      : away ? h('span', { class: 'presence-ring', role: 'img', 'aria-label': t('awayNow') }) : null);
}

export function convoView(peerId, c) {
  const peer = c.peer;
  const meta = [genderAge(peer), c.away ? t('awayStaysOpen') : t('here')].join(' · ');

  const gone = isEnded(c);
  // Leave is a word, always in the header: the way out is never hidden
  // behind an icon or a menu.
  const head = h('div', { class: `convo-head${gone ? ' gone' : ''}` },
    h('button', { class: 'icon-btn bare', type: 'button', 'aria-label': t('back'), onclick: closeChat }, icon('back')),
    // Named by what it shows, so a screen reader hears the name, here or
    // away, and that it opens the card (WCAG 2.5.3, label in name).
    h('button', { class: 'who-btn', type: 'button', onclick: () => openPerson(peerId, peer.name) },
      withPresence(avatar(peer, 44), isOnlineNow(peerId, c), c.away && !gone),
      h('span', { class: 'who' }, h('b', {}, whoName(peer)), h('small', {}, c.phase === 'past' ? t('pastChat') : gone ? t('ended', { name: peer.name }) : meta)),
      h('span', { class: 'sr' }, `, ${t('viewCard')}`)),
    canCall(c) ? h('button', { class: 'icon-btn call-btn', type: 'button', 'aria-label': t('callVoice'), title: t('callVoice'), onclick: () => startCall(peerId) }, icon('phone', 18)) : null,
    h('button', { class: 'btn sm', type: 'button', 'data-key': `leave-${peerId}`, onclick: () => openLeave(peerId) }, t('leave')));

  // New messages are read out by core/announce.js, not by this region: a
  // chat drawn again on every message would be read again. An ended chat
  // has nothing to press, so the list itself takes focus to be scrolled.
  const bubbles = h('div', {
    class: 'bubbles', id: 'bubbles', role: 'log', 'aria-live': 'off', 'aria-label': t('chatMessages', { name: peer.name }),
    tabindex: gone || c.phase === 'past' ? '0' : null,
  });
  const myId = state.me.id;
  const drawMessages = (msgs) => msgs.forEach((m, i) => append(bubbles, [isMessage(m)
    ? bubbleRow(m, msgs[i - 1], msgs[i + 1], m.from === myId)
    : markerBanner(m, peer)]));

  // A chat started again with the same person keeps the earlier one above
  // its divider (markRestart), shown while the new knock waits too.
  if (['incoming', 'outgoing', 'none'].includes(c.phase)) drawMessages(earlierChat(c));

  if (c.phase === 'incoming' || c.phase === 'outgoing') {
    bubbles.append(knockPanel(peerId, peer, c));
  } else if (c.phase === 'declined') {
    bubbles.append(h('div', { class: 'knock-panel' },
      avatar(peer, 96),
      h('h3', {}, t('declined', { name: peer.name })),
      h('p', {}, t('declinedHelp'))));
  } else if (c.phase === 'none') {
    bubbles.append(h('div', { class: 'knock-panel' },
      avatar(peer, 96),
      h('h3', {}, isAdmin() ? peer.name : t('knockTitle', { name: peer.name })),
      peer.about ? h('div', { class: 'knock-quote' }, peer.about) : null,
      h('p', {}, t(isAdmin() ? 'adminOpens' : 'knockHelp'))));
  } else {
    drawMessages(c.msgs);
  }

  // A reply is to a message of an open chat; one left half-made when the
  // chat ended must not come back with the next chat.
  if (c.phase !== 'open') cancelReply(peerId);
  const footer = c.phase === 'past' ? pastBar(peerId)
    : c.phase === 'declined' ? endedBar(t('declined', { name: peer.name }))
      : gone ? endedBar(t('ended', { name: peer.name }), letterButton(peerId)) : [replySlot(peerId), dmComposer(peerId, c)];
  const view = h('div', { class: 'convo', 'data-phase': c.phase, 'data-peer': peerId },
    head, isInCallWith(peerId) ? callBar() : null, c.phase === 'open' ? closerBar(peerId, c) : null,
    h('div', { class: 'bubbles-wrap', 'data-curtain': t('curtain') }, bubbles), footer);
  setTimeout(() => {
    bubbles.scrollTop = bubbles.scrollHeight;
    placeSeenLine(bubbles, peerId);
    markSeen(peerId);
  });
  swipeToClose(view, closeChat);
  return view;
}

// bubbleRow is one private message. The report button sits beside the
// bubble, outside it, so it never covers the text; runs of messages from
// one side share a tail like Instagram and WhatsApp, and the last of a run
// carries the time.
// knockPanel shows a waiting knock. The message is the thing to answer,
// so it is drawn as a chat bubble and everything else stays small around
// it: who sent it and when above, one line of help and the way out below.
function knockPanel(peerId, peer, c) {
  const incoming = c.phase === 'incoming';
  // The knock is the first message after an earlier chat's divider, if any.
  const knock = c.msgs.slice(c.msgs.findLastIndex((m) => m.restart) + 1).find(isMessage);
  return h('div', { class: 'knock-panel waiting' },
    h('div', { class: 'knock-from' },
      avatar(peer, 56),
      h('div', {},
        h('b', {}, incoming ? t('knockIn', { name: peer.name }) : t('knockSentTo', { name: peer.name })),
        knock ? h('small', {}, clock(knock.ts)) : null)),
    knock ? h('div', { class: `knock-msg${incoming ? '' : ' mine'}` }, knock.content) : null,
    h('p', { class: 'knock-hint' }, incoming ? t('knockInHelp') : t('knockWait', { name: peer.name })),
    incoming ? h('div', { class: 'actions' },
      h('button', { class: 'btn sm', type: 'button', onclick: () => passKnock(peerId) }, t('decline')),
      h('button', { class: 'btn sm ghost', type: 'button', onclick: () => blockPerson(peerId) }, t('blockName', { name: peer.name }))) : null);
}

// quotedIn is message id of the chat with peerId as a quote shows it, or
// undefined when this page no longer holds it.
function quotedIn(peerId, id) {
  const c = state.convos.get(peerId);
  const m = c?.msgs.find((o) => isMessage(o) && o.id === id);
  if (!m) return undefined;
  const mine = m.from === state.me?.id;
  return { id: m.id, mine, name: mine ? state.me.name : c.peer.name, content: m.content, image: m.image };
}

// showBubble leads a tap on a quote to the bubble it names, in the chat
// the quote is drawn in.
const showBubble = (id) => (e) => showQuoted(e.currentTarget.closest('.bubbles'), `.msg[data-id="${CSS.escape(String(id))}"]`);

export function bubbleRow(m, prev, next, mine) {
  const sameSide = (o) => isMessage(o) && (o.from === state.me?.id) === mine;
  const first = !sameSide(prev);
  const last = !sameSide(next) || next.ts - m.ts > GROUP_SECONDS;
  const peerId = mine ? m.to : m.from;
  const sender = mine ? state.me : state.convos.get(m.from)?.peer ?? state.online.get(m.from);
  // Only an open chat can be written in, so only there is Reply offered.
  const canReply = state.convos.get(peerId)?.phase === 'open';
  return h('div', { class: `msg${mine ? ' mine' : ''}${first ? ' first' : ''}${last ? ' last' : ''}`, 'data-id': m.id, 'data-halo': messageHalo(sender) },
    h('div', { class: `bubble${m.content ? '' : ' media-only'}` },
      // Which side a bubble is on says who wrote it; a screen reader is told.
      h('span', { class: 'sr' }, `${mine ? t('you') : sender?.name ?? ''}, ${clock(m.ts)}: `),
      m.reply_to == null ? null : quoteBlock(quotedIn(peerId, m.reply_to), showBubble(m.reply_to)),
      m.content ? richText(m.content) : null, m.image ? attachment(m.image, { id: m.id, mine, held: !mine, onReport: mine ? null : () => openPhotoReport(m.image, m.id) }) : null),
    mine || !canReport(sender) ? null : h('button', { class: 'icon-btn bare msg-act', type: 'button', 'aria-label': t('report'), title: t('report'), onclick: () => (isDirectId(m.id) ? openReport('user', m.from) : openReport('message', m.id)) }, icon('flag', 14)),
    mine && canReply && canSendAgain(m.image) ? sendAgainButton(m.image, peerId, 'msg-act') : null,
    canReply ? replyButton(peerId, { id: m.id, mine, name: sender?.name ?? '', content: m.content, image: m.image }, 'msg-act') : null,
    mine ? tick() : null,
    last ? h('span', { class: 'stamp', 'aria-hidden': 'true' }, clock(m.ts)) : null);
}

// markerBanner draws a moment in the chat that is not a message, or
// nothing for a marker that says nothing now. The chat is redrawn on every
// message, so the reveal animation plays only the first time a marker from
// this visit is drawn.
function markerBanner(m, peer) {
  const text = markerText(m, peer.name);
  if (!text) return null;
  const fresh = takeFreshMarker(m);
  if (m.call) return h('p', { class: 'call-line' }, text);
  return h('div', { class: `door-banner${fresh ? ' fresh' : ''}` }, m.door ? avatar(peer, 56) : icon(m.restart ? 'door' : 'photo', 22), h('span', {}, text));
}

// closerBar is getting closer in an open chat: one sentence and at most
// one button. Close opens photos and voice notes for both, only when both
// say yes.
function closerBar(peerId, c) {
  const name = c.peer.name;
  const ask = (label) => h('button', { class: 'btn sm primary', type: 'button', onclick: () => send({ type: 'closer', user_id: peerId }) }, label);
  const bar = (sentence, button = null) => h('div', { class: `closer-bar closer-${c.ladder}`, role: 'group', 'aria-label': t('ladder') }, h('p', {}, sentence), button);
  switch (c.ladder) {
    case 'close': return bar(t('closeDone'));
    case 'asked': return bar(t('closerWaiting', { name }));
    case 'invited': return bar([h('b', {}, t('closerAsked', { name })), ' ', t('closerYes')], ask(t('closer')));
    default: return bar(t('closerFace'), ask(t('closer')));
  }
}

// endedBar replaces the composer once the chat can no longer reach anyone:
// the bar goes dark so nobody types into it.
function endedBar(text, action = null) {
  return h('div', { class: 'composer ended', role: 'status' }, icon('door', 18), h('span', {}, text), action);
}

// pastBar closes a kept chat the same way. If they are here again, a new
// knock starts a new chat: a door never reopens on its own. If not, a
// member may still have a letter to write.
function pastBar(peerId) {
  return endedBar(t('pastEnded'),
    state.online.has(peerId) ? h('button', { class: 'btn sm', type: 'button', onclick: () => openChat(peerId) }, t('knockAgain')) : letterButton(peerId));
}

// letterButton offers the one letter after a chat ended, while it may
// still be written.
function letterButton(peerId) {
  return canLetterAfter(peerId) ? h('button', { class: 'btn sm', type: 'button', onclick: () => composeLetter(peerId) }, t('letter')) : null;
}

function dmComposer(peerId, c) {
  const phase = c.phase;
  const canSend = phase !== 'outgoing';
  const input = h('input', {
    class: 'input', id: 'dm-input', maxlength: 1000, autocomplete: 'off', disabled: !canSend,
    placeholder: { none: isAdmin() ? t('msgPh') : t('knockPh'), incoming: t('replyPh'), outgoing: t('knockSent') }[phase] ?? t('msgPh'), 'aria-label': t('msgPh'),
  });
  // A knock must be words; photos, voice notes and GIFs wait until both
  // get closer.
  const attach = phase === 'open' && c.ladder === 'close'
    ? attachButtons((m, opts = {}) => { rememberSent(m, opts); send({ type: 'dm', to: peerId, media_id: m.id, view_once: !!opts.once }); }, t('sendTo', { name: c.peer.name }))
    : null;
  input.addEventListener('focus', () => foldAttach(attach));
  input.addEventListener('keydown', cancelOnEscape(peerId));
  const sendText = (content, replyTo) => sendDirect(peerId, content, replyTo) || send({ type: 'dm', to: peerId, content, ...replyField(replyTo) });
  const form = h('form', { class: 'composer', onsubmit: submitText(input, guarded(`dm${peerId}`, withReply(peerId, sendText))) },
    attach,
    input,
    h('button', { class: 'icon-btn send', type: 'submit', disabled: !canSend, 'aria-label': t('send') }, icon('send')));
  trackTyping(form, input);
  return form;
}

// leaveChat ends the chat or the knock with them and blocks nobody. The
// server tells both sides (door_closed), and that is what ends it here
// too, so the two pages cannot disagree.
function leaveChat(peerId) {
  if (!send({ type: 'leave_chat', user_id: peerId })) return;
  forgetWayBack(peerId); // a chat I left does not end on their profile
  closeChat();
}

// openLeave is the sheet behind Leave: the way out spelled out. Leave
// chat ends it and blocks nobody; for a chat that already ended, Remove
// chat takes it off my list the same way, so the first choice never
// blocks. Leave and block also hides the two from each other, and its
// toast's Undo brings the chat back for a slip (leaveAndBlock). Report
// sits apart below them.
function openLeave(peerId) {
  const peer = (state.convos.get(peerId) ?? pastConvo(peerId)).peer;
  const item = (label, onPick, cls = '') => h('button', { class: `sheet-item ${cls}`, type: 'button', onclick: () => { d.close(); onPick(); } }, label);
  const chat = state.convos.get(peerId);
  const open = chat?.phase === 'open';
  const held = Boolean(chat) && hasDoor(chat);
  const letters = (open && state.me.kind === 'member' && state.online.get(peerId)?.kind === 'member') || canLetterAfter(peerId);
  const d = sheet(h('div', { class: 'dlg leave-sheet' },
    h('h3', {}, t('leaveChat')),
    // Only a chat or a knock the server still holds can be left; an
    // ended one is already over, and is removed from this device alone.
    ...(held ? [
      h('button', { class: 'btn primary wide', type: 'button', 'data-key': `leave-only-${peerId}`, onclick: () => { d.close(); leaveChat(peerId); } }, t('leaveOnly')),
      h('p', { class: 'fine' }, t('leaveOnlyHelp')),
    ] : [
      h('button', { class: 'btn primary wide', type: 'button', 'data-key': `remove-chat-${peerId}`, onclick: () => { d.close(); forgetChat(peerId); } }, t('removeChat')),
      h('p', { class: 'fine' }, t('removeChatHelp')),
    ]),
    h('button', { class: 'btn wide', type: 'button', onclick: () => { d.close(); leaveAndBlock(peerId); } }, t('leaveAndBlock', { name: peer.name })),
    h('p', { class: 'fine' }, t('leaveHelp')),
    h('div', { class: 'sheet-list' },
      letters ? item(t('letter'), () => composeLetter(peerId)) : null,
      canReport(peer) ? item(t('reportName', { name: peer.name }), () => openReport('user', peerId), 'danger') : null,
      item(t('cancel'), () => {}, 'muted'))));
}
