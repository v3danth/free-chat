// Drift: what each server frame does to the client (SPEC.md lists them).
// Handlers change state, then ask the panes that show it to catch up;
// chat phases and the reveal ladder move only through their tables.

import { sayPrivate, sayRoomLine } from '../core/announce.js';
import { meFromCard } from '../core/cards.js';
import { toast } from '../core/dom.js';
import { startMinute, waitMinute } from '../room/sendguard.js';
import { sendAgainText } from '../room/sendpace.js';
import { spentKey } from '../core/keys.js';
import { nextState, refuse } from '../core/machine.js';
import { forgetMentionNames, isAtMe } from '../ui/mentions.js';
import { changeRoomPeople, forgetPersonInRooms, setRoomPeople } from '../core/roompeople.js';
import { rememberProfile } from './profile.js';
import { refreshDeskPeople, renderSignedIn } from '../core/redraw.js';
import { endSession } from './session.js';
import { openGalleryOf } from '../media/gallery.js';
import { markSpent, redrawOnce } from '../media/shots.js';
import { notify } from '../ui/sounds.js';
import { reloadIfBehind } from '../core/wire.js';
import { FEED_KEEP, LADDER, LADDER_START, conn, movePlace, screen, state } from '../core/state.js';
import { readJSON } from '../core/store.js';
import { clock } from '../core/time.js';
import { asSentence, t } from '../core/words.js';
import { redrawChatsSoon, showNewMessage } from '../room/chats.js';
import {
  addMarker, adoptReturned, convo, hasDoor, keepMessage, ladderOf, markRestart, moveChat, revealedPhoto, saveArchive, saveArchiveSoon, syncChat,
} from '../room/convos.js';
import { addFeed, answersMe, redrawFeed } from '../room/feed.js';
import { announceKnock } from '../room/knocks.js';
import { forgetWayBack, isRoomVisible, isViewing, openChat, refreshCounts, renderTabs, restorePlace } from '../room/layout.js';
import { callRefused, endCallWith, onCallFrame } from '../room/callhooks.js';
import { considerLinks, endLinkWith, linkHooks, onLinkFrame, resetLinks, setDirectMode } from '../room/linkhooks.js';
import { onSeen } from '../room/receipts.js';
import { keepLetter, openLetters } from '../room/letters.js';
import { markPeopleStale, refreshPerson, refreshSheetKnock } from '../room/people.js';
import { openReconsider } from '../room/reconsider.js';
import {
  enterRooms, followPlaces, followRooms, forgetLine, keepHistory, keepLine, roomTitle, showMention,
} from '../room/rooms.js';

// atMeText is the toast for a room line that reaches me. Staff calling
// everyone is about a room, so it always names it; a mention names its
// room only when that is not the one on screen.
function atMeText(f, onScreen) {
  if (f.call === 'all') {
    const room = roomTitle(f.room_id);
    return room ? t('calledAllIn', { name: f.name, room }) : t('calledAll', { name: f.name });
  }
  const room = onScreen ? '' : roomTitle(f.room_id);
  return room ? t('mentionedIn', { name: f.name, room }) : t('mentioned', { name: f.name });
}

// mentionAction is the way from a mention's note to its line: a tap
// anywhere on it opens the room at that line (finding F118). The desk has
// no Lounge, so there the note only tells. The note can outlast the
// session, so it acts only for the account it was shown to.
function mentionAction(f) {
  if (!screen.is('room')) return null;
  const me = state.me?.id;
  return { label: t('see'), go: () => { if (state.me?.id === me) showMention(f.room_id, f.id); } };
}

// GOOD_NOTICES are the notices that bring good news, shown calmly; every
// other notice is a warning.
const GOOD_NOTICES = new Set(['report_actioned', 'unmuted']);

// endLeftChat ends a chat because they left, and reports whether its phase
// changed.
function endLeftChat(peerId, c) {
  c.away = false;
  const moved = moveChat(peerId, c, 'left') === 'moved';
  // A chat never started leaves nothing worth keeping once they go.
  if (!c.msgs.length && state.active !== peerId) state.convos.delete(peerId);
  return moved;
}

// startOver readies an ended chat for a new knock while they are here:
// they came back, or one of us left the chat and both stayed. The new
// chat goes below the old one's messages, and closeness starts over. It
// reports whether the chat moved.
function startOver(peerId, c) {
  if (c.phase !== 'gone' || moveChat(peerId, c, 'returned') !== 'moved') return false;
  markRestart(c);
  c.ladder = LADDER_START;
  Object.assign(c.peer, revealedPhoto(c.peer, false));
  return true;
}

// cardsById keys a list of Cards by id.
const cardsById = (cards) => new Map(cards.map((c) => [c.id, c]));

const HANDLERS = {
  // people arrives just before hello: everyone online, as short cards
  // (web/core/cards.js), the same list for every newcomer. hello uses it.
  people(f) {
    state.online = cardsById(f.people);
  },

  hello(f) {
    // A server that speaks newer frames than this code: get the new code
    // before reading anything else it sends.
    if (reloadIfBehind(f.wire)) return;
    if (!conn.send('hello')) return;
    state.me = f.you;
    state.pace = f.pace || null;
    startMinute(f.rate_limit);
    state.staffReady = !!f.staff_ready;
    state.keepDeletedDays = f.keep_deleted_days || 0;
    state.callIce = f.call_ice || null;
    state.spent = new Set(readJSON(spentKey(f.you.id)) || []);
    rememberProfile(f.you);
    openGalleryOf(f.you.id);
    // The people list came just before, in the people frame.
    state.online.delete(f.you.id);
    forgetMentionNames();
    markPeopleStale();
    // The server is the source of truth for private chats: doors survive a
    // quick reconnect but close when either side really disconnects. A
    // door with someone away carries their card, since they are not online.
    adoptReturned(state.online.values()); // those who came back while this page was away
    const doors = new Map((f.doors || []).map((d) => [d.with, d]));
    const cardOf = (id) => state.online.get(id) || doors.get(id)?.card;
    for (const id of doors.keys()) if (cardOf(id)) convo(id);
    for (const [id, c] of state.convos) syncChat(id, c, cardOf(id), doors.get(id));
    // A link made on the old socket is dropped: the chats above are the
    // server's view, and each may link again from there.
    resetLinks();
    setDirectMode(!!f.direct);
    enterRooms(f);
    state.busy = f.busy || null;
    state.letterTo = new Map((f.letter_to || []).map((l) => [l.id, { name: l.name, until: l.until }]));
    if (screen.is('room')) {
      renderSignedIn();
      restorePlace(); // a reload comes back to its tab and open chat
    }
    // The desk is not redrawn on hello: only its people list and the count
    // in its top bar follow the room.
    else refreshCounts();
    // A card sheet is not part of the room, so a redraw keeps it open; the
    // server does not send again what changed while I was away.
    refreshSheetKnock();
    refreshDeskPeople();
  },

  rooms(f) {
    followRooms(f.rooms);
  },

  // places is my own rooms after they changed during the visit: hiding the
  // city, or taking a tag off my card, takes its room away (the server
  // has left it for me). It always carries both lists whole.
  places(f) {
    followPlaces(f.places || [], f.tag_rooms || []);
    // Tonight lists the people of my place, which just changed.
    markPeopleStale();
    refreshCounts();
  },

  // room_people says who is in a room I am in: the whole list when I join
  // it, then who came in and who went out. The @ list and the mention
  // highlight read it (docs/room-people.md).
  room_people(f) {
    if (f.ids) setRoomPeople(f.room_id, f.ids);
    else changeRoomPeople(f.room_id, f.in || [], f.out || []);
    forgetMentionNames();
  },

  history(f) {
    // History arrives oldest first, each line in the short form live
    // lines have; one rebuild and one scroll for all of it.
    const lines = f.messages.slice(-FEED_KEEP);
    if (!keepHistory(f.room_id, lines)) return; // a room not on screen
    state.feed = lines;
    redrawFeed();
  },

  chat(f) {
    const atMe = isAtMe(f) || answersMe(f);
    if (f.room_id !== state.roomId) {
      keepLine(f);
      if (atMe && f.sender_id !== state.me?.id) {
        notify('mention');
        toast(atMeText(f, false), false, 'mention', mentionAction(f));
      }
      return;
    }
    addFeed(f, atMe);
    if (f.sender_id === state.me?.id) return;
    if (isRoomVisible() && !document.activeElement?.closest('#side')) sayRoomLine(f.name, f, atMe);
    if (!atMe) {
      notify('room');
      return;
    }
    notify('mention');
    if (!isRoomVisible()) {
      state.mentions++;
      toast(atMeText(f, true), false, 'mention', mentionAction(f));
      renderTabs();
    }
  },

  presence(f) {
    forgetMentionNames();
    if (f.user_id === state.me?.id) {
      if (f.user) state.me = meFromCard(state.me, f.user, state.staffReady);
      return;
    }
    if (f.event !== 'leave' && f.user && adoptReturned([f.user]).length) redrawChatsSoon();
    const c = state.convos.get(f.user_id);
    let moved = false;
    if (f.event === 'leave') {
      endCallWith(f.user_id);
      endLinkWith(f.user_id);
      state.online.delete(f.user_id);
      forgetPersonInRooms(f.user_id);
      if (c && hasDoor(c)) {
        // The server keeps the chat a short while in case they reload or
        // their connection drops; door_closed 'left' ends it if they do not
        // come back. Shown quietly in the chat and the list, never as a
        // toast: a locked phone is the usual reason, and a toast on another
        // screen read as them leaving (owner, 2026-12-11).
        c.away = true;
        moved = true;
      } else if (c) {
        moved = endLeftChat(f.user_id, c);
      }
    } else {
      state.online.set(f.user_id, f.user);
      if (c) {
        moved = true; // the online dot and the Away line follow them
        c.away = false;
        // A hidden gender stays known to someone you are talking to.
        const known = c.phase === 'open' ? c.peer.gender : undefined;
        c.peer = { ...f.user, gender: f.user.gender || known, ...revealedPhoto(c.peer, f.user.has_photo) };
        // The door closed when they left: a new knock starts a new chat.
        if (startOver(f.user_id, c)) moved = true;
      }
    }
    refreshCounts();
    refreshPerson(f.user_id);
    refreshDeskPeople();
    // A kept chat with them offers Knock again only while they are here.
    if (moved || (!c && state.archive.has(f.user_id))) redrawChatsSoon();
  },

  dm(f) {
    const mine = f.from === state.me.id;
    const peerId = mine ? f.to : f.from;
    // A line they sent just before I blocked them can still arrive; it
    // must not open a new chat with someone blocked.
    if (state.blocked.some((p) => p.id === peerId)) return;
    const c = convo(peerId);
    const move = moveChat(peerId, c, f.knock ? (mine ? 'knockSent' : 'knockIn') : 'message');
    if (move === 'refused') return;
    if (f.knock) {
      c.ladder = LADDER_START;
      c.knockSeen = false;
      markRestart(c); // a new conversation, below the old one's messages
    }
    keepMessage(c, f);
    if (!mine) {
      const viewing = isViewing(peerId);
      notify(f.knock ? 'knock' : viewing ? 'tick' : 'dm');
      if (!viewing) c.unread++;
      if (f.knock && !viewing) announceKnock(peerId, c.peer.name);
      else sayPrivate(peerId, c.peer.name, f, viewing);
    }
    saveArchiveSoon();
    if (move === 'stayed') {
      showNewMessage(peerId, c, f);
      return;
    }
    refreshPerson(peerId); // Knock becomes Open chat on their card
    redrawChatsSoon();
  },

  door(f) {
    const c = convo(f.with.id);
    if (moveChat(f.with.id, c, 'opened') === 'refused') return;
    c.peer = f.with;
    c.ladder = LADDER_START;
    addMarker(c, { door: true });
    notify('door');
    refreshPerson(f.with.id);
  },

  door_closed(f) {
    endCallWith(f.with);
    endLinkWith(f.with);
    const c = state.convos.get(f.with);
    if (f.reason === 'left') {
      // They did not come back in time; the chat ends as a leave does.
      // Between members, one letter may still follow for a day.
      if (f.letter_until && c) state.letterTo.set(f.with, { name: c.peer.name, until: f.letter_until });
      const here = state.online.has(f.with);
      if (c && here) toast(t(f.by_me ? 'youLeftChat' : 'theyLeftChat', { name: c.peer.name }), false, `left-${f.with}`);
      let moved = Boolean(c) && endLeftChat(f.with, c);
      // Leave chat blocks nobody, so they are still here to knock on.
      if (c && here && state.convos.get(f.with) === c && startOver(f.with, c)) moved = true;
      if (moved) redrawChatsSoon();
      refreshPerson(f.with);
      return;
    }
    if (!c || moveChat(f.with, c, f.by_me ? 'decline' : 'declined') === 'refused') return;
    if (f.by_me) {
      // A passed knock is gone, from the kept chats too: during Pass's undo
      // time the device may have saved it.
      state.convos.delete(f.with);
      state.archive.delete(f.with);
      saveArchive();
      forgetWayBack(f.with);
      movePlace('close', f.with);
    }
    refreshPerson(f.with);
    redrawChatsSoon();
  },

  closer(f) {
    const c = state.convos.get(f.with);
    if (!c) return;
    const was = c.ladder;
    const next = nextState(LADDER, was, ladderOf(f));
    if (next == null) {
      refuse(`ladder ${f.with}`, was, ladderOf(f));
      return;
    }
    c.ladder = next;
    if (f.peer) {
      c.peer = { ...c.peer, ...f.peer };
      refreshPerson(f.with); // their photo now shows on the card
    }
    if (next === 'close' && was !== 'close') {
      addMarker(c, { ladder: 'close' });
      notify('door');
      considerLinks(); // a close chat may leave a full server
      return;
    }
    if (next === 'invited' && was !== 'invited') {
      notify('knock');
      if (!isViewing(f.with)) toast(t('closerAsked', { name: c.peer.name }), false, `closer-${f.with}`, { label: t('see'), go: () => openChat(f.with) });
    }
    saveArchiveSoon();
    redrawChatsSoon();
  },

  call(f) {
    onCallFrame(f);
  },

  direct(f) {
    setDirectMode(!!f.on);
  },

  link(f) {
    onLinkFrame(f);
  },

  seen(f) {
    onSeen(f);
  },

  letter(f) {
    keepLetter(f);
    notify('dm');
    toast(t('letterIn', { name: f.name }), false, `letter-${f.id}`, { label: t('see'), go: openLetters });
    redrawChatsSoon();
  },

  letter_sent(f) {
    toast(t('letterSent', { time: clock(f.deliver_at) }));
  },

  viewed(f) {
    if (f.by === state.me?.id) {
      markSpent(f.id); // opened in another tab
      return;
    }
    state.openedByThem.add(f.id);
    redrawOnce(f.id, true);
  },

  captured(f) {
    const name = state.convos.get(f.by)?.peer.name || state.online.get(f.by)?.name || 'Someone';
    notify('dm');
    toast(t('captured', { name }), true, `captured-${f.id}-${f.by}`, { label: t('see'), go: () => openChat(f.by) });
  },

  removed(f) {
    const kept = (m) => m.id !== f.message_id;
    state.feed = state.feed.filter(kept);
    forgetLine(f.message_id);
    for (const c of state.convos.values()) c.msgs = c.msgs.filter(kept);
    // A message a moderator removed must not survive on the device either.
    // Most removals are room lines, which no kept chat holds.
    const holding = [...state.archive].filter(([, chat]) => !chat.msgs.every(kept));
    for (const [id, chat] of holding) state.archive.set(id, { ...chat, msgs: chat.msgs.filter(kept) });
    if (holding.length) saveArchive();
    // Redraw rather than delete the node: the next line may need its face
    // and name back if the removed one headed its group.
    if (screen.is('room')) redrawFeed();
    if (state.side === 'chats') redrawChatsSoon();
  },

  notice(f) {
    if (f.code === 'kicked' || f.code === 'banned') {
      endSession(f.text);
      return;
    }
    toast(f.code === 'report_actioned' ? t('reportThanks') : f.text, !GOOD_NOTICES.has(f.code));
  },

  error(f) {
    // A refused link step is not the person's doing and needs no words:
    // the chat goes on through the server.
    if (f.command === 'link') {
      endLinkWith(f.to);
      return;
    }
    if (f.command === 'call') callRefused(f.to);
    if (f.code === 'RECONSIDER') openReconsider(f.error);
    else if (f.code === 'RATE_LIMITED' && f.retry_in) {
      waitMinute(f.retry_in);
      toast(sendAgainText(f.retry_in * 1000), true, 'send-guard');
    } else toast(asSentence(f.error), true);
  },
};

// Direct messages (link.js) are drawn and kept exactly as the server's
// are. One that never arrived is taken back before it goes through the
// server, whose echo draws it again.
linkHooks.message = (f) => HANDLERS.dm(f);
linkHooks.seen = onSeen;
linkHooks.unsent = (peerId, id) => {
  const c = state.convos.get(peerId);
  if (!c) return;
  c.msgs = c.msgs.filter((m) => m.id !== id);
  redrawChatsSoon();
};

// handleFrame runs the handler for one frame; unknown types are ignored,
// so an older client keeps working next to a newer server.
export function handleFrame(frame) {
  HANDLERS[frame.type]?.(frame);
}
