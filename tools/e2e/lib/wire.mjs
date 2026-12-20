// The socket's format for the tests (internal/wire, web/core/proto.js).
// The app reads and writes protobuf; a test wants to hand the page a
// frame, or see what the page sent, as a plain object. createTestWire
// does both ways, in Node and, through pageWireScript, inside the page
// before the app starts (window.__wire).

import { readFileSync } from 'node:fs';
import { createCodec } from '../../../web/core/proto.js';
import { FRAMES, MESSAGES } from '../../../web/core/wire_schema.js';

// createTestWire makes the helpers from the app's own codec and schema.
// It must stand alone: pageWireScript runs its source text in the page.
export function createTestWire(makeCodec, messages, frames) {
  const raw = makeCodec(messages, frames);
  // A card as the handlers hold it says kind, role and has_photo; on the
  // wire the three are one number.
  const flagsOf = (c) => (c.kind === 'member' ? 1 : 0) + (c.has_photo ? 2 : 0) + (c.role === 'moderator' ? 4 : 0) + (c.role === 'admin' ? 8 : 0);
  const cardToWire = (c) => (c.flags === undefined ? { ...c, flags: flagsOf(c) } : c);
  // toWire undoes what the page's reader does to three frames, so a test
  // writes a frame as the handlers read it.
  const toWire = (f) => {
    if (f.type === 'presence') return f.event === 'leave' ? { left: f.user_id } : { card: cardToWire(f.user) };
    if (f.type === 'people') return { people: f.people.map(cardToWire) };
    if (f.type === 'hello') return { ...f, doors: (f.doors || []).map((d) => (d.card ? { ...d, card: cardToWire(d.card) } : d)) };
    return f;
  };
  const joined = (parts) => {
    const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
    let at = 0;
    for (const p of parts) {
      out.set(p, at);
      at += p.length;
    }
    return out;
  };
  const bytesOf = (data) => (data instanceof Uint8Array ? data : new Uint8Array(data));
  return {
    // serverMessage is one socket message from the server holding frames
    // (one, or a list), each written as the handlers read it.
    serverMessage: (framesToSend) => joined([].concat(framesToSend).map((f) => raw.encodeFrame(f.type, toWire(f)))).buffer,
    // types names the frames in a message from the server.
    types: (data) => (typeof data === 'string' ? [] : raw.decodeBatch(bytesOf(data)).map((f) => f.type)),
    // rewrite passes each frame of a server message to change, which may
    // alter it, and returns the message again.
    rewrite: (data, change) => joined(raw.decodeBatch(bytesOf(data)).map((f) => {
      change(f);
      return raw.encodeFrame(f.type, f);
    })).buffer,
    // command is what the page sent, as an object.
    command: (data) => raw.decode('Command', bytesOf(data)),
    // commandBytes is a command as the page sends it.
    commandBytes: (command) => raw.encode('Command', command),
  };
}

export const testWire = createTestWire(createCodec, MESSAGES, FRAMES);

// moduleBody is one of the app's modules as plain script: its imports
// and the word "export" taken off.
const moduleBody = (name) => readFileSync(new URL(`../../../web/core/${name}`, import.meta.url), 'utf8')
  .replace(/^import .*$/gm, '')
  .replace(/^export /gm, '');

// pageWireScript sets window.__wire in a page, from the same codec and
// schema the app loads. Add it as an init script before any script that
// uses window.__wire.
export const pageWireScript = `(() => {
${moduleBody('wire_schema.js')}
${moduleBody('proto.js')}
window.__wire = (${createTestWire.toString()})(createCodec, MESSAGES, FRAMES);
})();`;
