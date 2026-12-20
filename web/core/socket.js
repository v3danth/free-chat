// Drift: the WebSocket boundary. One socket per tab, reconnecting with
// backoff while the CONN machine allows it. What each frame means is
// frames.js's business; this module only moves frames in and out.

import { api } from './api.js';
import { toast } from './dom.js';
import { conn, state } from './state.js';
import { t } from './words.js';
import { deviceQuery, whenSignalsReady } from './device.js';
import { WIRE, commandBytes, framesFrom } from './wire.js';

const RETRY_FIRST_MS = 500;
const RETRY_MAX_MS = 15000;

// A sheet waiting for the server's answer gives up after REPLY_WAIT_MS, so
// it never hangs on a socket that died without closing.
const REPLY_WAIT_MS = 10000;

// AWAKE_WAIT_MS is how long a tab coming back into view waits for the
// server's answer before it treats the socket as dead.
const AWAKE_WAIT_MS = 5000;

// handlers are the last connect's callbacks, so Try now can reconnect
// without the caller; retryTimer is the backoff waiting to fire.
let handlers = null;
let retryTimer = 0;

// replyWaits are commands whose sender waits for the server's answer. The
// server answers each command in order, so the first later frame a wait
// accepts is its answer.
const replyWaits = [];

// connect opens the socket and hands every frame to onFrame. If the server
// refuses the session itself (expired, revoked, banned), onRefused gets
// the server's reason instead of a reconnect; if it refuses the network
// (a VPN, a banned network), onRefused also hears that the login is still
// good (keepLogin).
//
// The first socket of a page load may wait a moment for the device signals
// (whenSignalsReady): a returning visitor reconnects at once, and a socket
// without the render print is checked on less (finding F129).
export function connect(onFrame, onRefused) {
  if (!state.token || !conn.send('connect')) return;
  handlers = { onFrame, onRefused };
  clearTimeout(retryTimer);
  const waiting = whenSignalsReady(DEVICE_WAIT_MS);
  if (!waiting) {
    openSocket(onFrame, onRefused);
    return;
  }
  waiting.then(() => {
    // Left while it waited (the machine is closed), or a later connect
    // already opened the socket: nothing to do. A new login while it
    // waited is not a reason to stop: a changed password hands this tab a
    // new one mid-reconnect, and stopping here left the page with no
    // socket and no retry for good (finding F184). The socket opens with
    // the login as it is now, for the session as it is now.
    if (!state.token || state.ws || !conn.is('connecting', 'reconnecting')) return;
    openSocket(handlers.onFrame, handlers.onRefused);
  });
}

// DEVICE_WAIT_MS is the longest the first socket waits for the device
// signals; they are usually ready well before.
const DEVICE_WAIT_MS = 1500;

// openSocket opens the socket connect asked for.
function openSocket(onFrame, onRefused) {
  const proto = location.protocol === 'https:' ? 'wss' : 'ws';
  // wire tells the server this page reads its format; a page from before
  // the format changed does not say so, and is told to reload.
  const ws = new WebSocket(`${proto}://${location.host}/ws?token=${encodeURIComponent(state.token)}&wire=${WIRE}${deviceQuery()}`);
  ws.binaryType = 'arraybuffer';
  state.ws = ws;
  let opened = false;

  ws.onopen = () => { opened = true; state.retry = 0; tellVisibility(); };
  // Frames that queued up for us arrive together, in one message.
  ws.onmessage = (e) => {
    let frames;
    try { frames = framesFrom(new Uint8Array(e.data)); } catch { return; }
    for (const frame of frames) {
      if (!isAnswerShown(frame)) onFrame(frame);
    }
  };
  ws.onclose = async () => {
    if (state.ws !== ws || conn.is('closed')) return;
    state.ws = null;
    stopWaitingForReplies();
    conn.send('drop');
    if (!opened) {
      // The upgrade was refused: find out whether the session is still valid.
      try { await api('GET', '/me'); } catch (ex) {
        if (ex.status === 401 || ex.status === 403) { onRefused(ex.message, { keepLogin: ex.status === 403 }); return; }
      }
    }
    if (!conn.is('retrying', 'offline')) return; // left while the check ran
    // Only the first drop gets a note; after that the offline bar says it.
    if (conn.is('retrying')) toast(t('reconnecting'), false, 'reconnecting');
    // Jitter (0.5x to 1.5x): when a busy server turns a crowd away, they must
    // not all come back in the same instant.
    const delay = Math.min(RETRY_MAX_MS, RETRY_FIRST_MS * 2 ** state.retry++) * (0.5 + Math.random());
    retryTimer = setTimeout(() => { if (conn.is('retrying', 'offline')) connect(onFrame, onRefused); }, delay);
  };
}

// tellVisibility says whether this tab is hidden. The server then writes
// to a hidden tab once a second instead of every few dozen milliseconds:
// nobody is reading it, and it costs a write per window per listener
// (internal/fanout BackgroundEvery). It is sent on every connect, since a
// new socket starts in the foreground.
function tellVisibility() {
  if (state.ws?.readyState !== WebSocket.OPEN) return;
  if (document.hidden) {
    state.ws.send(commandBytes({ type: 'hidden', hidden: true }));
    return;
  }
  // Back in view, the server answers awake. A phone that slept for hours
  // can hold a socket that died without closing: the page looks live but
  // nothing arrives. No answer means it is dead, so close it and the
  // usual reconnect (and the offline bar, if that fails) takes over.
  const ws = state.ws;
  sendForReply({ type: 'hidden', hidden: false }, (f) => f.type === 'awake', (f) => {
    if (!f && state.ws === ws) ws.close();
    return true;
  }, AWAKE_WAIT_MS);
}
document.addEventListener('visibilitychange', tellVisibility);

// An open WebSocket keeps the browser from saving the page in its
// back/forward cache, so Back would reload Drift from scratch. The socket
// closes when the page is saved (persisted) and reopens at once when it
// comes back; a real close of the tab is left alone.
addEventListener('pagehide', (e) => {
  if (e.persisted && state.ws) state.ws.close();
});
addEventListener('pageshow', (e) => {
  if (!e.persisted || !handlers) return;
  // The close may be handled just after the page is restored, so wait a
  // tick for the CONN machine to reach retrying.
  setTimeout(() => {
    if (!conn.is('retrying', 'offline')) return;
    clearTimeout(retryTimer);
    connect(handlers.onFrame, handlers.onRefused);
  });
});

// reconnectNow skips the rest of the backoff, for Try now on the offline bar.
export function reconnectNow() {
  if (handlers && conn.is('offline')) connect(handlers.onFrame, handlers.onRefused);
}

// reopenSocket drops the open socket and connects again at once, for a
// change the server applies only when a socket connects (a picked city
// decides its rooms). The old socket's close is not a drop to recover
// from, so it gets no "Reconnecting" note and no wait.
export function reopenSocket() {
  const ws = state.ws;
  if (!ws || !handlers || !conn.is('live')) return;
  ws.onclose = null;
  ws.close();
  state.ws = null;
  stopWaitingForReplies();
  conn.send('drop');
  connect(handlers.onFrame, handlers.onRefused);
}

// send returns whether the frame went out, so a composer keeps its words
// when it did not.
export function send(frame) {
  if (state.ws?.readyState !== WebSocket.OPEN) {
    toast(t('reconnecting'), true);
    return false;
  }
  if (frame.content) state.lastText = frame;
  state.ws.send(commandBytes(frame));
  return true;
}

// sendForReply sends frame and hands the server's answer to onReply: the
// first later frame isReply accepts, or null when none came (no answer in
// time, or the socket dropped). onReply returns true when it showed the
// answer itself, so the frame skips its usual handler: an error shown in
// a sheet need not also be a toast. It returns whether the frame went out.
export function sendForReply(frame, isReply, onReply, waitMs = REPLY_WAIT_MS) {
  if (!send(frame)) return false;
  const wait = { isReply, onReply, timer: 0 };
  wait.timer = setTimeout(() => {
    replyWaits.splice(replyWaits.indexOf(wait), 1);
    onReply(null);
  }, waitMs);
  replyWaits.push(wait);
  return true;
}

// isAnswerShown gives frame to the oldest wait that accepts it, and says
// whether that wait showed it.
function isAnswerShown(frame) {
  const i = replyWaits.findIndex((w) => w.isReply(frame));
  if (i < 0) return false;
  const [wait] = replyWaits.splice(i, 1);
  clearTimeout(wait.timer);
  return wait.onReply(frame) === true;
}

function stopWaitingForReplies() {
  for (const wait of replyWaits.splice(0)) {
    clearTimeout(wait.timer);
    wait.onReply(null);
  }
}

// closeSocket stops this tab's connection for good: ended keeps the close
// handler from reconnecting.
export function closeSocket() {
  clearTimeout(retryTimer);
  conn.send('end');
  stopWaitingForReplies();
  state.ws?.close();
  state.ws = null;
}
