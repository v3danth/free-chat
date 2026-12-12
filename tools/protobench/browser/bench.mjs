// Protobuf against JSON for a room line, decoded in real browsers.
//
//   node browser/bench.mjs [--out file.json]
//
// A room line reaches the page as text in a WebSocket frame, several lines
// to a frame, and the page runs JSON.parse on each (web/core/socket.js).
// With protobuf the frame would be binary and decoded by script. This
// measures both, in Chromium, Firefox and WebKit.
import { readFileSync, writeFileSync } from 'node:fs';
import { gzipSync, deflateRawSync } from 'node:zlib';
import { chromium, firefox, webkit } from '../../e2e/node_modules/playwright-core/index.mjs';

const here = new URL('.', import.meta.url);
const library = readFileSync(new URL('../node_modules/protobufjs/dist/minimal/protobuf.min.js', here), 'utf8');
const generated = readFileSync(new URL('line.pbjs.js', here), 'utf8');

const NAMES = ['night_owl', 'ravi', 'meera', 'quiet_storm_1998', 'a', 'पूजा', 'lonely_in_pune', 'sam'];
const WORDS = ('hey hi hello ok lol same here honestly so i was you are we they what why how when where who anyone everyone someone up late '
  + 'tonight sleep again cant dont know think want like love hate miss talk chat music movie food work home city rain cold hot '
  + 'tired bored happy sad funny weird cute nice good bad really very just maybe never always still already yes no haha omg '
  + 'from india pune delhi mumbai london coffee tea dinner morning night weekend friend dog cat phone game song book '
  + 'tell me about your day that is wild no way did not expect this right now back soon brb one two three').split(' ');
const HINDI = ['हाय सब लोग, कैसे हो?', 'कोई बात करना चाहता है?', 'क्या चल रहा है', 'नींद नहीं आ रही'];

// The same lines on every run: a small generator with a fixed seed.
let seed = 20261212;
const random = (n) => { seed = (seed * 1103515245 + 12345) % 2147483648; return seed % n; };

/** A chat line of 1 to 24 words; one in twelve is Hindi, a few carry quotes or an ampersand. */
function chatText() {
  if (random(12) === 0) return HINDI[random(HINDI.length)];
  const words = Array.from({ length: 1 + random(random(4) === 0 ? 24 : 9) }, () => WORDS[random(WORDS.length)]);
  if (random(15) === 0) words.push('"no way" & <3');
  return words.join(' ');
}

/** Varint bytes of a whole number below 2^53. */
function varint(n) {
  const out = [];
  while (n >= 128) { out.push((n % 128) | 128); n = Math.floor(n / 128); }
  out.push(n);
  return out;
}

function field(tag, bytes) { return [...varint(tag), ...bytes]; }

/** A room line as protobuf, the bytes Go's proto.Marshal writes. */
function protoLine(l) {
  const text = (s) => { const b = [...Buffer.from(s, 'utf8')]; return [...varint(b.length), ...b]; };
  return Uint8Array.from([
    ...field(1 << 3, varint(l.id)), ...field(2 << 3, varint(l.room)), ...field(3 << 3, varint(l.sender)),
    ...field(4 << 3 | 2, text(l.name)), ...field(5 << 3 | 2, text(l.content)),
    ...(l.filtered ? field(6 << 3, [1]) : []),
  ]);
}

/** A room line as the JSON array the server sends today. */
function jsonLine(l) {
  const fields = ['c', l.id, l.room, l.sender, l.name, l.content];
  if (l.filtered) fields.push(null, true);
  return JSON.stringify(fields);
}

const LINES = Array.from({ length: 2000 }, (_, i) => ({
  id: 412345678901999 + i * 4097, room: 1 + i % 7, sender: 41234 + i * 13,
  name: NAMES[random(NAMES.length)], content: chatText(), filtered: random(11) === 0,
}));
const BATCH = 20; // lines in one frame when a room is busy

const asJSON = LINES.map(jsonLine);
const asProto = LINES.map(protoLine);

/** Frames of BATCH messages: text joined by newlines, or each message behind its length. */
function batches() {
  const text = [], binary = [];
  for (let i = 0; i < LINES.length; i += BATCH) {
    text.push(asJSON.slice(i, i + BATCH).join('\n'));
    binary.push(Uint8Array.from(asProto.slice(i, i + BATCH).flatMap((m) => [...varint(m.length), ...m])));
  }
  return { text, binary };
}

// Runs in the page. Returns nanoseconds for one message, each way.
function measureInPage({ json, proto, textBatches, binaryBatches, batch }) {
  const arrayBatches = textBatches.map((frame) => '[' + frame.replaceAll('\n', ',') + ']');
  const protoBytes = proto.map((b64) => Uint8Array.from(atob(b64), (c) => c.charCodeAt(0)));
  const binary = binaryBatches.map((b64) => Uint8Array.from(atob(b64), (c) => c.charCodeAt(0)));
  const decoder = new TextDecoder();
  const RoomLine = globalThis.module.exports.drift.RoomLine;

  // The best a hand-written decoder can do: no library, short ASCII text
  // built without TextDecoder, whose call costs more than the text.
  function readLine(buf, pos, end) {
    const line = { id: 0, room: 0, sender: 0, name: '', content: '', filtered: false };
    while (pos < end) {
      const tag = buf[pos++];
      if ((tag & 7) === 0) {
        let value = 0, scale = 1, byte;
        do { byte = buf[pos++]; value += (byte & 127) * scale; scale *= 128; } while (byte >= 128);
        if (tag === 8) line.id = value; else if (tag === 16) line.room = value;
        else if (tag === 24) line.sender = value; else if (tag === 48) line.filtered = value !== 0;
      } else {
        let length = 0, shift = 0, byte;
        do { byte = buf[pos++]; length |= (byte & 127) << shift; shift += 7; } while (byte >= 128);
        let text = '', ascii = length < 48;
        for (let i = pos; ascii && i < pos + length; i++) ascii = buf[i] < 128;
        if (ascii) { for (let i = pos; i < pos + length; i++) text += String.fromCharCode(buf[i]); }
        else text = decoder.decode(buf.subarray(pos, pos + length));
        if (tag === 34) line.name = text; else if (tag === 42) line.content = text;
        pos += length;
      }
    }
    return line;
  }

  let check = 0;
  const ways = {
    'JSON.parse, one message': () => { for (const s of json) { const f = JSON.parse(s); check += f[1] + f[5].length; } },
    'JSON.parse, frames of 20 (today)': () => {
      for (const frame of textBatches) for (const s of frame.split('\n')) { const f = JSON.parse(s); check += f[1] + f[5].length; }
    },
    // The same frame as one JSON array: one parse, and no cutting the text up.
    'JSON.parse, one array of 20': () => {
      for (const frame of textBatches) for (const f of JSON.parse('[' + frame.replaceAll('\n', ',') + ']')) check += f[1] + f[5].length;
    },
    'JSON.parse, one array of 20, sent as an array': () => {
      for (const frame of arrayBatches) for (const f of JSON.parse(frame)) check += f[1] + f[5].length;
    },
    'protobuf by hand, one message': () => { for (const b of protoBytes) { const l = readLine(b, 0, b.length); check += l.id + l.content.length; } },
    'protobuf by hand, frames of 20': () => {
      for (const frame of binary) {
        for (let pos = 0; pos < frame.length;) {
          let length = 0, shift = 0, byte;
          do { byte = frame[pos++]; length |= (byte & 127) << shift; shift += 7; } while (byte >= 128);
          const l = readLine(frame, pos, pos + length);
          check += l.id + l.content.length;
          pos += length;
        }
      }
    },
    'protobuf.js library, one message': () => { for (const b of protoBytes) { const l = RoomLine.decode(b); check += Number(l.id) + l.content.length; } },
  };

  // Firefox and WebKit round the clock to a millisecond, so a round decodes
  // 400,000 messages to keep that under 3 ns a message.
  const REPEATS = 200, messages = json.length, results = {};
  for (const [name, run] of Object.entries(ways)) {
    for (let i = 0; i < 30; i++) run(); // let the engine settle on its fastest code
    const times = [];
    for (let round = 0; round < 15; round++) {
      const start = performance.now();
      for (let i = 0; i < REPEATS; i++) run();
      times.push((performance.now() - start) * 1e6 / (REPEATS * messages));
    }
    times.sort((a, b) => a - b);
    results[name] = Math.round(times[Math.floor(times.length / 2)] * 10) / 10;
  }
  return { results, check, batch };
}

const b64 = (bytes) => Buffer.from(bytes).toString('base64');
const { text, binary } = batches();
const input = { json: asJSON, proto: asProto.map(b64), textBatches: text, binaryBatches: binary.map(b64), batch: BATCH };

const sum = (list, size) => list.reduce((n, x) => n + size(x), 0);
const report = {
  messages: LINES.length,
  wireBytesPerMessage: {
    json: Math.round(sum(asJSON, (s) => Buffer.byteLength(s)) / LINES.length * 10) / 10,
    protobuf: Math.round(sum(asProto, (b) => b.length) / LINES.length * 10) / 10,
    jsonFramesDeflated: Math.round(sum(text, (s) => deflateRawSync(s, { level: 1 }).length) / LINES.length * 10) / 10,
    protobufFramesDeflated: Math.round(sum(binary, (b) => deflateRawSync(b, { level: 1 }).length) / LINES.length * 10) / 10,
  },
  libraryBytes: { minified: library.length + generated.length, gzip: gzipSync(library + generated).length },
  nsPerMessage: {},
};

for (const [name, engine] of [['chromium', chromium], ['firefox', firefox], ['webkit', webkit]]) {
  const browser = await engine.launch();
  const page = await browser.newPage();
  await page.addScriptTag({ content: library });
  await page.evaluate(() => { globalThis.module = { exports: {} }; globalThis.require = () => globalThis.protobuf; });
  await page.addScriptTag({ content: generated });
  report.nsPerMessage[name] = (await page.evaluate(measureInPage, input)).results;
  await browser.close();
}

console.log(JSON.stringify(report, null, 2));
const out = process.argv.indexOf('--out');
if (out > 0) writeFileSync(process.argv[out + 1], JSON.stringify(report, null, 2) + '\n');
