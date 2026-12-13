// Where a tab is: its tab, its shared pane and its open chat (web/core/place.js).
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { PLACE, VIEWS } from '../../../web/core/place.js';

const start = { view: 'room', side: 'people', active: null };

test('showing a tab: Tonight and Chats take the shared pane, the Lounge leaves it', () => {
  const chats = PLACE.show(start, 'chats');
  assert.deepEqual(chats, { view: 'chats', side: 'chats', active: null });
  assert.deepEqual(PLACE.show(chats, 'room'), { view: 'room', side: 'chats', active: null });
  assert.deepEqual(PLACE.show(chats, 'people'), { view: 'people', side: 'people', active: null });
});

test('a tab that does not exist moves nothing', () => {
  for (const view of [undefined, null, '', 'desk']) assert.equal(PLACE.show(start, view), start);
  assert.deepEqual(VIEWS, ['room', 'people', 'chats']);
});

test('opening a chat lands on Chats from any tab, and switching tabs keeps it open', () => {
  for (const view of VIEWS) {
    assert.deepEqual(PLACE.open(PLACE.show(start, view), 7), { view: 'chats', side: 'chats', active: 7 });
  }
  assert.equal(PLACE.show(PLACE.open(start, 7), 'room').active, 7);
});

test('closing: the open chat, or one peer\'s chat only if it is the open one', () => {
  const open = PLACE.open(start, 7);
  assert.deepEqual(PLACE.close(open), { view: 'chats', side: 'chats', active: null });
  assert.deepEqual(PLACE.close(open, 7), { view: 'chats', side: 'chats', active: null });
  assert.equal(PLACE.close(open, 8), open);
  assert.equal(PLACE.close(start), start);
  assert.equal(PLACE.close(start, 7), start);
});

test('someone who came back under a new id keeps their open chat; any other chat stays put', () => {
  const open = PLACE.open(start, 7);
  assert.equal(PLACE.rekey(open, 7, 70).active, 70);
  assert.equal(PLACE.rekey(open, 8, 80), open);
});

test('no move changes the place it was given', () => {
  const open = Object.freeze(PLACE.open(start, 7));
  PLACE.show(open, 'room');
  PLACE.close(open);
  PLACE.rekey(open, 7, 70);
  assert.deepEqual(open, { view: 'chats', side: 'chats', active: 7 });
});
