import assert from 'node:assert/strict';
import { test } from 'node:test';
import { CALL_FLOW, callClock, callMinutes, endNote, keepsMyCall, nextCallPhase } from '../../../web/room/callflow.js';

test('a call moves only along the designed paths', () => {
  assert.equal(nextCallPhase('idle', 'dial'), 'calling');
  assert.equal(nextCallPhase('calling', 'answered'), 'connecting');
  assert.equal(nextCallPhase('idle', 'ring'), 'ringing');
  assert.equal(nextCallPhase('ringing', 'accept'), 'connecting');
  assert.equal(nextCallPhase('connecting', 'connected'), 'live');
  for (const phase of Object.keys(CALL_FLOW)) {
    if (phase !== 'idle') assert.equal(nextCallPhase(phase, 'end'), 'idle', `${phase} can hang up`);
  }
});

test('a second ring while busy and stray answers are refused', () => {
  assert.equal(nextCallPhase('live', 'ring'), null);
  assert.equal(nextCallPhase('calling', 'ring'), null);
  assert.equal(nextCallPhase('idle', 'answered'), null);
  assert.equal(nextCallPhase('idle', 'end'), null);
  assert.equal(nextCallPhase('nowhere', 'dial'), null);
});

test('call lengths read like the design', () => {
  assert.equal(callMinutes(5), 1);
  assert.equal(callMinutes(240), 4);
  assert.equal(callMinutes(241), 5);
  assert.equal(callClock(161), '2:41');
  assert.equal(callClock(-3), '0:00');
});

test('a call that ends on its own leaves the right line', () => {
  assert.equal(endNote('calling', true), 'noAnswer');
  assert.equal(endNote('ringing', false), 'missed');
  assert.equal(endNote('connecting', true), null, 'answered, so not "did not answer"');
  assert.equal(endNote('live', false), null);
});

test('two people ringing at once agree on one call', () => {
  assert.equal(keepsMyCall(3, 9), true);
  assert.equal(keepsMyCall(9, 3), false);
});
