// Drift: "@name" in a room. Names may hold "." and "-", which end a word,
// so a mention is matched against the names of the people in that room,
// longest first: "@ann.b" is ann.b, not ann. This module finds mentions,
// highlights them and suggests names while typing. It also draws the room
// calls, "@any" and staff's "@all" (internal/chat/calls.go), but only from
// the mark the server puts on a line, never from its words: a line cannot
// fake a call.

import { h } from '../core/dom.js';
import { avatar, whoName } from './person.js';
import { onlineIn } from '../core/roompeople.js';
import { MAIN_ROOM, isStaffReady, state } from '../core/state.js';
import { genderAge, t } from '../core/words.js';

const MENTION_SUGGESTIONS = 6;

// CALL_HINTS say what each room call does, beside it in the @ list.
const CALL_HINTS = { any: 'callAnyHint', all: 'callAllHint' };

const isWordChar = (ch) => !!ch && /[\p{L}\p{N}_]/u.test(ch);

function mentionsMe(text) {
  const me = (state.me?.name || '').toLowerCase();
  if (!me || !text) return false;
  const lower = text.toLowerCase();
  for (let i = lower.indexOf('@' + me); i !== -1; i = lower.indexOf('@' + me, i + 1)) {
    if (!isWordChar(lower[i + 1 + me.length])) return true;
  }
  return false;
}

// isAtMe: someone else wrote this room line and it reaches me: it
// @mentions me, or staff called everyone with @all.
export const isAtMe = (ev) => ev.sender_id !== state.me?.id && (ev.call === 'all' || mentionsMe(ev.content));

// peopleIn is who is in a room as far as the page knows, without me:
// everyone online in the main room, elsewhere only the people in that
// room who are online.
const peopleIn = (roomId) => (roomId === MAIN_ROOM ? [...state.online.values()] : onlineIn(roomId, state.online));

// mentionables is who can be @mentioned in each room (its people, and
// you), longest name first and lowercased once. Rebuilding and sorting it
// for every line with an "@" cost a sort of the whole room per line, so it
// is kept until someone arrives, leaves, changes name or changes room.
const mentionables = new Map();
function mentionNames(roomId) {
  let names = mentionables.get(roomId);
  if (!names) {
    names = [state.me, ...peopleIn(roomId)].filter((p) => p?.name)
      .map((card) => ({ card, name: card.name, lower: card.name.toLowerCase() }))
      .sort((a, b) => b.name.length - a.name.length);
    mentionables.set(roomId, names);
  }
  return names;
}

export const forgetMentionNames = () => { mentionables.clear(); };

// endsCall: the call word ending at text[i] ends there, as the server
// reads it (endsName in internal/chat/calls.go): "." and "-" may follow
// only when no letter or digit comes after them, or it is a name.
const endsCall = (text, i) => !isWordChar(text.slice(i).replace(/^[.-]+/, '')[0]);

// richText splits text into plain runs and highlighted mentions of the
// people in room roomId (or you), so a name is never drawn as a mention in
// a room its owner is not in. Private chats give no room, and match anyone
// online. call is the server's mark on a room line ('any' or 'all'): its
// word is highlighted too, where no longer name in the room starts the
// same way. The result is still text nodes only.
export function richText(text, roomId = MAIN_ROOM, call = '') {
  if (!text.includes('@')) return [text];
  const names = mentionNames(roomId);
  // Lowercasing can change a string's length (rare scripts); then compare
  // slice by slice so indexes still line up with the original text.
  const lower = text.toLowerCase();
  const sameLength = lower.length === text.length;
  const at = (i, n) => (sameLength ? lower.startsWith(n.lower, i) : text.substr(i, n.name.length).toLowerCase() === n.lower);
  const out = [];
  let from = 0;
  for (let i = text.indexOf('@'); i !== -1; i = text.indexOf('@', i + 1)) {
    if (i < from || isWordChar(text[i - 1])) continue;
    const name = names.find((n) => at(i + 1, n) && !isWordChar(text[i + 1 + n.name.length]))?.name;
    const word = name ?? (call && at(i + 1, { name: call, lower: call }) && endsCall(text, i + 1 + call.length) ? call : null);
    if (!word) continue;
    if (i > from) out.push(text.slice(from, i));
    const kind = !name ? ' call' : name.toLowerCase() === state.me?.name.toLowerCase() ? ' me' : '';
    out.push(h('span', { class: `mention${kind}` }, text.substr(i, word.length + 1)));
    from = i + 1 + word.length;
  }
  if (from < text.length) out.push(text.slice(from));
  return out;
}

// anyCall and allCall are the room calls the @ list offers for typed, the
// text after "@". @any comes first while typed could still become it:
// anyone may use it, and docs/room-calls.md puts it first. Staff's @all
// calls everyone in the room, so it comes after the people and only once
// the whole word is typed: completing "Alex" from "@al" must never pick
// it. It is offered only when the server lets this connection use it.
const anyCall = (typed) => ('any'.startsWith(typed) ? [{ call: 'any' }] : []);
const allCall = (typed) => (typed === 'all' && isStaffReady() ? [{ call: 'all' }] : []);

// optionParts is what one row of the @ list shows: a call and what it
// does, or a person.
const optionParts = (pick) => (pick.call
  ? [h('span', { class: 'call-at', 'aria-hidden': 'true' }, '@'), h('b', {}, `@${pick.call}`), h('small', {}, t(CALL_HINTS[pick.call]))]
  : [avatar(pick, 28), whoName(pick), h('small', {}, genderAge(pick))]);

// mentionBox suggests the room calls and the people in the room on screen
// while typing "@" in input; picking one writes "@name ". The room is read
// as each key is typed, because the composer stays the same when the room
// changes. Returns the popup to place beside the input.
//
// It is an ARIA combobox: the box keeps focus, arrows move the picked
// row, and a screen reader hears each row as it is picked
// (aria-activedescendant). Rows are not buttons, so Tab never stops on
// them.
let mentionLists = 0;
export function mentionBox(input) {
  const listId = `mentions-${++mentionLists}`;
  const pop = h('div', { class: 'mention-pop', role: 'listbox', id: listId, 'aria-label': t('mentionList'), hidden: true });
  Object.entries({ role: 'combobox', 'aria-autocomplete': 'list', 'aria-controls': listId, 'aria-expanded': 'false' })
    .forEach(([k, v]) => input.setAttribute(k, v));
  let matches = [];
  let pick = 0;
  const query = () => /(?:^|\s)@([^\s@]{0,32})$/.exec(input.value.slice(0, input.selectionStart ?? input.value.length));
  const close = () => {
    pop.hidden = true;
    matches = [];
    input.setAttribute('aria-expanded', 'false');
    input.removeAttribute('aria-activedescendant');
  };
  const choose = (match) => {
    const caret = input.selectionStart ?? input.value.length;
    const before = input.value.slice(0, caret).replace(/@[^\s@]*$/, `@${match.call ?? match.name} `);
    input.value = before + input.value.slice(caret);
    input.setSelectionRange(before.length, before.length);
    input.focus();
    close();
  };
  const draw = () => {
    pop.replaceChildren(...matches.map((match, i) => h('div', {
      class: `mention-opt${match.call ? ' call' : ''}`, role: 'option', id: `${listId}-${i}`, 'aria-selected': String(i === pick),
      onmousedown: (e) => { e.preventDefault(); choose(match); },
    }, optionParts(match))));
    pop.hidden = !matches.length;
    input.setAttribute('aria-expanded', String(!pop.hidden));
    if (pop.hidden) input.removeAttribute('aria-activedescendant');
    else input.setAttribute('aria-activedescendant', `${listId}-${pick}`);
  };
  input.addEventListener('input', () => {
    const m = query();
    if (!m) { close(); return; }
    const q = m[1].toLowerCase();
    const people = peopleIn(state.roomId);
    const all = allCall(q); // kept in view however many names match
    matches = [...anyCall(q), ...people.filter((c) => c.name.toLowerCase().startsWith(q)),
      ...people.filter((c) => !c.name.toLowerCase().startsWith(q) && c.name.toLowerCase().includes(q))]
      .slice(0, MENTION_SUGGESTIONS - all.length).concat(all);
    pick = 0;
    draw();
  });
  input.addEventListener('keydown', (e) => {
    if (pop.hidden) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      pick = (pick + (e.key === 'ArrowDown' ? 1 : matches.length - 1)) % matches.length;
      draw();
    } else if (e.key === 'Enter' || e.key === 'Tab') {
      e.preventDefault();
      choose(matches[pick]);
    } else if (e.key === 'Escape') {
      // One Escape closes the list and nothing else: the reply being
      // written stays (room/reply.js listens for Escape too).
      e.stopImmediatePropagation();
      close();
    }
  }, true);
  // Leaving the box closes the list a moment later. Coming back before
  // then cancels that close: a tap away and straight back, then "@",
  // must not lose the list it just opened (F79 in docs/test-plan.md).
  let closing = 0;
  input.addEventListener('blur', () => { closing = setTimeout(close, 100); });
  input.addEventListener('focus', () => clearTimeout(closing));
  return pop;
}
