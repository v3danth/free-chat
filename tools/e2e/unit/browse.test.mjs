// The order profiles are looked through (web/room/browse.js).
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { browseOrder, neighbour, placeIn } from '../../../web/room/browse.js';

const sections = [
  { key: 'city', people: [{ id: 7 }, { id: 3 }] },
  { key: 'country', people: [] },
  { key: 'all', people: [{ id: 9 }] },
];

test('the order is Tonight\'s: sections top to bottom, each as listed', () => {
  assert.deepEqual(browseOrder(sections), [7, 3, 9]);
  assert.deepEqual(browseOrder([]), []);
});

test('the next and the one before, across a section\'s end', () => {
  const ids = browseOrder(sections);
  assert.equal(neighbour(ids, 7, 1), 3);
  assert.equal(neighbour(ids, 3, 1), 9);
  assert.equal(neighbour(ids, 9, -1), 3);
});

test('the ends do not wrap, and someone not listed leads nowhere', () => {
  const ids = browseOrder(sections);
  assert.equal(neighbour(ids, 9, 1), null);
  assert.equal(neighbour(ids, 7, -1), null);
  assert.equal(neighbour(ids, 42, 1), null);
  assert.equal(neighbour([], 7, 1), null);
});

test('the place counts from 1', () => {
  const ids = browseOrder(sections);
  assert.deepEqual(placeIn(ids, 7), { at: 1, of: 3 });
  assert.deepEqual(placeIn(ids, 9), { at: 3, of: 3 });
  assert.equal(placeIn(ids, 42), null);
});
