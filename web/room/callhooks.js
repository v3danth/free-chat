// Drift: the small part of voice calls every page loads. The WebRTC code
// (call.js) loads with import() only when someone calls or rings: most
// visits never call, and it was 6% of the start-up JavaScript (uibench,
// 2026-12-11). Before it loads there is no call, so the answers below
// need nothing from it.

import { state } from '../core/state.js';
import { t } from '../core/words.js';

let loaded = null; // the call.js module, once imported
let loading = null;

// callModule loads call.js once. Frames that arrive while it loads wait
// on the same promise, so they run in the order they came.
export function callModule() {
  loading ??= import('./call.js').then((m) => { loaded = m; return m; });
  return loading;
}

// canCall says whether a chat shows the call button.
export function canCall(c) {
  if (loaded) return loaded.canCall(c);
  return !!state.callIce && state.me?.calls !== false && c.phase === 'open' && c.ladder === 'close' && !c.away;
}

// isInCallWith says whether the chat with peerId shows the call bar.
export const isInCallWith = (peerId) => !!loaded?.isInCallWith(peerId);

// callBar is only drawn during a call, so call.js is loaded by then.
export const callBar = () => loaded.callBar();

export const startCall = (peerId) => callModule().then((m) => m.startCall(peerId));
export const onCallFrame = (f) => callModule().then((m) => m.onCallFrame(f));
export const endCallWith = (peerId) => loaded?.endCallWith(peerId);
export const callRefused = (peerId) => loaded?.callRefused(peerId);

// callMarkerText is the chat line a call leaves; kept chats show it
// whether or not call.js has loaded.
export function callMarkerText(m, peerName) {
  switch (m.call) {
    case 'done': return t('callDone', { mins: m.mins });
    case 'missed': return t('callMissed', { name: peerName });
    case 'noAnswer': return t('callNoAnswer', { name: peerName });
    case 'declined': return t('callDeclined', { name: peerName });
    case 'failed': return t('callFailedLine');
  }
  return '';
}
