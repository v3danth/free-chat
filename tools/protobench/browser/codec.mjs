// The page's real reader (web/core/wire.js) against the JSON it replaced,
// in real browsers.
//
//   node browser/codec.mjs [--out file.json]
//
// Until 2026-12-20 a room line came as a short JSON array, several lines
// to a message split by newlines, and the people list as one JSON object
// of short arrays. Now both are protobuf read by script. This times
// both ways on the same lines and cards, in Chromium, Firefox and WebKit,
// each ending in the same objects the handlers read.
import { readFileSync, writeFileSync } from 'node:fs';
import { deflateRawSync } from 'node:zlib';
import { chromium, firefox, webkit } from '../../e2e/node_modules/playwright-core/index.mjs';
import { testWire } from '../../e2e/lib/wire.mjs';

// moduleBody is one of the page's modules as plain script.
const moduleBody = (name) => readFileSync(new URL(`../../../web/core/${name}`, import.meta.url), 'utf8')
  .replace(/^import .*$/gm, '').replace(/^export /gm, '');
// wire_reader.js has constants of the same names as proto.js, so in one
// script it gets a scope of its own.
const scoped = (name, exported) => `const ${exported} = (() => {\n${moduleBody(name)}\nreturn ${exported};\n})();`;
const reader = [
  moduleBody('wire_schema.js'), moduleBody('proto.js'), scoped('wire_reader.js', 'createReader'),
  moduleBody('cards.js'), moduleBody('lines.js'), moduleBody('wire.js'), 'globalThis.framesFrom = framesFrom;',
].join('\n');

const NAMES = ['night_owl', 'ravi', 'meera', 'quiet_storm_1998', 'a', 'पूजा', 'lonely_in_pune', 'sam'];
const WORDS = ('hey hi hello ok lol same here honestly so i was you are we they what why how when where who anyone everyone someone up late '
  + 'tonight sleep again cant dont know think want like love hate miss talk chat music movie food work home city rain cold hot '
  + 'tired bored happy sad funny weird cute nice good bad really very just maybe never always still already yes no haha omg').split(' ');
const TAGS = ['night owl', 'chai', 'music', 'cricket', 'movies', 'books', 'travel'];

// The same lines and cards on every run: a small generator with a fixed seed.
let seed = 20261220;
const random = (n) => { seed = (seed * 1103515245 + 12345) % 2147483648; return seed % n; };
const pick = (list) => list[random(list.length)];
const words = (most) => Array.from({ length: 1 + random(most) }, () => pick(WORDS)).join(' ');

const LINES = Array.from({ length: 2000 }, (_, i) => ({
  type: 'chat', id: 412345678901999 + i * 4097, room_id: 1 + (i % 7), sender_id: 41234 + i * 13,
  name: pick(NAMES), content: random(12) === 0 ? 'कोई बात करना चाहता है?' : words(random(4) === 0 ? 24 : 9),
}));
const CARDS = Array.from({ length: 1000 }, (_, i) => {
  const card = { id: 181234567890123 + i * 4099, kind: random(3) === 0 ? 'member' : 'guest', role: 'user', name: `${pick(NAMES)}_${i}`, age: 18 + random(40), online_since: 1797700000 + i };
  if (random(5) > 0) card.gender = pick(['female', 'male', 'other']);
  if (random(2) === 0) card.tags = [pick(TAGS), pick(TAGS)];
  if (random(3) === 0) card.about = words(8);
  if (random(2) === 0) { card.location = 'Pune'; card.country = 'IN'; card.city = 'Pune'; }
  return card;
});
const BATCH = 20; // lines in one message when a room is busy

// The JSON these replaced: a line as ["c", ...], a card as a short array.
const jsonLine = (l) => JSON.stringify(['c', l.id, l.room_id, l.sender_id, l.name, l.content]);
const flagsOf = (c) => (c.kind === 'member' ? 1 : 0) + (c.has_photo ? 2 : 0);
const jsonCard = (c) => [c.id, c.name, c.gender || '', c.age, c.online_since, flagsOf(c), c.tags ?? null, c.about || '', c.location || '', c.country || '', '', c.city || ''];

const textBatches = [];
const binaryBatches = [];
for (let i = 0; i < LINES.length; i += BATCH) {
  textBatches.push(LINES.slice(i, i + BATCH).map(jsonLine).join('\n'));
  binaryBatches.push(new Uint8Array(testWire.serverMessage(LINES.slice(i, i + BATCH))));
}
const peopleJSON = JSON.stringify({ type: 'people', people: CARDS.map(jsonCard) });
const peopleBinary = new Uint8Array(testWire.serverMessage({ type: 'people', people: CARDS }));

// Runs in the page. Returns nanoseconds for one line and one card, each way.
function measureInPage({ textBatches, binaryBatches, peopleJSON, peopleBinary, lines, cards }) {
  const bytesOf = (b64) => Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
  const binary = binaryBatches.map(bytesOf);
  const people = bytesOf(peopleBinary);
  const EPOCH = 1767225600000;
  // What the page did with each short array before (web/core/lines.js and
  // cards.js as they were): build the object the handlers read.
  const lineFromArray = ([, id, roomId, senderId, name, content]) => ({ type: 'chat', id, room_id: roomId, sender_id: senderId, name, content, ts: Math.floor((Math.floor(id / 4096) + EPOCH) / 1000) });
  const cardFromArray = (a) => {
    const card = { id: a[0], kind: a[5] & 1 ? 'member' : 'guest', role: 'user', name: a[1], age: a[3], tags: a[6] ?? null };
    if (a[2]) card.gender = a[2];
    if (a[4]) card.online_since = a[4];
    if (a[7]) card.about = a[7];
    if (a[8]) card.location = a[8];
    if (a[9]) card.country = a[9];
    if (a[11]) card.city = a[11];
    return card;
  };
  let check = 0;
  const ways = {
    lines: {
      json: () => { for (const message of textBatches) for (const text of message.split('\n')) check += lineFromArray(JSON.parse(text)).id; },
      protobuf: () => { for (const message of binary) for (const frame of globalThis.framesFrom(message)) check += frame.id; },
    },
    cards: {
      json: () => { for (const a of JSON.parse(peopleJSON).people) check += cardFromArray(a).id; },
      protobuf: () => { for (const card of globalThis.framesFrom(people)[0].people) check += card.id; },
    },
  };
  const counts = { lines, cards };
  // Firefox and WebKit round the clock to a millisecond, so each round
  // reads at least 200,000 things.
  const results = {};
  for (const [what, pair] of Object.entries(ways)) {
    results[what] = {};
    const repeats = Math.ceil(200000 / counts[what]);
    for (const [way, run] of Object.entries(pair)) {
      for (let i = 0; i < 30; i++) run(); // let the engine settle on its fastest code
      const times = [];
      for (let round = 0; round < 15; round++) {
        const start = performance.now();
        for (let i = 0; i < repeats; i++) run();
        times.push((performance.now() - start) * 1e6 / (repeats * counts[what]));
      }
      times.sort((a, b) => a - b);
      results[what][way] = Math.round(times[Math.floor(times.length / 2)] * 10) / 10;
    }
  }
  return { results, check };
}

const b64 = (bytes) => Buffer.from(bytes).toString('base64');
const sum = (list, size) => list.reduce((n, x) => n + size(x), 0);
const per = (total, count) => Math.round(total / count * 10) / 10;
const deflated = (bytes) => deflateRawSync(bytes, { level: 1 }).length;
const report = {
  bytesPerLine: {
    json: per(sum(textBatches, (s) => Buffer.byteLength(s)), LINES.length),
    protobuf: per(sum(binaryBatches, (b) => b.length), LINES.length),
    jsonDeflated: per(sum(textBatches, deflated), LINES.length),
    protobufDeflated: per(sum(binaryBatches, deflated), LINES.length),
  },
  bytesPerCard: {
    json: per(Buffer.byteLength(peopleJSON), CARDS.length),
    protobuf: per(peopleBinary.length, CARDS.length),
    jsonDeflated: per(deflated(peopleJSON), CARDS.length),
    protobufDeflated: per(deflated(peopleBinary), CARDS.length),
  },
  nsEach: {},
};

const input = {
  textBatches, binaryBatches: binaryBatches.map(b64), peopleJSON, peopleBinary: b64(peopleBinary), lines: LINES.length, cards: CARDS.length,
};
for (const [name, engine] of [['chromium', chromium], ['firefox', firefox], ['webkit', webkit]]) {
  const browser = await engine.launch();
  const page = await browser.newPage();
  await page.addScriptTag({ content: reader });
  report.nsEach[name] = (await page.evaluate(measureInPage, input)).results;
  await browser.close();
}

console.log(JSON.stringify(report, null, 2));
const out = process.argv.indexOf('--out');
if (out > 0) writeFileSync(process.argv[out + 1], `${JSON.stringify(report, null, 2)}\n`);
