// Drift: the voice call as a state machine, pure data so the unit tests
// can walk it. The page (call.js) sends events; it never sets the phase.
//
//   idle --dial--> calling --answered--> connecting --connected--> live
//   idle --ring--> ringing --accept---> connecting
//   any  --end---> idle   (hang up, decline, no answer, failed, they left)

export const CALL_FLOW = {
  idle: { dial: 'calling', ring: 'ringing' },
  calling: { answered: 'connecting', end: 'idle' },
  ringing: { accept: 'connecting', end: 'idle' },
  connecting: { connected: 'live', end: 'idle' },
  live: { end: 'idle' },
};

// nextCallPhase is where event moves a call in phase, or null when the
// move is not designed (a second ring while busy, an answer nobody asked
// for), which the page refuses.
export function nextCallPhase(phase, event) {
  return CALL_FLOW[phase]?.[event] ?? null;
}

// RING_MS is how long a call rings before it counts as missed.
export const RING_MS = 30000;

// CONNECT_MS is how long an answered call may take to connect. ICE can
// sit in 'checking' with no candidates and never report 'failed'.
export const CONNECT_MS = 20000;

// DROP_MS is how long a live call may stay 'disconnected' (the other page
// reloaded, or the network dropped) before it is ended.
export const DROP_MS = 10000;

// endNote is the chat line a call that ends without a hang-up leaves, by
// how far it got: none once answered (it was neither missed nor ignored).
export function endNote(phase, caller) {
  if (phase === 'calling') return caller ? 'noAnswer' : null;
  if (phase === 'ringing') return 'missed';
  return null;
}

// keepsMyCall says whether my call survives when two close people ring
// each other at the same moment: the lower id keeps calling, the other
// takes the ring, so both pages agree without asking the server.
export function keepsMyCall(myId, theirId) {
  return myId < theirId;
}

// callMinutes is the length a finished call shows in the chat, rounded up
// so a short call never reads "0 min".
export function callMinutes(seconds) {
  return Math.max(1, Math.ceil(seconds / 60));
}

// callClock is the running time on the call bar, m:ss.
export function callClock(seconds) {
  const s = Math.max(0, Math.floor(seconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}
