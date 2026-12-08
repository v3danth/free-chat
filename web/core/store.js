// Browser storage that never throws. Private mode, a full quota and a
// browser that blocks site data turn reads into null and writes into
// no-ops, so callers need no try/catch. Where site data is blocked, even
// reading the localStorage name throws, so it is named only inside a try:
// a default parameter `store = localStorage` threw before its try and left
// a blank page (review note 28).

export function readStore(key) {
  try { return localStorage.getItem(key); } catch { return null; }
}

export function writeStore(key, value) {
  try { value == null ? localStorage.removeItem(key) : localStorage.setItem(key, value); } catch { /* storage off */ }
}

// storedKeys is every key in localStorage, or none where storage is off.
// It is a copy, so a caller may remove keys while walking it.
export function storedKeys() {
  try { return Array.from({ length: localStorage.length }, (_, i) => localStorage.key(i)); } catch { return []; }
}

export function readJSON(key) {
  try { return JSON.parse(readStore(key)); } catch { return null; }
}

export function writeJSON(key, value) {
  writeStore(key, value == null ? null : JSON.stringify(value));
}
