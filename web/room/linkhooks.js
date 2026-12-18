// Drift: the small part of direct chats every page loads. The WebRTC code
// (link.js) loads with import() only when the server says it is full and
// a chat may link (docs/design-direct-chats.md); on most visits that
// never happens. Before it loads no chat is direct, so the answers below
// need nothing from it.

import { state } from '../core/state.js';
import { mayLink } from './linkflow.js';

let loaded = null; // the link.js module, once imported
let loading = null;

// linkHooks is how link.js reaches the page without importing it: the
// frame handlers set these once. message draws a direct message as a
// server one is drawn; unsent takes back a bubble whose message never
// arrived, before it is sent again through the server; seen moves the
// Seen line.
export const linkHooks = { message: null, unsent: null, seen: null };

function linkModule() {
  loading ??= import('./link.js').then((m) => { loaded = m; return m; });
  return loading;
}

// chatMayLink says whether the chat c may leave the server now.
export function chatMayLink(c) {
  return mayLink({ directMode: state.directMode, hasIce: !!state.callIce, phase: c.phase, ladder: c.ladder, away: c.away });
}

// considerLinks starts a link for every chat that may have one. It runs
// when something that decides it changes: the mode, a reconnect, two
// people getting close.
export function considerLinks() {
  for (const c of state.convos.values()) {
    if (chatMayLink(c)) {
      linkModule().then((m) => m.startLinks());
      return;
    }
  }
}

// setDirectMode takes the server's word on whether it is full.
export function setDirectMode(on) {
  state.directMode = on;
  if (on) considerLinks();
  else loaded?.endLinks();
}

// sendDirect sends content to peerId over their link and reports whether
// it did; false means the caller sends it through the server.
export const sendDirect = (peerId, content, replyTo) => !!loaded?.sendDirect(peerId, content, replyTo);

// sendSeenDirect is sendDirect for a read mark.
export const sendSeenDirect = (peerId, id) => !!loaded?.sendSeen(peerId, id);

// onLinkFrame takes a link step from the other page. An end for a link
// this page never had needs no code loaded.
export function onLinkFrame(f) {
  if (!loaded && f.call === 'end') return;
  linkModule().then((m) => m.onLinkFrame(f));
}

export const endLinkWith = (peerId) => loaded?.endLinkWith(peerId);
export const resetLinks = () => loaded?.endLinks();
