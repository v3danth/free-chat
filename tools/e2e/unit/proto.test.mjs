// The page's reader and writer (web/core/proto.js) against the server's
// real bytes. internal/chat/testdata/wire_frames.json is written by a Go
// test (TestWireFixtureIsCurrent) from the frames the server sends, with
// what Go's reader finds in each; the page must find the same.

import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { createCodec } from '../../../web/core/proto.js';
import { createReader } from '../../../web/core/wire_reader.js';
import { FRAMES, MESSAGES } from '../../../web/core/wire_schema.js';

const fixture = JSON.parse(readFileSync(new URL('../../../internal/chat/testdata/wire_frames.json', import.meta.url), 'utf8'));
const bytesOf = (hex) => Uint8Array.from(hex.match(/../g).map((pair) => parseInt(pair, 16)));

// No finishers: the fields as they are on the wire, which is what the
// file holds.
const raw = createCodec(MESSAGES, FRAMES);

// The page reads with functions written from the schema at build time
// (web/core/wire_reader.js); the tests and tools read with the table
// (proto.js). Both must find the same in the same bytes.
const readers = { 'the table reader': raw.decodeBatch, 'the written reader': createReader() };

for (const [name, framesFrom] of Object.entries(readers)) {
  test(`${name}: every frame the server writes reads the same in the page as in Go`, () => {
    assert.ok(fixture.length > 40, 'the fixture is short');
    for (const { hex, frame } of fixture) {
      assert.deepEqual(framesFrom(bytesOf(hex)), [frame], `${frame.type} ${hex}`);
    }
  });

  test(`${name}: the whole fixture in one message reads as every frame in order`, () => {
    const all = bytesOf(fixture.map((f) => f.hex).join(''));
    assert.deepEqual(framesFrom(all), fixture.map((f) => f.frame));
  });

  test(`${name}: every cut of every frame is refused or read, never a crash of another kind`, () => {
    for (const { hex } of fixture) {
      const whole = bytesOf(hex);
      for (let cut = 0; cut < whole.length; cut++) {
        try {
          framesFrom(whole.subarray(0, cut));
        } catch (ex) {
          assert.equal(ex.name, 'MalformedError', `${hex} cut at ${cut}: ${ex}`);
        }
      }
    }
  });

  test(`${name}: random bytes are refused or read, never a hang or another error`, () => {
    let seed = 12345;
    const next = () => { seed = (seed * 1103515245 + 12345) & 0x7fffffff; return seed; };
    for (let i = 0; i < 20000; i++) {
      const noise = Uint8Array.from({ length: 1 + (next() % 40) }, () => next() & 0xff);
      try {
        framesFrom(noise);
      } catch (ex) {
        assert.equal(ex.name, 'MalformedError', `${Buffer.from(noise).toString('hex')}: ${ex}`);
      }
    }
  });

  test(`${name}: a frame number it does not know is skipped`, () => {
    const known = bytesOf(fixture[0].hex);
    const later = Uint8Array.from([0xfa, 0x3e, 0x02, 1, 2, ...known]); // field 1007, two bytes
    assert.deepEqual(framesFrom(later), [fixture[0].frame]);
  });
}

// The page's writer leaves an empty word out, where the server writes one
// it was handed on purpose (a member's email, known to be blank). The
// page only writes commands, which have no such field.
const withoutBlankWords = (value) => JSON.parse(JSON.stringify(value, (key, v) => (v === '' ? undefined : v)));

test('a frame the page writes back reads the same again', () => {
  for (const { frame } of fixture) {
    const again = raw.decodeBatch(raw.encodeFrame(frame.type, frame));
    assert.deepEqual(withoutBlankWords(again), withoutBlankWords([frame]), frame.type);
  }
});
