// A page behind the server's frames loads itself again (web/core/wire.js).

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { WIRE, isBehind, reloadIfBehind } from '../../../web/core/wire.js';

// tab is a browser tab with its own sessionStorage, counting reloads.
function tab() {
  const kept = new Map();
  const win = {
    reloads: 0,
    sessionStorage: { getItem: (k) => kept.get(k) ?? null, setItem: (k, v) => kept.set(k, v) },
    location: { reload: () => { win.reloads++; } },
  };
  return win;
}

test('the same version, an older server and a server that names none change nothing', () => {
  for (const theirs of [WIRE, WIRE - 1, undefined, null, 'x']) {
    const win = tab();
    assert.equal(reloadIfBehind(theirs, win), false, String(theirs));
    assert.equal(win.reloads, 0);
  }
});

test('a newer server makes the page load itself again, once for that version', () => {
  const win = tab();
  assert.equal(reloadIfBehind(WIRE + 1, win), true);
  assert.equal(win.reloads, 1);
  // The load brought the same old code (a cache in between): do not loop.
  assert.equal(reloadIfBehind(WIRE + 1, win), false);
  assert.equal(win.reloads, 1);
  // A later version is news again.
  assert.equal(reloadIfBehind(WIRE + 2, win), true);
  assert.equal(win.reloads, 2);
});

test('a browser that blocks storage stays up: it could not remember that it tried', () => {
  const win = tab();
  win.sessionStorage = { getItem() { throw new Error('blocked'); }, setItem() { throw new Error('blocked'); } };
  assert.equal(reloadIfBehind(WIRE + 1, win), false);
  assert.equal(win.reloads, 0);
});

test('isBehind is only true for a higher whole number not yet reloaded for', () => {
  assert.equal(isBehind(3, 2, null), true);
  assert.equal(isBehind(3, 2, 3), false);
  assert.equal(isBehind(2, 2, null), false);
  assert.equal(isBehind(2.5, 2, null), false);
});
