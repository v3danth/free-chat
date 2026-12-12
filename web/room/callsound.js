// Drift: which microphone and speaker a call uses. A small arrow beside
// the mute button opens the two lists; a tap switches inside the live
// call, and the choice is kept in this browser for the next one. Safari
// and iPhones cannot choose a speaker (no setSinkId), so there the list
// has microphones only and says why.

import { h, toast } from '../core/dom.js';
import { readStore, writeStore } from '../core/store.js';
import { t } from '../core/words.js';
import { soundChoices } from './callflow.js';

const MIC_KEY = 'drift.sound.mic';
const SPEAKER_KEY = 'drift.sound.speaker';

const canPickSpeaker = () => 'setSinkId' in HTMLMediaElement.prototype;

// isGone says whether getUserMedia failed because the device asked for
// is not there, as opposed to the person refusing the microphone.
const isGone = (ex) => ex?.name === 'OverconstrainedError' || ex?.name === 'NotFoundError';

const microphone = (audio) => navigator.mediaDevices.getUserMedia({ audio, video: false });

// openMicrophone is the microphone kept from the last call, or the
// system's own when there is none or it has been unplugged since.
export async function openMicrophone() {
  const kept = readStore(MIC_KEY);
  if (kept) {
    try {
      return await microphone({ deviceId: { exact: kept } });
    } catch (ex) {
      if (!isGone(ex)) throw ex;
      writeStore(MIC_KEY, null);
    }
  }
  return microphone(true);
}

// openMicrophoneById is one named microphone, for a switch mid-call.
export const openMicrophoneById = (id) => microphone({ deviceId: { exact: id } });

// useKeptSpeaker plays audio through the speaker kept from the last call.
// A speaker that is gone leaves the system's own, which is what plays
// when setSinkId fails.
export function useKeptSpeaker(audio) {
  const kept = readStore(SPEAKER_KEY);
  if (kept && canPickSpeaker()) audio.setSinkId(kept).catch(() => {});
}

// menu is the open list, or null. It hangs off the page, not the call
// bar: the bar is drawn again whenever the chat is, and a list inside it
// would close under the pointer.
let menu = null;

export function closeSoundMenu() {
  if (!menu) return;
  menu.el.remove();
  menu.stop.abort();
  menu = null;
  document.querySelector('.call-sound')?.setAttribute('aria-expanded', 'false');
}

function choiceList(label, items, onPick) {
  const list = h('div', { class: 'choice-list', role: 'radiogroup', 'aria-label': label });
  for (const item of items) {
    list.append(h('button', {
      class: 'choice', type: 'button', role: 'radio', 'aria-checked': String(item.on), title: item.label, 'data-device': item.id,
      onclick: async () => {
        if (!await onPick(item.id)) return;
        for (const b of list.children) b.setAttribute('aria-checked', String(b === list.querySelector(`[data-device="${CSS.escape(item.id)}"]`)));
      },
    }, h('span', {}, item.label)));
  }
  return list;
}

// toggleSoundMenu opens the lists under button, or closes them. sound is
// the call's side of it: micId() is the microphone in use, pickMic(id)
// switches it (and throws when it cannot), and audio plays the other
// side's voice.
export async function toggleSoundMenu(button, sound) {
  if (menu) {
    closeSoundMenu();
    return;
  }
  const devices = await navigator.mediaDevices.enumerateDevices().catch(() => []);
  if (menu || !button.isConnected) return; // tapped twice, or the call ended meanwhile
  const { mics, speakers } = soundChoices(devices, { mic: sound.micId(), speaker: sound.audio.sinkId || '' });

  const pickMic = async (id) => {
    try {
      await sound.pickMic(id);
      writeStore(MIC_KEY, id);
      return true;
    } catch {
      toast(t('callMicFailed'), true);
      return false;
    }
  };
  const pickSpeaker = async (id) => {
    try {
      await sound.audio.setSinkId(id);
      writeStore(SPEAKER_KEY, id);
      return true;
    } catch {
      toast(t('callSpeakerFailed'), true);
      return false;
    }
  };

  const el = h('div', { class: 'sound-menu', id: 'sound-menu', role: 'dialog', 'aria-label': t('callSound') },
    h('b', {}, t('microphone')), choiceList(t('microphone'), mics, pickMic),
    ...(canPickSpeaker() && speakers.length
      ? [h('b', {}, t('speaker')), choiceList(t('speaker'), speakers, pickSpeaker)]
      : [h('p', { class: 'fine' }, t('callSpeakerPhone'))]));
  const at = button.getBoundingClientRect();
  el.style.top = `${at.bottom + 8}px`;
  el.style.right = `${Math.max(8, innerWidth - at.right)}px`;
  document.body.append(el);

  const stop = new AbortController();
  menu = { el, stop };
  button.setAttribute('aria-expanded', 'true');
  addEventListener('pointerdown', (e) => {
    if (!el.contains(e.target) && !e.target.closest?.('.call-sound')) closeSoundMenu();
  }, { signal: stop.signal });
  addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return;
    closeSoundMenu();
    document.querySelector('.call-sound')?.focus();
  }, { signal: stop.signal });
  addEventListener('resize', closeSoundMenu, { signal: stop.signal });
  el.querySelector('[aria-checked="true"]')?.focus();
}
