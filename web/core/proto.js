// Drift: protobuf, read and written by hand for the socket
// (internal/wire, docs/design/protobuf-frames.md). The schema comes from
// web/core/wire_schema.js; this file knows only how protobuf works. A
// library would be 52 KB and slower (docs/perf/protobuf-2026-12-12.md).
//
// Numbers are plain JS numbers. Ids stay below 2^53 until about 2095
// (web/core/lines.js), so a varint is read with multiplication, never
// with 32-bit shifts, which would cut an id short.

const ALWAYS = 1;
const REPEATED = 2;
const VARINT = 0;
const FIXED64 = 1;
const BYTES = 2;
const FIXED32 = 5;

// Short ASCII text is built a letter at a time: TextDecoder costs more
// to call than a name or a short line costs to read.
const SHORT_TEXT = 48;

const utf8 = new TextDecoder();
const toUtf8 = new TextEncoder();

export class MalformedError extends Error {
  name = 'MalformedError';
}

// compile turns the schema's lists into messages that find a field by
// its number at once: { name, byNum, always, finish }.
function compile(messages, finishers) {
  const compiled = {};
  for (const name of Object.keys(messages)) compiled[name] = { name, byNum: [], always: [], byName: new Map(), finish: finishers[name] || null };
  for (const [name, fields] of Object.entries(messages)) {
    const msg = compiled[name];
    for (const [num, fieldName, kind, flags, extra] of fields) {
      const field = {
        num, name: fieldName, kind,
        always: (flags & ALWAYS) !== 0,
        repeated: (flags & REPEATED) !== 0,
        msg: kind === 'm' ? compiled[extra] : null,
        words: kind === 'e' ? extra : null,
      };
      msg.byNum[num] = field;
      msg.byName.set(fieldName, field);
      if (field.always) msg.always.push(field);
    }
  }
  return compiled;
}

// createCodec makes a reader and a writer for one schema. finishers maps
// a message's name to a function that turns the decoded fields into the
// object the app uses (a room line gets its time, a card its role).
export function createCodec(messages, frames, finishers = {}) {
  const compiled = compile(messages, finishers);
  const frameByNum = [];
  for (const [num, type, name] of frames) frameByNum[num] = { type, msg: compiled[name] };

  // The bytes being read and the place in them. Module state, not
  // arguments: reading is one call at a time and never yields.
  let buf = null;
  let at = 0;

  function varint() {
    let byte = buf[at++];
    if (byte < 128) return byte;
    let value = byte & 127;
    let scale = 128;
    do {
      byte = buf[at++];
      value += (byte & 127) * scale;
      scale *= 128;
    } while (byte >= 128);
    return value;
  }

  function text(end) {
    const start = at;
    at = end;
    if (end - start <= SHORT_TEXT) {
      let out = '';
      let k = start;
      for (; k < end && buf[k] < 128; k++) out += String.fromCharCode(buf[k]);
      if (k === end) return out;
    }
    return utf8.decode(buf.subarray(start, end));
  }

  const emptyOf = (field) => {
    if (field.repeated) return [];
    switch (field.kind) {
      case 'u': case 'i': return 0;
      case 'b': return false;
      case 'm': return message(field.msg, at);
      default: return '';
    }
  };

  function skip(wireType) {
    // The length is read before it is added: "at += varint()" would add
    // it to where the length began, not to where the bytes begin.
    if (wireType === VARINT) varint();
    else if (wireType === BYTES) { const size = varint(); at += size; }
    else if (wireType === FIXED64) at += 8;
    else if (wireType === FIXED32) at += 4;
    else throw new MalformedError('unknown wire type');
  }

  function value(field, wireType) {
    if (wireType === BYTES) {
      const size = varint();
      const end = at + size;
      if (end > buf.length) throw new MalformedError('a length runs past the end');
      if (field.kind === 's') return text(end);
      if (field.kind === 'm') return message(field.msg, end);
      throw new MalformedError(`${field.name}: bytes where a number belongs`);
    }
    if (wireType !== VARINT || field.kind === 's' || field.kind === 'm') throw new MalformedError(`${field.name}: wrong wire type`);
    const n = varint();
    switch (field.kind) {
      case 'i': return n % 2 ? -(n + 1) / 2 : n / 2;
      case 'b': return n !== 0;
      case 'e': return field.words[n - 1] ?? '';
      default: return n;
    }
  }

  // packed reads a list of numbers written as one field.
  function packed(field, list) {
    const size = varint();
    const end = at + size;
    if (end > buf.length) throw new MalformedError('a length runs past the end');
    while (at < end) list.push(field.kind === 'i' ? value(field, VARINT) : varint());
  }

  // message reads the fields up to end into a new object. Fields the
  // object always has are set first, in schema order, so every object of
  // one message has the same shape.
  function message(msg, end) {
    const out = {};
    for (const field of msg.always) out[field.name] = emptyOf(field);
    while (at < end) {
      const tag = varint();
      const wireType = tag % 8;
      const field = msg.byNum[(tag - wireType) / 8];
      if (!field) { skip(wireType); continue; }
      if (!field.repeated) { out[field.name] = value(field, wireType); continue; }
      const list = out[field.name] ?? (out[field.name] = []);
      if (wireType === BYTES && (field.kind === 'u' || field.kind === 'i')) packed(field, list);
      else list.push(value(field, wireType));
    }
    if (at !== end) throw new MalformedError(`${msg.name} runs past its end`);
    return msg.finish ? msg.finish(out) : out;
  }

  // decodeBatch reads one WebSocket message: every frame in it, in
  // order, each with its type word. A frame number this schema does not
  // know is skipped, so an old page lives with a newer server.
  function decodeBatch(bytes) {
    const outer = bytes;
    const frames = [];
    let next = 0;
    while (next < outer.length) {
      buf = outer;
      at = next;
      const tag = varint();
      const wireType = tag % 8;
      if (wireType !== BYTES) { skip(wireType); next = at; continue; }
      const size = varint();
      const end = at + size;
      if (!(end <= outer.length)) throw new MalformedError('a frame runs past the end');
      const frame = frameByNum[(tag - wireType) / 8];
      if (frame) {
        const read = message(frame.msg, end);
        if (read.type === undefined) read.type = frame.type;
        frames.push(read);
      }
      next = end;
    }
    buf = null;
    return frames;
  }

  const pushVarint = (out, n) => {
    while (n >= 128) {
      out.push((n % 128) + 128);
      n = Math.floor(n / 128);
    }
    out.push(n);
  };

  function pushValue(out, field, v) {
    switch (field.kind) {
      case 'u':
        pushVarint(out, field.num * 8);
        pushVarint(out, v);
        return;
      case 'i':
        pushVarint(out, field.num * 8);
        pushVarint(out, v < 0 ? -2 * v - 1 : 2 * v);
        return;
      case 'b':
        pushVarint(out, field.num * 8);
        out.push(1);
        return;
      case 'e':
        pushVarint(out, field.num * 8);
        pushVarint(out, field.words.indexOf(v) + 1);
        return;
      case 's': {
        const bytes = toUtf8.encode(v);
        pushVarint(out, field.num * 8 + BYTES);
        pushVarint(out, bytes.length);
        for (const byte of bytes) out.push(byte);
        return;
      }
      default: {
        const inner = [];
        pushMessage(inner, field.msg, v);
        pushVarint(out, field.num * 8 + BYTES);
        pushVarint(out, inner.length);
        for (const byte of inner) out.push(byte);
      }
    }
  }

  // An empty value is not written: 0, false, '' and no value at all read
  // back the same. An enum is always written, so an unknown word arrives
  // as 0 and is refused by name.
  const isEmpty = (field, v) => v == null || (field.kind !== 'e' && (v === 0 || v === false || v === ''));

  // pushPacked writes a list of numbers as one field, as the server does
  // (wire.AppendPacked). A list that is there but empty is still written
  // unless the reader fills it in anyway: room_people tells "nobody is
  // here" (ids, empty) from "these came and went" (no ids).
  function pushPacked(out, field, numbers) {
    if (!numbers.length && field.always) return;
    const packed = [];
    for (const n of numbers) pushVarint(packed, n);
    pushVarint(out, field.num * 8 + BYTES);
    pushVarint(out, packed.length);
    for (const byte of packed) out.push(byte);
  }

  function pushMessage(out, msg, obj) {
    for (const field of msg.byName.values()) {
      const v = obj[field.name];
      if (field.repeated && field.kind === 'u') {
        if (Array.isArray(v)) pushPacked(out, field, v);
      } else if (field.repeated) {
        for (const item of v || []) pushValue(out, field, item);
      } else if (!isEmpty(field, v)) {
        pushValue(out, field, v);
      }
    }
  }

  // encode writes obj as the named message. Keys the schema lacks are
  // left out: the server never read them.
  function encode(name, obj) {
    const out = [];
    pushMessage(out, compiled[name], obj);
    return Uint8Array.from(out);
  }

  // decode reads one message that is not in a batch (a command).
  function decode(name, bytes) {
    buf = bytes;
    at = 0;
    const read = message(compiled[name], bytes.length);
    buf = null;
    return read;
  }

  // encodeFrame writes one frame as it sits in a batch: its number, its
  // length, its message. The page never sends one; the tests and the
  // benchmark build the server's side with it.
  function encodeFrame(type, obj) {
    const num = frameByNum.findIndex((frame) => frame?.type === type);
    if (num < 0) throw new TypeError(`no frame is called ${type}`);
    const inner = [];
    pushMessage(inner, frameByNum[num].msg, obj);
    const out = [];
    pushVarint(out, num * 8 + BYTES);
    pushVarint(out, inner.length);
    for (const byte of inner) out.push(byte);
    return Uint8Array.from(out);
  }

  return { decodeBatch, decode, encode, encodeFrame };
}
