// Drift: nicknames you give people, kept only in this browser. They are
// never sent to the server or to the person: a note to yourself, like a
// contact name. Wherever a nickname shows, the person's real name shows
// beside it, so a nickname can never pass someone off as someone else.

import { nicknamesKey } from './keys.js';
import { readJSON, writeJSON } from './store.js';
import { state } from './state.js';

// NICKNAME_MAX is the longest nickname, in characters.
export const NICKNAME_MAX = 24;

let cache = null; // { userId, names: { [personId]: nickname } }

function names() {
  const me = state.me?.id;
  if (!me) return {};
  if (cache?.userId !== me) cache = { userId: me, names: readJSON(nicknamesKey(me)) || {} };
  return cache.names;
}

// nicknameOf is the nickname given to personId, or ''.
export const nicknameOf = (personId) => names()[personId] || '';

// setNickname gives personId a nickname; an empty one removes it. It
// returns the nickname as kept (trimmed, single spaced, at most
// NICKNAME_MAX characters).
export function setNickname(personId, raw) {
  const nick = [...String(raw).trim().replace(/\s+/g, ' ')].slice(0, NICKNAME_MAX).join('');
  const all = { ...names() };
  if (nick) all[personId] = nick;
  else delete all[personId];
  cache = { userId: state.me.id, names: all };
  writeJSON(nicknamesKey(state.me.id), all);
  return nick;
}
