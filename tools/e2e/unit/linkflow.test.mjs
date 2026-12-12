import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  LINK, PIECE_BYTES, directId, goesDirect, isDirectId, mayLink, nextLinkState, offersLink, pieceCount,
} from '../../../web/room/linkflow.js';

test('a link moves only along the designed paths', () => {
  assert.equal(nextLinkState('server', 'start'), 'linking');
  assert.equal(nextLinkState('linking', 'opened'), 'direct');
  assert.equal(nextLinkState('linking', 'failed'), 'server');
  assert.equal(nextLinkState('direct', 'closed'), 'server');
  for (const state of Object.keys(LINK)) {
    assert.equal(nextLinkState(state, 'sync'), 'server', `${state} starts clean after a reconnect`);
  }
});

test('moves nobody designed are refused', () => {
  assert.equal(nextLinkState('linking', 'start'), null, 'no second link while one is being made');
  assert.equal(nextLinkState('direct', 'start'), null);
  assert.equal(nextLinkState('server', 'opened'), null, 'an open nobody asked for');
  assert.equal(nextLinkState('server', 'closed'), null);
  assert.equal(nextLinkState('direct', 'failed'), null);
  assert.equal(nextLinkState('nowhere', 'start'), null);
});

test('every state has a way back to the server', () => {
  for (const [state, moves] of Object.entries(LINK)) {
    assert.ok(Object.values(moves).includes('server'), `${state} can reach the server`);
  }
});

test('a message goes direct only on a finished link', () => {
  assert.equal(goesDirect('direct'), true);
  assert.equal(goesDirect('linking'), false, 'a link still being made must not hold a message');
  assert.equal(goesDirect('server'), false);
});

test('a chat links only when the server is full and the calls rule holds', () => {
  const ok = { directMode: true, hasIce: true, phase: 'open', ladder: 'close', away: false };
  assert.equal(mayLink(ok), true);
  assert.equal(mayLink({ ...ok, directMode: false }), false, 'never before the limit');
  assert.equal(mayLink({ ...ok, hasIce: false }), false, 'calls are off');
  assert.equal(mayLink({ ...ok, phase: 'incoming' }), false, 'a knock is not a chat yet');
  assert.equal(mayLink({ ...ok, ladder: 'asked' }), false, 'not close: no IP address is shown');
  assert.equal(mayLink({ ...ok, away: true }), false);
});

test('two pages agree on who offers', () => {
  assert.equal(offersLink(3, 9), true);
  assert.equal(offersLink(9, 3), false);
});

test('files are cut into pieces every browser carries', () => {
  assert.equal(pieceCount(0), 1);
  assert.equal(pieceCount(PIECE_BYTES), 1);
  assert.equal(pieceCount(PIECE_BYTES + 1), 2);
  assert.equal(pieceCount(640 * 1024), 40);
});

test('direct ids never look like server ids and do not repeat', () => {
  const seen = new Set();
  for (let i = 0; i < 1000; i += 1) seen.add(directId());
  assert.equal(seen.size, 1000);
  assert.equal(isDirectId(directId()), true);
  assert.equal(isDirectId(42), false);
  assert.equal(isDirectId('42'), false);
  // The counter alone keeps ids apart even if the random source repeats.
  assert.notEqual(directId(() => 0.5), directId(() => 0.5));
});
