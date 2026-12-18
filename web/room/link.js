// Drift: a private chat sent browser to browser while the server is full
// (docs/design-direct-chats.md). One link for each chat: its own
// RTCPeerConnection with one data channel, apart from a call's
// connection. Its state follows LINK and nothing else sets it; a message
// goes over the channel only on a finished link, and anything the other
// page did not confirm goes through the server when the link ends.

import { refuse } from '../core/machine.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { chatMayLink, linkHooks } from './linkhooks.js';
import { LINK_MS, directId, goesDirect, isDirectId, nextLinkState, offersLink } from './linkflow.js';
import { replyField } from './reply.js';

// MAX_TEXT is the longest message taken from a channel: the composer's
// own limit. The server is not there to cut a longer one.
const MAX_TEXT = 1000;

// links maps a person to { state, pc, channel, pending, timer, unacked }.
// pending holds ICE candidates that arrive before the other side's
// description is set; unacked holds what was sent and not yet confirmed.
const links = new Map();

const step = (peerId, name, signal = '') => send({ type: 'link', to: peerId, call: name, ...(signal ? { signal } : {}) });

function linkOf(peerId) {
  let l = links.get(peerId);
  if (!l) {
    l = { state: 'server', pc: null, channel: null, pending: [], timer: 0, unacked: new Map() };
    links.set(peerId, l);
  }
  return l;
}

function move(l, event) {
  const next = nextLinkState(l.state, event);
  if (next == null) {
    refuse('link', l.state, event);
    return false;
  }
  l.state = next;
  return true;
}

// endLink takes a chat back to the server. tell says so to the other
// page; resend puts what they never confirmed through the server, which
// is right unless the chat itself is over.
function endLink(peerId, { tell = false, resend = true } = {}) {
  const l = links.get(peerId);
  if (!l || l.state === 'server') return;
  move(l, l.state === 'linking' ? 'failed' : 'closed');
  clearTimeout(l.timer);
  const { pc, channel } = l;
  const unsent = [...l.unacked];
  l.pc = null;
  l.channel = null;
  l.pending = [];
  l.unacked.clear();
  channel?.close();
  pc?.close();
  if (tell) step(peerId, 'end');
  if (!resend) return;
  for (const [id, content] of unsent) {
    linkHooks.unsent?.(peerId, id);
    send({ type: 'dm', to: peerId, content });
  }
}

export const endLinkWith = (peerId) => endLink(peerId, { resend: false });

// endLinks takes every chat back to the server: the server has room
// again, or the socket came back and every chat starts clean.
export function endLinks() {
  for (const peerId of links.keys()) endLink(peerId, { tell: true });
}

function connection(peerId, l) {
  const pc = new RTCPeerConnection({ iceServers: state.callIce });
  pc.onicecandidate = (e) => { if (e.candidate) step(peerId, 'ice', JSON.stringify(e.candidate)); };
  pc.onconnectionstatechange = () => {
    // 'disconnected' ends it too: the channel would hold messages for a
    // route that may never come back, and the server is right there.
    if (l.pc === pc && ['failed', 'disconnected', 'closed'].includes(pc.connectionState)) endLink(peerId, { tell: true });
  };
  return pc;
}

function adopt(peerId, l, channel) {
  l.channel = channel;
  channel.onopen = () => {
    if (l.channel === channel && l.state === 'linking' && move(l, 'opened')) clearTimeout(l.timer);
  };
  channel.onclose = () => { if (l.channel === channel) endLink(peerId); };
  channel.onmessage = (e) => { if (l.channel === channel) receive(peerId, l, e.data); };
}

// begin moves a chat to linking with a fresh connection, or returns null
// when the browser refuses to make one (Firefox throws on a STUN address
// it will not use).
function begin(peerId) {
  const l = linkOf(peerId);
  if (!move(l, 'start')) return null;
  try {
    l.pc = connection(peerId, l);
  } catch {
    move(l, 'failed');
    return null;
  }
  l.timer = setTimeout(() => { if (l.state === 'linking') endLink(peerId, { tell: true }); }, LINK_MS);
  return l;
}

async function offer(peerId) {
  const l = begin(peerId);
  if (!l) return;
  const { pc } = l;
  try {
    adopt(peerId, l, pc.createDataChannel('chat'));
    await pc.setLocalDescription(await pc.createOffer());
    if (l.pc === pc) step(peerId, 'offer', JSON.stringify(pc.localDescription));
  } catch {
    if (l.pc === pc) endLink(peerId, { tell: true });
  }
}

async function answer(peerId, signal) {
  const c = state.convos.get(peerId);
  // An offer for a chat that may not link here (this page has not heard
  // the mode yet, or they are not close) is turned down, not ignored, so
  // the other page stops waiting.
  if (!c || !chatMayLink(c)) {
    step(peerId, 'end');
    return;
  }
  endLink(peerId); // their offer replaces a link of mine that never opened
  const l = begin(peerId);
  if (!l) {
    step(peerId, 'end');
    return;
  }
  const { pc } = l;
  pc.ondatachannel = (e) => adopt(peerId, l, e.channel);
  try {
    await pc.setRemoteDescription(JSON.parse(signal));
    await addPending(l, pc);
    await pc.setLocalDescription(await pc.createAnswer());
    if (l.pc === pc) step(peerId, 'answer', JSON.stringify(pc.localDescription));
  } catch {
    if (l.pc === pc) endLink(peerId, { tell: true });
  }
}

async function addPending(l, pc) {
  const waiting = l.pending;
  l.pending = [];
  for (const candidate of waiting) await pc.addIceCandidate(candidate).catch(() => {});
}

// startLinks offers a link for every chat that may have one and has
// none, from the side with the lower id.
export function startLinks() {
  for (const [peerId, c] of state.convos) {
    if (chatMayLink(c) && offersLink(state.me.id, peerId) && linkOf(peerId).state === 'server') offer(peerId);
  }
}

export async function onLinkFrame(f) {
  const peerId = f.from;
  if (f.call === 'offer') {
    answer(peerId, f.signal);
    return;
  }
  const l = links.get(peerId);
  if (f.call === 'end') {
    endLink(peerId);
    return;
  }
  if (!l?.pc || l.state !== 'linking') return;
  const { pc } = l;
  try {
    if (f.call === 'answer') {
      await pc.setRemoteDescription(JSON.parse(f.signal));
      await addPending(l, pc);
    } else if (f.call === 'ice') {
      const candidate = JSON.parse(f.signal);
      if (pc.remoteDescription) await pc.addIceCandidate(candidate);
      else l.pending.push(candidate);
    }
  } catch {
    if (l.pc === pc) endLink(peerId, { tell: true });
  }
}

function isUp(l) {
  return !!l && goesDirect(l.state) && l.channel?.readyState === 'open';
}

// sendDirect sends content over the link with peerId and draws my own
// bubble at once: no server echo will come. False means there is no
// finished link, and the caller sends through the server.
export function sendDirect(peerId, content, replyTo) {
  const l = links.get(peerId);
  if (!isUp(l)) return false;
  const m = { t: 'dm', id: directId(), content, ts: Date.now() / 1000, ...replyField(replyTo) };
  l.channel.send(JSON.stringify(m));
  l.unacked.set(m.id, content);
  linkHooks.message?.({ type: 'dm', id: m.id, from: state.me.id, to: peerId, content, ts: m.ts, ...replyField(replyTo) });
  return true;
}

// answeredOver is the id a message from the other page says it answers,
// if it has the shape of one: a server id or a direct id. Anything else
// is dropped, since nothing on the channel was checked by the server.
const answeredOver = (replyTo) => (isDirectId(replyTo) || (Number.isSafeInteger(replyTo) && replyTo > 0) ? replyTo : undefined);

export function sendSeen(peerId, id) {
  const l = links.get(peerId);
  if (!isUp(l)) return false;
  l.channel.send(JSON.stringify({ t: 'seen', id, ts: Date.now() / 1000 }));
  return true;
}

// receive takes one channel message from the other page. Nothing here
// was checked by the server, so the shape, the length and the id are
// checked before anything is drawn, and the time is this page's own.
function receive(peerId, l, raw) {
  let m;
  try {
    m = JSON.parse(raw);
  } catch {
    return;
  }
  if (typeof m !== 'object' || m === null || !isDirectId(m.id)) return;
  if (m.t === 'ack') {
    l.unacked.delete(m.id);
  } else if (m.t === 'seen') {
    linkHooks.seen?.({ from: peerId, message_id: m.id, ts: Date.now() / 1000 });
  } else if (m.t === 'dm' && typeof m.content === 'string') {
    const content = m.content.trim();
    if (!content || content.length > MAX_TEXT) return;
    l.channel.send(JSON.stringify({ t: 'ack', id: m.id }));
    linkHooks.message?.({ type: 'dm', id: m.id, from: peerId, to: state.me.id, content, ts: Date.now() / 1000, ...replyField(answeredOver(m.reply_to)) });
  }
}
