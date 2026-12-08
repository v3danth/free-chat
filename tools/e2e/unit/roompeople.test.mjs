// Who the page thinks is in each room (web/core/roompeople.js), which the
// @ list and the mention highlight read. Pure state, so it runs without a
// server: node --test tools/e2e/unit

import assert from 'node:assert/strict';
import { beforeEach, test } from 'node:test';
import {
  changeRoomPeople, forgetAllRoomPeople, forgetPersonInRooms, forgetRoomPeople, onlineIn, setRoomPeople,
} from '../../../web/core/roompeople.js';

const card = (id) => ({ id, name: `p${id}` });
const online = new Map([1, 2, 3, 4].map((id) => [id, card(id)]));
const idsIn = (roomId) => onlineIn(roomId, online).map((c) => c.id).sort();

beforeEach(forgetAllRoomPeople);

test('a room offers only its own people who are online', () => {
  setRoomPeople(9, [1, 2, 7]);
  assert.deepEqual(idsIn(9), [1, 2], 'someone offline (7) is not offered');
});

test('a room whose list has not come offers nobody', () => {
  assert.deepEqual(idsIn(9), []);
});

test('changes add and remove people; a full list replaces the old one', () => {
  setRoomPeople(9, [1]);
  changeRoomPeople(9, [2, 3], [1]);
  assert.deepEqual(idsIn(9), [2, 3]);
  setRoomPeople(9, [4]);
  assert.deepEqual(idsIn(9), [4]);
});

test('a change for a room without a list is dropped', () => {
  changeRoomPeople(9, [1], []);
  assert.deepEqual(idsIn(9), [], 'a list made of changes alone would miss everyone already there');
});

test('leaving a room forgets its list', () => {
  setRoomPeople(9, [1]);
  forgetRoomPeople(9);
  changeRoomPeople(9, [2], []);
  assert.deepEqual(idsIn(9), []);
});

test('someone who goes offline or is blocked leaves every list', () => {
  setRoomPeople(9, [1, 2]);
  setRoomPeople(10, [1, 3]);
  forgetPersonInRooms(1);
  assert.deepEqual([idsIn(9), idsIn(10)], [[2], [3]]);
});

test('hello clears every list', () => {
  setRoomPeople(9, [1]);
  forgetAllRoomPeople();
  assert.deepEqual(idsIn(9), []);
});
