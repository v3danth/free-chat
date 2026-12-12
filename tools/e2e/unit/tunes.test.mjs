// The call tunes are data (web/ui/tunes.js): check the shape sounds.js
// relies on, since nothing can listen to them in a test.

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { RINGTONES, TUNES, tuneLength } from '../../../web/ui/tunes.js';

test('there are three ringtones and a ringback, each a tune', () => {
  assert.equal(RINGTONES.length, 3);
  for (const name of [...RINGTONES, 'ringback']) assert.ok(TUNES[name]?.notes.length > 0, name);
});

test('a round ends before the next one starts, with a pause between', () => {
  for (const [name, tune] of Object.entries(TUNES)) {
    assert.ok(tuneLength(tune) + 500 <= tune.every, `${name}: ${tuneLength(tune)} ms of sound in a ${tune.every} ms round`);
  }
});

test('no note is loud, and the ringback is quieter than every ringtone', () => {
  const loudest = (tune) => Math.max(...tune.notes.map((n) => n.gain));
  for (const [name, tune] of Object.entries(TUNES)) {
    for (const n of tune.notes) assert.ok(n.f >= 200 && n.f <= 2000 && n.dur > 0 && n.gain > 0 && n.gain <= 0.15, `${name}: ${JSON.stringify(n)}`);
  }
  for (const name of RINGTONES) assert.ok(loudest(TUNES.ringback) < loudest(TUNES[name]), name);
});
