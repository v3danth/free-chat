// Drift: the socket's format as this page reads and writes it: protobuf
// (web/core/proto.js) with the schema in web/core/wire_schema.js, and
// the version of that format (internal/chat/protocol.go, WireVersion).
// A tab left open across a deploy keeps its old code; when the server's
// hello names a higher version, the tab loads itself again and gets the
// new code.

import { cardFromWire } from './cards.js';
import { lineFromWire, presenceFromWire } from './lines.js';
import { createCodec } from './proto.js';
import { createReader } from './wire_reader.js';
import { FRAMES, MESSAGES } from './wire_schema.js';

// WIRE is the version this code was written for.
export const WIRE = 3;

// RELOADED_KEY is in sessionStorage, one per tab: the version this tab
// last loaded itself again for.
const RELOADED_KEY = 'drift.wireReload';

// isBehind reports whether a page at version mine should load itself
// again for a server at version theirs. Once per version: if the new
// load is still behind (a cache in between served the old code), the
// page stays up, because loading again would not help and would loop.
export function isBehind(theirs, mine, reloadedFor) {
  return Number.isInteger(theirs) && theirs > mine && reloadedFor !== theirs;
}

// reloadIfBehind loads the page again when hello's version is newer than
// this code, and says whether it did. A browser that blocks storage
// cannot remember that it tried, so there the page stays up: better old
// code than a page that loads itself again for ever.
export function reloadIfBehind(theirs, win = globalThis) {
  try {
    const reloadedFor = Number(win.sessionStorage.getItem(RELOADED_KEY));
    if (!isBehind(theirs, WIRE, reloadedFor)) return false;
    win.sessionStorage.setItem(RELOADED_KEY, String(theirs));
  } catch {
    return false;
  }
  win.location.reload();
  return true;
}

// framesFrom reads one socket message from the server: every frame in
// it, in order, as the objects the handlers read.
export const framesFrom = createReader({ Chat: lineFromWire, Card: cardFromWire, Presence: presenceFromWire });

const codec = createCodec(MESSAGES, FRAMES);

// commandBytes is a command as the server reads it (internal/wire Command).
export const commandBytes = (command) => codec.encode('Command', command);
