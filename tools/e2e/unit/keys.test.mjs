// Which browser keys Leave removes (web/core/keys.js). Leave once missed
// keys because they were named one by one: the notes key older builds
// wrote fell out of the list when nicknames came (finding F29).

import assert from 'node:assert/strict';
import { test } from 'node:test';
import * as keys from '../../../web/core/keys.js';

const { DEVICE_KEY, LAST_CARD_KEY, PLACE_KEY, PROFILE_KEY, SEND_PREFS_KEY, SOUNDS_KEY, TOKEN_KEY, isAccountKey, isKeyOf } = keys;
const perAccount = [keys.chatsKey, keys.lettersKey, keys.nicknamesKey, keys.spentKey, keys.blockedKey];

test('every key starts with drift., which is how Leave finds it', () => {
  for (const [name, value] of Object.entries(keys)) {
    if (value === isAccountKey || value === isKeyOf) continue;
    assert.match(typeof value === 'function' ? value(7) : value, /^drift\./, name);
  }
});

test('Leave removes the login, the card and the tab\'s place, for any account, and what older builds left', () => {
  const removed = [
    TOKEN_KEY, PROFILE_KEY, PLACE_KEY, ...perAccount.flatMap((key) => [key(7), key(12345)]),
    'drift.notes.7', 'drift.tomorrow.7', 'drift.recents', 'drift.room', 'drift.look', 'drift.plain',
  ];
  for (const key of removed) assert.equal(isAccountKey(key), true, key);
});

test('Leave keeps the device number, the settings, and keys that are not Drift\'s', () => {
  for (const key of [DEVICE_KEY, SOUNDS_KEY, SEND_PREFS_KEY, LAST_CARD_KEY, 'drift', 'driftwood', 'theme']) assert.equal(isAccountKey(key), false, key);
});

test('an account\'s own keys are the ones that end in its id, and no other account\'s', () => {
  for (const key of [...perAccount.map((key) => key(7)), 'drift.notes.7', 'drift.tomorrow.7']) assert.equal(isKeyOf(key, 7), true, key);
  const others = [...perAccount.flatMap((key) => [key(17), key(70), key(77)]), TOKEN_KEY, PROFILE_KEY, PLACE_KEY, DEVICE_KEY, 'drift.recents', 'other.chats.7'];
  for (const key of others) assert.equal(isKeyOf(key, 7), false, key);
});
