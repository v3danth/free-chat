// The storage helpers (web/core/store.js) in every browser they meet. In a
// browser that blocks site data even reading the localStorage name throws
// a SecurityError. The helpers once named it in a default parameter, which
// runs before the try, so the first read at start-up threw and the page
// stayed blank (review note 28, finding F94).

import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';
import { readJSON, readStore, storedKeys, writeJSON, writeStore } from '../../../web/core/store.js';

const nodeStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
afterEach(() => Object.defineProperty(globalThis, 'localStorage', nodeStorage));

// useStorage makes the global localStorage what a browser hands the page.
function useStorage(get) {
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, get });
}

// memoryStorage stands in for a browser's working localStorage. With full
// set, every write is refused as over the quota.
function memoryStorage({ full = false } = {}) {
  const items = new Map();
  return {
    get length() { return items.size; },
    key: (i) => [...items.keys()][i] ?? null,
    getItem: (key) => items.get(key) ?? null,
    setItem(key, value) {
      if (full) throw new DOMException('The quota has been exceeded.', 'QuotaExceededError');
      items.set(key, String(value));
    },
    removeItem: (key) => { items.delete(key); },
  };
}

test('a browser that blocks site data reads nothing and keeps nothing, and never throws', () => {
  useStorage(() => { throw new DOMException('The operation is insecure.', 'SecurityError'); });
  assert.equal(readStore('drift.token'), null);
  assert.equal(readJSON('drift.profile'), null);
  assert.deepEqual(storedKeys(), []);
  assert.doesNotThrow(() => writeStore('drift.token', 'abc'));
  assert.doesNotThrow(() => writeStore('drift.token', null));
  assert.doesNotThrow(() => writeJSON('drift.profile', { name: 'asha' }));
});

test('a full quota turns a write into a no-op', () => {
  const storage = memoryStorage({ full: true });
  useStorage(() => storage);
  assert.doesNotThrow(() => writeStore('drift.token', 'abc'));
  assert.doesNotThrow(() => writeJSON('drift.profile', { name: 'asha' }));
  assert.equal(readStore('drift.token'), null);
});

test('working storage reads back what was written, and null removes it', () => {
  const storage = memoryStorage();
  useStorage(() => storage);
  writeStore('drift.token', 'abc');
  writeJSON('drift.profile', { name: 'asha' });
  assert.equal(readStore('drift.token'), 'abc');
  assert.deepEqual(readJSON('drift.profile'), { name: 'asha' });
  assert.deepEqual(storedKeys().sort(), ['drift.profile', 'drift.token']);
  writeStore('drift.token', null);
  writeJSON('drift.profile', null);
  assert.deepEqual(storedKeys(), []);
});
