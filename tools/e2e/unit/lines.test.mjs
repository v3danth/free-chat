// Room lines and presence notices as the handlers read them
// (web/core/lines.js), read from the socket's bytes (web/core/wire.js).

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { idTime } from '../../../web/core/lines.js';
import { commandBytes, framesFrom } from '../../../web/core/wire.js';
import { testWire } from '../lib/wire.mjs';

const fromServer = (frames) => framesFrom(new Uint8Array(testWire.serverMessage(frames)));

test('a room line is a chat frame with its time, and no empty fields', () => {
  const id = 181234567890123;
  const [line] = fromServer({ type: 'chat', id, room_id: 1, sender_id: 7, name: 'asha', content: 'hello' });
  assert.deepEqual(line, { type: 'chat', id, room_id: 1, sender_id: 7, name: 'asha', content: 'hello', ts: idTime(id) });
  const [reply] = fromServer({ type: 'chat', id, room_id: 1, sender_id: 7, name: 'asha', content: 'hi', reply_to: 99 });
  assert.equal(reply.reply_to, 99);
});

test('an id past 32 bits is read whole', () => {
  for (const id of [2 ** 32 + 5, 2 ** 48 + 123, 2 ** 53 - 1]) {
    assert.equal(fromServer({ type: 'chat', id, room_id: 1, sender_id: id - 1, name: 'a' })[0].id, id);
  }
});

test('a presence notice with a card is a join that carries the card', () => {
  const user = { id: 7, kind: 'member', role: 'moderator', name: 'asha', gender: 'female', age: 25, tags: ['chai'], has_photo: true, city: 'Pune' };
  // flags is how kind, role and has_photo travelled; it stays on the card.
  assert.deepEqual(fromServer({ type: 'presence', event: 'join', user_id: 7, user }), [{ type: 'presence', event: 'join', user_id: 7, user: { ...user, flags: 7 } }]);
});

test('a card with nothing but a name has no tags and no gender', () => {
  const [{ user }] = fromServer({ type: 'presence', event: 'join', user_id: 8, user: { id: 8, kind: 'guest', role: 'user', name: 'kit', age: 30 } });
  assert.deepEqual(user, { id: 8, kind: 'guest', role: 'user', name: 'kit', age: 30, tags: null, flags: 0 });
});

test('a presence notice with only an id is that person leaving', () => {
  assert.deepEqual(fromServer({ type: 'presence', event: 'leave', user_id: 7 }), [{ type: 'presence', event: 'leave', user_id: 7 }]);
});

test('frames in one message come out in order, and history lines are chat lines', () => {
  const frames = fromServer([
    { type: 'people', people: [{ id: 1, kind: 'guest', role: 'user', name: 'a', age: 20 }] },
    { type: 'history', room_id: 4, messages: [{ id: 4096000, room_id: 4, sender_id: 1, name: 'a', content: 'one' }] },
    { type: 'awake' },
  ]);
  assert.deepEqual(frames.map((f) => f.type), ['people', 'history', 'awake']);
  assert.equal(frames[0].people[0].kind, 'guest');
  assert.deepEqual(frames[1].messages[0], { type: 'chat', id: 4096000, room_id: 4, sender_id: 1, name: 'a', content: 'one', ts: idTime(4096000) });
});

test('fields the handlers always read are there when the server sent nothing for them', () => {
  const [hello] = fromServer({ type: 'hello', you: { id: 1, kind: 'guest', role: 'user', name: 'a', age: 20 } });
  assert.deepEqual(hello.rooms, []);
  assert.deepEqual(hello.doors, []);
  assert.deepEqual(hello.in, []);
  assert.equal(hello.first_room, 0);
  assert.equal(hello.you.hide_gender, false);
  assert.deepEqual(hello.rate_limit, { limit: 0, window_seconds: 0, remaining: 0, reset_in_seconds: 0 });
  assert.equal(hello.pace, undefined);
});

test('a frame number this page does not know is skipped', () => {
  const known = new Uint8Array(testWire.serverMessage({ type: 'awake' }));
  const later = Uint8Array.from([...[0xfa, 0x3e, 0x02, 1, 2], ...known]); // field 1007, two bytes
  assert.deepEqual(framesFrom(later), [{ type: 'awake' }]);
});

test('a message cut short is refused, not half read', () => {
  const whole = new Uint8Array(testWire.serverMessage({ type: 'chat', id: 5, room_id: 1, sender_id: 2, name: 'asha', content: 'hello there' }));
  assert.throws(() => framesFrom(whole.subarray(0, whole.length - 3)));
});

test('a command goes out as the server reads it and comes back the same', () => {
  const command = { type: 'dm', to: 2 ** 48 + 7, content: 'héllo', view_once: true, reply_to: 181234567890123 };
  assert.deepEqual(testWire.command(commandBytes(command)), command);
  // Empty values are not sent; an unknown key is left out.
  assert.deepEqual(testWire.command(commandBytes({ type: 'hidden', hidden: false, nope: 1 })), { type: 'hidden' });
  // An unknown command goes out with no type the server knows.
  assert.equal(testWire.command(commandBytes({ type: 'dance' })).type, '');
});
