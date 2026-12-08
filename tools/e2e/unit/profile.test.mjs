// What a new sign-in removes of the guest card saved before it
// (web/session/profile.js). A guest who came back each day after the
// 24-hour login was a new account each time, and every earlier one's
// chats, nicknames and blocked list stayed in the browser until Leave
// (review note 29).

import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';
import { forgetEarlierGuest, isSavedAccount, rememberProfile, savedProfile } from '../../../web/session/profile.js';
import { storedKeys } from '../../../web/core/store.js';

const nodeStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
afterEach(() => Object.defineProperty(globalThis, 'localStorage', nodeStorage));

// useMemoryStorage makes the global localStorage a fresh working one, as
// a browser's, filled with items.
function useMemoryStorage(items) {
  const map = new Map(Object.entries(items));
  const storage = {
    get length() { return map.size; },
    key: (i) => [...map.keys()][i] ?? null,
    getItem: (key) => map.get(key) ?? null,
    setItem: (key, value) => { map.set(key, String(value)); },
    removeItem: (key) => { map.delete(key); },
  };
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, get: () => storage });
}

// keptFor is what a browser holds after account 7 used it, and accounts
// 17 and 70 before it, with the card saved as card says.
const keptFor = (card) => ({
  'drift.token': 'login-of-7',
  'drift.profile': JSON.stringify(card),
  'drift.device': 'random-number',
  'drift.sounds': '{"on":false}',
  'drift.chats.7': '[]', 'drift.letters.7': '[]', 'drift.nicknames.7': '{}', 'drift.spent.7': '[]',
  'drift.blocked.7': '[]', 'drift.notes.7': '{}',
  'drift.chats.17': '[]', 'drift.letters.70': '[]',
});

const guest7 = { id: 7, kind: 'guest', name: 'Asha' };
const sorted = () => storedKeys().sort();

test('another account signing in after a guest removes that guest\'s keys, and nothing else', () => {
  useMemoryStorage(keptFor(guest7));
  forgetEarlierGuest(savedProfile(), { id: 12, kind: 'guest' });
  assert.deepEqual(sorted(), ['drift.chats.17', 'drift.device', 'drift.letters.70', 'drift.profile', 'drift.sounds', 'drift.token']);
});

test('a member who signs in after a guest removes the guest\'s keys too', () => {
  useMemoryStorage(keptFor(guest7));
  forgetEarlierGuest(savedProfile(), { id: 70, kind: 'member' });
  assert.equal(storedKeys().some((key) => key.endsWith('.7')), false);
});

test('the same account signing in again, or saving its card, keeps everything', () => {
  for (const me of [{ id: 7, kind: 'guest' }, { id: 7, kind: 'member' }]) {
    useMemoryStorage(keptFor(guest7));
    const before = sorted();
    forgetEarlierGuest(savedProfile(), me);
    assert.deepEqual(sorted(), before, `${me.kind} 7`);
  }
});

test('a member\'s keys stay when someone else signs in, and so do those of a card older builds saved', () => {
  for (const card of [{ id: 7, kind: 'member', name: 'Asha' }, { kind: 'guest', name: 'Asha' }]) {
    useMemoryStorage(keptFor(card));
    const before = sorted();
    forgetEarlierGuest(savedProfile(), { id: 12, kind: 'guest' });
    assert.deepEqual(sorted(), before, JSON.stringify(card));
  }
});

test('the saved card keeps the account id, so the next sign-in knows whose keys to remove', () => {
  useMemoryStorage({});
  rememberProfile({ id: 7, kind: 'guest', name: 'Asha', gender: 'woman', age: 25 });
  assert.equal(savedProfile().id, 7);
});

test('only the account the saved card names writes what the browser keeps', () => {
  useMemoryStorage(keptFor(guest7));
  assert.equal(isSavedAccount(7), true, 'the account that signed in last');
  assert.equal(isSavedAccount(12), false, 'an account another sign-in replaced');
  useMemoryStorage({ 'drift.profile': JSON.stringify({ kind: 'guest', name: 'Asha' }) });
  assert.equal(isSavedAccount(7), false, 'a card older builds saved, with no id: hello saves it again');
  useMemoryStorage({});
  assert.equal(isSavedAccount(7), false, 'no card: Leave Drift removed it, in another tab');
});
