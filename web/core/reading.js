// Drift: Easier reading, the setting in Me for people who read more easily
// with bigger text and more room (dyslexia research in
// docs/research/accessibility.md). It is a class on the page, so every
// screen follows it at once; the values are in style.css.

import { readJSON, writeJSON } from './store.js';

const EASY_READ_KEY = 'drift.easyRead';

export const readsEasily = () => readJSON(EASY_READ_KEY) === true;

// showReading puts the page in step with the setting; app.js calls it
// before the first draw, so the page never jumps.
export function showReading() {
  document.documentElement.classList.toggle('easy-read', readsEasily());
}

export function setEasyRead(on) {
  writeJSON(EASY_READ_KEY, on);
  showReading();
}
