import assert from 'node:assert/strict';
import { test } from 'node:test';
import { CALL_FLOW, callClock, callMinutes, endNote, keepsMyCall, nextCallPhase, soundChoices } from '../../../web/room/callflow.js';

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

test('the sound menu lists each kind, marks the device in use, and numbers a nameless one', () => {
  const devices = [
    { kind: 'audioinput', deviceId: 'default', label: 'Default - Built-in' },
    { kind: 'audioinput', deviceId: 'communications', label: 'Communications - Built-in' },
    { kind: 'audioinput', deviceId: 'm1', label: 'Built-in' },
    { kind: 'audioinput', deviceId: 'm2', label: '' },
    { kind: 'audiooutput', deviceId: 'default', label: 'Default - Speakers' },
    { kind: 'audiooutput', deviceId: 's1', label: 'Headset' },
    { kind: 'videoinput', deviceId: 'v1', label: 'Camera' },
  ];
  const { mics, speakers } = soundChoices(devices, { mic: 'm2', speaker: '' });
  assert.deepEqual(mics, [
    { id: 'default', label: 'Default - Built-in', on: false },
    { id: 'm1', label: 'Built-in', on: false },
    { id: 'm2', label: 'Microphone 3', on: true },
  ]);
  assert.deepEqual(speakers.map((s) => [s.id, s.on]), [['default', true], ['s1', false]], 'no speaker picked: the default');
  const gone = soundChoices(devices, { mic: 'unplugged', speaker: 's1' });
  assert.deepEqual(gone.mics.filter((m) => m.on).map((m) => m.id), ['default'], 'a microphone that is gone: the default');
  assert.deepEqual(gone.speakers.filter((s) => s.on).map((s) => s.id), ['s1']);
  assert.deepEqual(soundChoices([], { mic: '', speaker: '' }), { mics: [], speakers: [] });
});
