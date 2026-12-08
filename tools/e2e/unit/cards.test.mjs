// How my own card, from a presence update, changes me (web/core/cards.js,
// meFromCard). The server shows staff whose two-step sign-in is not on yet
// as a user, so that card must not take the Desk away; once two-step is on
// the card is the truth, and a role taken away counts at once (findings
// F95 and F111).

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { meFromCard } from '../../../web/core/cards.js';

const moderator = { id: 5, kind: 'member', role: 'moderator', name: 'Mo', photo_url: '/media/5/face', email: 'mo@example.com' };

test('a role taken away counts at once once two-step is on', () => {
  assert.equal(meFromCard(moderator, { id: 5, role: 'user', name: 'Mo' }, true).role, 'user');
  assert.equal(meFromCard({ ...moderator, role: 'admin' }, { id: 5, role: 'moderator', name: 'Mo' }, true).role, 'moderator');
});

test('before two-step a card that says user may be the mask, so my role stays', () => {
  assert.equal(meFromCard(moderator, { id: 5, role: 'user', name: 'Mo' }, false).role, 'moderator');
});

test('a card that shows a staff role is never the mask', () => {
  assert.equal(meFromCard({ ...moderator, role: 'user' }, { id: 5, role: 'moderator', name: 'Mo' }, false).role, 'moderator');
});

test('the rest of the card is taken, and the photo address only while I have a photo', () => {
  const withPhoto = meFromCard(moderator, { id: 5, role: 'moderator', name: 'Mona', has_photo: true }, true);
  assert.equal(withPhoto.name, 'Mona');
  assert.equal(withPhoto.photo_url, '/media/5/face');
  assert.equal(withPhoto.email, 'mo@example.com', 'my own fields the card does not carry stay');
  assert.equal(meFromCard(moderator, { id: 5, role: 'moderator', name: 'Mo' }, true).photo_url, undefined);
  assert.equal(moderator.role, 'moderator', 'me itself is not changed');
});
