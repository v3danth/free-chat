// Drift: the device signals a socket carries (internal/device on the
// server). They let moderators see when a banned person comes back on the
// same browser; the server only ever stores keyed hashes of them, and
// they never ban anyone by themselves.
//
// id is random and kept in three places (local storage, IndexedDB and a
// cookie), and put back wherever it went missing, so clearing one of them
// keeps it (docs/research/fingerprinting.md, item 2). Clearing all site
// data or a private window still gives a new one. print is a hash of a
// few coarse traits; two people with the same phone model may share it,
// so it counts only as "a similar device".

import { DEVICE_KEY } from './keys.js';
import { readStore, writeStore } from './store.js';

// DEVICE_COOKIE_DAYS is the longest a cookie may last in Chrome (400 days).
const DEVICE_COOKIE_DAYS = 400;
const DEVICE_DB = 'drift-device';
const isDeviceId = (v) => typeof v === 'string' && /^[0-9a-f-]{36}$/.test(v);

// cookieId is the id kept in the cookie, or ''.
function cookieId() {
  const m = document.cookie.match(new RegExp(`(?:^|; )${DEVICE_KEY}=([^;]*)`));
  return m && isDeviceId(m[1]) ? m[1] : '';
}

function writeCookieId(id) {
  const secure = location.protocol === 'https:' ? '; Secure' : '';
  document.cookie = `${DEVICE_KEY}=${id}; Max-Age=${DEVICE_COOKIE_DAYS * 86400}; Path=/; SameSite=Strict${secure}`;
}

// deviceStore runs fn on the id store in IndexedDB, and gives its result,
// or '' where IndexedDB is missing or refuses (some private windows).
function deviceStore(mode, fn) {
  return new Promise((resolve) => {
    let open;
    try { open = indexedDB.open(DEVICE_DB, 1); } catch { resolve(''); return; }
    open.onupgradeneeded = () => open.result.createObjectStore('id');
    open.onerror = () => resolve('');
    open.onsuccess = () => {
      const db = open.result;
      const req = fn(db.transaction('id', mode).objectStore('id'));
      req.onsuccess = () => { db.close(); resolve(req.result || ''); };
      req.onerror = () => { db.close(); resolve(''); };
    };
  });
}

// keptId is the id found in any of the three places, the stored one
// first, or fresh where none holds it, written back to all three.
async function keptId(fresh) {
  const stored = readStore(DEVICE_KEY);
  const id = [stored, cookieId(), await deviceStore('readonly', (s) => s.get('id'))].find(isDeviceId) || fresh;
  if (id) {
    if (stored !== id) writeStore(DEVICE_KEY, id);
    writeCookieId(id);
    await deviceStore('readwrite', (s) => s.put(id, 'id'));
  }
  return id;
}

// deviceId is known at once from local storage or the cookie; a new
// browser gets a new one, '' where it cannot make one (randomUUID needs
// https or localhost). IndexedDB answers later, so an id found only there
// replaces it, long before the first socket in practice.
let deviceId = [readStore(DEVICE_KEY), cookieId()].find(isDeviceId) || crypto.randomUUID?.() || '';
keptId(deviceId).then((id) => { deviceId = id; }).catch(() => {});

// traitGroups are the print's traits in its three parts: screen, locale
// and hardware. They are coarse and stable: no canvas or audio tricks,
// nothing that reads more than the browser shows every site anyway.
// Screen sides are sorted, so turning a phone does not change them. The
// pixel ratio is left out: page zoom changes it in Chrome and Firefox, so
// a zoomed page looked like another device (finding F120). Each part is
// sent alone too, so one changed setting still leaves two parts that
// match, a hint for a moderator (finding F122).
function traitGroups() {
  const sides = [screen.width, screen.height].sort((a, b) => a - b);
  return [
    [sides.join('x'), screen.colorDepth],
    [Intl.DateTimeFormat().resolvedOptions().timeZone, (navigator.languages || [navigator.language]).join(',')],
    [navigator.hardwareConcurrency || 0, navigator.deviceMemory || 0,
      navigator.userAgentData?.platform || navigator.platform || '', navigator.maxTouchPoints || 0],
  ];
}

const hex = (buf) => [...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, '0')).join('');
const sha256 = (text) => crypto.subtle.digest('SHA-256', new TextEncoder().encode(text)).then(hex);

// partExtras are more cheap, stable traits, one list per part, that go
// into the parts only (finding F124): the space the taskbar or dock
// leaves, the calendar and number system, and how the engine rounds
// maths. The print keeps its traits as they were, so its matches stay.
function partExtras() {
  const intl = Intl.DateTimeFormat().resolvedOptions();
  return [
    [screen.availWidth, screen.availHeight].sort((a, b) => a - b),
    [intl.calendar, intl.numberingSystem],
    [Math.tan(-1e300), Math.sinh(1), Math.expm1(1), Math.cbrt(100), Math.log1p(10)],
  ];
}

let print = '';
let parts = '';
// The hashes need a promise; they start at load and are ready long before
// the first socket (sign-up alone does a proof of work). A socket opened
// before they finish simply goes without them. The print hashes the
// traits in the order it always has, so bans already kept still match.
if (crypto.subtle) {
  const groups = traitGroups();
  const extras = partExtras();
  Promise.all([sha256(groups.flat().join('|')), ...groups.map((g, i) => sha256([...g, ...extras[i]].join('|')))])
    .then(([whole, ...each]) => { print = whole; parts = each.join('.'); })
    .catch(() => {});
}

// deviceQuery is the socket URL's device part: "&device=...&print=...&parts=...".
export function deviceQuery() {
  return `&device=${encodeURIComponent(deviceId)}&print=${print}&parts=${parts}`;
}
