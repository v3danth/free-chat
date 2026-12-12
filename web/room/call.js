// Drift: voice calls between two people who both chose to get closer.
// The browsers send the audio to each other (peer to peer); the server
// only passes the setup steps (internal/chat/voicecall.go). One call at a
// time; its phase follows CALL_FLOW and nothing else sets it.

import { dropNote, h, holdNote, icon, toast } from '../core/dom.js';
import { redrawChatsSoon } from '../core/redraw.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { t } from '../core/words.js';
import { ringtone, startRinging, stopRinging } from '../ui/sounds.js';
import { avatar } from '../ui/person.js';
import { CONNECT_MS, DROP_MS, RING_MS, callClock, callMinutes, endNote, keepsMyCall, nextCallPhase } from './callflow.js';
import { closeSoundMenu, openMicrophone, openMicrophoneById, toggleSoundMenu, useKeptSpeaker } from './callsound.js';
import { addMarker } from './convos.js';

// call is the one call in progress, or null. pc and mic are the browser's
// connection and microphone; pending holds ICE candidates that arrive
// before the other side's description is set.
let call = null;
// ticker updates the call bar's clock; one for the page, so a chat view
// rebuilt or closed leaves no interval behind.
let ticker = 0;

const step = (peerId, name, signal = '') => send({ type: 'call', to: peerId, call: name, ...(signal ? { signal } : {}) });

// canCall says whether a chat shows the call button: calls are on (hello
// sent ICE servers), the two are close, the chat is open and no call is
// going.
export function canCall(c) {
  return !!state.callIce && state.me?.calls !== false && c.phase === 'open' && c.ladder === 'close' && !c.away && !call;
}

// isInCallWith says whether the chat with peerId shows the call bar.
export function isInCallWith(peerId) {
  return call?.peer === peerId && (call.phase === 'connecting' || call.phase === 'live');
}

function move(event) {
  const next = nextCallPhase(call ? call.phase : 'idle', event);
  if (next == null) return false;
  if (call) call.phase = next;
  if (next === 'connecting') {
    clearTimeout(call.timer);
    const mine = call;
    mine.timer = setTimeout(() => { if (call === mine && mine.phase === 'connecting') tryAgainOrFail(); }, CONNECT_MS);
  }
  return true;
}

// announce tells screen readers what changed, once, from a region that
// stays on the page (the call bar's clock is not read out).
function announce(text) {
  let region = document.getElementById('call-live');
  if (!region) {
    region = h('div', { id: 'call-live', class: 'sr', 'aria-live': 'polite' });
    document.body.append(region);
  }
  region.textContent = text;
}

function connection(peerId) {
  const pc = new RTCPeerConnection({ iceServers: state.callIce });
  pc.onicecandidate = (e) => { if (e.candidate) step(peerId, 'ice', JSON.stringify(e.candidate)); };
  pc.ontrack = (e) => {
    const out = audioOut();
    out.srcObject = e.streams[0];
    out.play().catch(() => {});
  };
  pc.onconnectionstatechange = () => {
    const c = call;
    if (c?.pc !== pc) return;
    clearTimeout(c.drop);
    if (pc.connectionState === 'connected' && move('connected')) {
      clearTimeout(c.timer);
      c.started = performance.now();
      if (c.caller) step(peerId, 'connected');
      startTicker();
      announce(t('callOn'));
      redrawChatsSoon();
    } else if (pc.connectionState === 'failed') {
      tryAgainOrFail();
    } else if (pc.connectionState === 'disconnected' && c.phase === 'live') {
      c.drop = setTimeout(() => { if (call === c) endCall(null); }, DROP_MS);
    }
  };
  return pc;
}

// tryAgainOrFail gives a call that did not connect one ICE restart before
// giving up. The caller makes the new offer; the callee asks for one.
function tryAgainOrFail() {
  const c = call;
  if (c.restarted) {
    failCall();
    return;
  }
  c.restarted = true;
  clearTimeout(c.timer);
  c.timer = setTimeout(() => { if (call === c && c.phase !== 'live') failCall(); }, CONNECT_MS);
  if (c.caller) restartIce(c);
  else step(c.peer, 'retry');
}

async function restartIce(c) {
  try {
    const offer = await c.pc.createOffer({ iceRestart: true });
    await c.pc.setLocalDescription(offer);
    if (call === c) step(c.peer, 'restart', JSON.stringify(offer));
  } catch {
    if (call === c) failCall();
  }
}

// failCall ends a call that could not connect, and says so on both
// sides: 'failed' tells the other page, which shows the same words.
function failCall() {
  step(call.peer, 'failed');
  toast(t('callFailed'), true);
  finish('failed');
}

// newConnection is connection, or null with a toast when the browser
// refuses to make one: Firefox throws on a STUN or TURN address it will
// not use (a blocked port), and the call would otherwise vanish.
function newConnection(peerId) {
  try {
    return connection(peerId);
  } catch {
    toast(t('callUnsupported'), true);
    return null;
  }
}

// audioOut is the hidden player for the other side's voice, kept in the
// page across chat redraws. playsinline keeps iPhone Safari from going
// full screen.
function audioOut() {
  let el = document.getElementById('call-audio');
  if (!el) {
    el = h('audio', { id: 'call-audio', autoplay: true, playsinline: true });
    document.body.append(el);
    useKeptSpeaker(el);
  }
  return el;
}

// isStale says whether mine was ended while an await was pending, and if
// so lets go of the microphone it may have just been given.
function isStale(mine) {
  if (call === mine) return false;
  mine.mic?.getTracks().forEach((track) => track.stop());
  return true;
}

async function takeMicrophone(mine) {
  mine.mic = await openMicrophone();
  if (isStale(mine)) throw new Error('call ended');
  for (const track of mine.mic.getTracks()) mine.pc.addTrack(track, mine.mic);
  watchMicrophone(mine);
}

// useMicrophone puts fresh in c's call in place of the microphone it has:
// the same sender carries the new track, so nothing is set up again and
// the other side hears no gap longer than the switch.
async function useMicrophone(c, fresh) {
  if (call !== c) {
    fresh.getTracks().forEach((track) => track.stop());
    throw new Error('call ended');
  }
  const [track] = fresh.getAudioTracks();
  track.enabled = !c.muted;
  await c.pc.getSenders().find((s) => s.track?.kind === 'audio')?.replaceTrack(track);
  const old = c.mic;
  c.mic = fresh;
  for (const t0 of old.getTracks()) {
    t0.onended = null;
    t0.stop();
  }
  watchMicrophone(c);
}

// watchMicrophone carries the call over to the system's own microphone
// when the one in use is unplugged, and says so. A track this page stops
// itself does not fire "ended".
function watchMicrophone(c) {
  const [track] = c.mic.getAudioTracks();
  if (!track) return;
  track.onended = async () => {
    if (call !== c) return;
    try {
      const fresh = await navigator.mediaDevices.getUserMedia({ audio: true, video: false });
      await useMicrophone(c, fresh);
      toast(t('callMicGone', { name: fresh.getAudioTracks()[0]?.label || t('microphone') }));
    } catch {
      if (call === c) toast(t('callMicLost'), true);
    }
  };
}

// callSound is the call's side of the sound menu (callsound.js).
const callSound = {
  micId: () => call?.mic?.getAudioTracks()[0]?.getSettings().deviceId || '',
  pickMic: async (id) => {
    const c = call;
    if (!c?.mic) throw new Error('no call');
    await useMicrophone(c, await openMicrophoneById(id));
  },
  get audio() { return audioOut(); },
};

// startCall rings peerId: the microphone, then the offer.
export async function startCall(peerId) {
  const pc = newConnection(peerId);
  if (!pc || !move('dial')) return;
  call = { peer: peerId, phase: 'calling', caller: true, pending: [], pc, opener: document.activeElement };
  const mine = call;
  drawScreen();
  try {
    await takeMicrophone(mine);
    const offer = await mine.pc.createOffer();
    await mine.pc.setLocalDescription(offer);
    if (isStale(mine)) return;
    step(peerId, 'ring', JSON.stringify(offer));
    mine.timer = setTimeout(() => { if (call === mine && mine.phase === 'calling') endCall('noAnswer'); }, RING_MS);
  } catch {
    if (!isStale(mine)) {
      toast(t('callNoMic'), true);
      endCall(null);
    }
  }
}

// answerCall takes the ringing call. The remote audio is started inside
// this tap, which iPhone Safari needs to let it play.
async function answerCall() {
  const mine = call;
  if (!mine || !move('accept')) return;
  audioOut().play().catch(() => {});
  drawScreen();
  redrawChatsSoon();
  try {
    await takeMicrophone(mine);
    await mine.pc.setRemoteDescription(JSON.parse(mine.offer));
    await flushCandidates(mine);
    const answer = await mine.pc.createAnswer();
    await mine.pc.setLocalDescription(answer);
    if (!isStale(mine)) step(mine.peer, 'answer', JSON.stringify(answer));
  } catch {
    if (!isStale(mine)) {
      toast(t('callNoMic'), true);
      endCall(null);
    }
  }
}

async function flushCandidates(c) {
  for (const cand of c.pending.splice(0)) await c.pc.addIceCandidate(cand).catch(() => {});
}

// endCall hangs up here and tells the other side. stepName is 'decline'
// only from the Decline button; a ring that timed out sends 'end', so
// the caller reads "did not answer", not a refusal.
function endCall(note, stepName = 'end') {
  if (!call) return;
  step(call.peer, stepName);
  finish(note);
}

// finish closes the call without telling the other side: they ended it,
// they are gone, or the page already told them.
function finish(note) {
  const c = call;
  if (!c || !move('end')) return;
  call = null;
  closeSoundMenu();
  clearTimeout(c.timer);
  clearTimeout(c.drop);
  clearInterval(ticker);
  c.mic?.getTracks().forEach((track) => track.stop());
  c.pc.close();
  const chat = state.convos.get(c.peer);
  if (chat) {
    if (c.started) addMarker(chat, { call: 'done', mins: callMinutes((performance.now() - c.started) / 1000) });
    else if (note) addMarker(chat, { call: note });
  }
  closeScreen(c);
  announce(t('callEnded'));
  redrawChatsSoon();
}

// callRefused ends a call the server would not pass on (they do not take
// calls, the chat ended); the error's own words are shown as a toast.
export function callRefused(peerId) {
  if (call?.peer === peerId) finish(null);
}

// endCallWith ends any call with peerId: the chat ended, they left or
// were blocked.
export function endCallWith(peerId) {
  if (call?.peer === peerId) finish(endNote(call.phase, call.caller));
}

// A page closed or reloaded mid-call tells the other side at once, so its
// call does not hang on until the network gives up.
addEventListener('pagehide', () => { if (call) step(call.peer, 'end'); });

// takeRing answers a ring's arrival: a new call, a second ring from the
// same person (both dialled at once, or their page reloaded mid-call), or
// a busy line.
function takeRing(f) {
  if (call?.peer === f.from) {
    if (call.phase === 'calling' && keepsMyCall(state.me.id, f.from)) return; // they take mine
    finish(null); // my ring, or a call their page has lost; theirs wins
  }
  const pc = !call && state.convos.get(f.from) ? newConnection(f.from) : null;
  if (!pc || !move('ring')) {
    pc?.close();
    step(f.from, 'decline');
    noteMissedRing(f.from);
    return;
  }
  call = { peer: f.from, phase: 'ringing', caller: false, pending: [], offer: f.signal, pc, opener: document.activeElement };
  const mine = call;
  mine.timer = setTimeout(() => { if (call === mine && mine.phase === 'ringing') endCall('missed'); }, RING_MS);
  drawScreen();
}

// noteMissedRing leaves "Missed call from X" in the chat with someone
// whose ring was turned away because I was on another call. Nothing rings
// or pops up over the call I am in; the line is there when I look.
function noteMissedRing(peerId) {
  const chat = state.convos.get(peerId);
  if (!chat) return;
  addMarker(chat, { call: 'missed' });
  redrawChatsSoon();
}

// onCallFrame is one step from the other side.
export async function onCallFrame(f) {
  if (f.call === 'ring') {
    takeRing(f);
    return;
  }
  const c = call;
  if (c?.peer !== f.from) return;
  try {
    switch (f.call) {
      case 'answer':
        if (!move('answered')) return;
        drawScreen();
        redrawChatsSoon();
        await c.pc.setRemoteDescription(JSON.parse(f.signal));
        await flushCandidates(c);
        return;
      case 'ice': {
        const cand = JSON.parse(f.signal);
        if (c.pc.remoteDescription) await c.pc.addIceCandidate(cand).catch(() => {});
        else c.pending.push(cand);
        return;
      }
      case 'decline':
        finish(c.started ? null : 'declined');
        return;
      case 'retry':
        if (c.caller && !c.restarted && c.phase === 'connecting') tryAgainOrFail();
        return;
      case 'restart': {
        if (c.caller || c.phase === 'live') return;
        c.restarted = true;
        clearTimeout(c.timer);
        c.timer = setTimeout(() => { if (call === c && c.phase !== 'live') failCall(); }, CONNECT_MS);
        await c.pc.setRemoteDescription(JSON.parse(f.signal));
        const answer = await c.pc.createAnswer();
        await c.pc.setLocalDescription(answer);
        if (call === c) step(c.peer, 'reanswer', JSON.stringify(answer));
        return;
      }
      case 'reanswer':
        if (c.caller) await c.pc.setRemoteDescription(JSON.parse(f.signal));
        return;
      case 'failed':
        toast(t('callFailed'), true);
        finish('failed');
        return;
      case 'end':
        finish(c.started ? null : endNote(c.phase, c.caller));
    }
  } catch {
    if (call === c) failCall(); // an answer the browser could not use
  }
}


function startTicker() {
  clearInterval(ticker);
  ticker = setInterval(() => {
    const el = document.querySelector('.call-time');
    if (el && call?.started) el.textContent = callClock((performance.now() - call.started) / 1000);
  }, 1000);
}

// callBar sits under the header during a call, so the chat stays usable.
// It is not a live region: the clock would be read out every second.
export function callBar() {
  const live = call.phase === 'live';
  return h('div', { class: 'call-bar' },
    h('b', {}, live ? t('callOn') : t('callConnecting'), ' ',
      h('time', { class: 'call-time', 'aria-hidden': 'true' }, live ? callClock((performance.now() - call.started) / 1000) : '')),
    h('span', { class: 'call-split' },
      h('button', { class: `icon-btn bare call-mute${call.muted ? ' on' : ''}`, type: 'button', 'aria-pressed': String(!!call.muted), 'aria-label': t('callMute'), onclick: toggleMute }, icon(call.muted ? 'micOff' : 'mic', 18)),
      h('button', {
        class: 'icon-btn bare call-sound', type: 'button', 'aria-label': t('callSound'), 'aria-haspopup': 'dialog', 'aria-expanded': String(!!document.getElementById('sound-menu')),
        onclick: (e) => toggleSoundMenu(e.currentTarget, callSound),
      }, icon('down', 16))),
    h('button', { class: 'icon-btn end', type: 'button', 'aria-label': t('callHangUp'), onclick: () => endCall(null) }, icon('phoneEnd', 18)));
}

// toggleMute changes the button in place, so keyboard focus stays on it.
function toggleMute(e) {
  if (!call?.mic) return;
  call.muted = !call.muted;
  for (const track of call.mic.getAudioTracks()) track.enabled = !call.muted;
  const btn = e.currentTarget;
  btn.setAttribute('aria-pressed', String(call.muted));
  btn.classList.toggle('on', call.muted);
  btn.replaceChildren(icon(call.muted ? 'micOff' : 'mic', 18));
}

// closeScreen removes the ringing pill, stops the tune and puts focus
// back: on the call bar's hang-up once connected, or where it was before.
function closeScreen(c) {
  stopRinging();
  const screen = document.getElementById('call-screen');
  if (!screen) return;
  const hadFocus = screen.contains(document.activeElement);
  dropNote(screen);
  if (!hadFocus) return;
  if (call === c && isInCallWith(c.peer)) setTimeout(() => document.querySelector('.call-bar .end')?.focus());
  else if (c.opener?.isConnected) c.opener.focus();
}

const isTyping = () => !!document.activeElement?.closest?.('input, textarea, [contenteditable]');

// drawScreen shows the ring in the island at the top, where every note
// shows (dom.js holdNote), while a call rings either way, and removes it
// once answered (the bar takes over).
// The page under it stays usable, so it is not a modal and takes no keys
// from someone typing: it takes focus only when nothing is being written,
// and Escape refuses only from inside it.
function drawScreen() {
  if (!call || (call.phase !== 'calling' && call.phase !== 'ringing')) {
    if (call) closeScreen(call);
    return;
  }
  const old = document.getElementById('call-screen');
  if (old) dropNote(old);
  const peer = state.convos.get(call.peer)?.peer;
  if (!peer) return;
  const incoming = call.phase === 'ringing';
  const refuse = () => (incoming ? endCall(null, 'decline') : endCall(null));
  const round = (name, label, cls, onclick) => h('button', { class: `call-round ${cls}`, type: 'button', 'aria-label': label, title: label, onclick }, icon(name, 18));
  const screen = h('div', { id: 'call-screen', class: 'call-pill', role: 'dialog', 'aria-label': t(incoming ? 'callIncoming' : 'callRinging') },
    avatar(peer, 32),
    h('span', { class: 'call-pill-text' }, h('b', {}, peer.name), h('span', {}, t(incoming ? 'callVoiceOnly' : 'callRinging'))),
    h('div', { class: 'call-row' },
      round('phoneEnd', t(incoming ? 'decline' : 'cancel'), 'end', refuse),
      incoming ? round('phone', t('callAnswer'), 'go', answerCall) : null));
  screen.addEventListener('keydown', (e) => { if (e.key === 'Escape') refuse(); });
  holdNote(screen);
  // Answer first: Enter on an incoming call picks up.
  if (!isTyping()) (screen.querySelector('.call-round.go') || screen.querySelector('.call-round.end')).focus();
  startRinging(incoming ? ringtone() : 'ringback');
  announce(t(incoming ? 'callIncoming' : 'callRinging'));
}
