// The order profiles are looked through (web/room/browse.js).
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { BROWSE, browseOrder, neighbour, placeIn, stepFrom } from '../../../web/room/browse.js';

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

// next is BROWSE's move from state on event, or undefined when refused.
const next = (state, event) => BROWSE[state]?.[event];

test('browsing: a card opens a profile, steps stay on one, and Back closes it', () => {
  assert.equal(next('list', 'open'), 'profile');
  assert.equal(next('profile', 'step'), 'profile');
  assert.equal(next('profile', 'open'), 'profile');
  assert.equal(next('profile', 'close'), 'list');
});

test('browsing: the chat a profile opened leads back to it, or to the list when they left', () => {
  assert.equal(next('profile', 'write'), 'chat');
  assert.equal(next('chat', 'back'), 'profile');
  assert.equal(next('chat', 'lost'), 'list');
  assert.equal(next('chat', 'open'), 'profile');
});

test('browsing: moves nobody designed are refused', () => {
  for (const [state, event] of [['list', 'step'], ['list', 'close'], ['list', 'write'], ['list', 'back'], ['profile', 'back'], ['profile', 'lost'], ['chat', 'step'], ['chat', 'close'], ['chat', 'write']]) {
    assert.equal(next(state, event), undefined, `${event} from ${state}`);
  }
  assert.deepEqual(Object.keys(BROWSE).sort(), ['chat', 'list', 'profile']);
});

test('a step from someone still listed is the neighbour', () => {
  assert.equal(stepFrom([7, 3, 9], 3, 1, 1), 9);
  assert.equal(stepFrom([7, 3, 9], 3, -1, 1), 7);
  assert.equal(stepFrom([7, 3, 9], 9, 1, 2), null);
});

test('a step from someone who left goes to who took their place, or the one before', () => {
  // 3 was at place 1 of [7, 3, 9] and left.
  assert.equal(stepFrom([7, 9], 3, 1, 1), 9);
  assert.equal(stepFrom([7, 9], 3, -1, 1), 7);
  // The last one left: nobody after, the one before is still there.
  assert.equal(stepFrom([7, 3], 9, 1, 2), null);
  assert.equal(stepFrom([7, 3], 9, -1, 2), 3);
  // The first one left.
  assert.equal(stepFrom([3, 9], 7, 1, 0), 3);
  assert.equal(stepFrom([3, 9], 7, -1, 0), null);
  assert.equal(stepFrom([], 7, 1, 0), null);
});
