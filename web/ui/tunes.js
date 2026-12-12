// Drift: the tunes a call plays, as data. A tune is a few notes and how
// often they repeat; sounds.js plays them with Web Audio, so there is no
// sound file to download. Times are in milliseconds from the start of a
// round, f is the pitch in hertz.
//
//   drift     three soft rising notes, twice    the ringtone people start with
//   bell      a bright double ring              the classic telephone
//   pulse     two low beats and a lift          quiet, for shared rooms
//   ringback  a long low hum, then a pause      what the caller hears while it rings

export const RINGTONES = ['drift', 'bell', 'pulse'];

const rise = (at) => [
  { f: 659.3, at, dur: 380, gain: 0.12 },
  { f: 784, at: at + 170, dur: 380, gain: 0.12 },
  { f: 987.8, at: at + 340, dur: 620, gain: 0.11 },
];
const chime = (at) => [
  { f: 1174.7, at, dur: 420, type: 'triangle', gain: 0.1 },
  { f: 1480, at, dur: 420, type: 'triangle', gain: 0.08 },
];

export const TUNES = {
  drift: { every: 2600, buzz: [180, 120, 180], notes: [...rise(0), ...rise(1000)] },
  bell: { every: 3000, buzz: [300, 150, 300], notes: [...chime(0), ...chime(560)] },
  pulse: {
    every: 2200, buzz: [120, 200, 120],
    notes: [{ f: 392, at: 0, dur: 240, gain: 0.14 }, { f: 392, at: 340, dur: 240, gain: 0.14 }, { f: 523.3, at: 680, dur: 520, gain: 0.12 }],
  },
  // The caller's side: steady, not struck, and quiet under a voice saying hello.
  ringback: { every: 4000, notes: [{ f: 440, at: 0, dur: 1100, gain: 0.035, flat: true }, { f: 480, at: 0, dur: 1100, gain: 0.035, flat: true }] },
};

// tuneLength is how long one round of a tune sounds, for a preview.
export const tuneLength = (tune) => Math.max(...tune.notes.map((n) => n.at + n.dur));
