// Drift: the device signals a socket carries (internal/device on the
// server). They let moderators see when a banned person comes back on the
// same browser; the server only ever stores keyed hashes of them. The
// same browser, or a strong match, bans on arrival; the rest are hints.
//
// id is random and kept in three places (local storage, IndexedDB and a
// cookie), and put back wherever it went missing, so clearing one of them
// keeps it (docs/research/fingerprinting.md, item 2). Clearing all site
// data or a private window still gives a new one. print is a hash of a
// few coarse traits; two people with the same phone model may share it,
// so it counts only as "a similar device". The render print (finding
// F129) hashes how this browser draws, plays and lists fonts; it bans only
// together with two of the print's parts.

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
// and hardware. They are coarse and stable, and read nothing more than the
// browser shows every site anyway; drawing and sound are the render print's.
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

// RENDER_TEXT is drawn to the hidden canvas: mixed scripts and symbols,
// so the font stack and the text renderer both leave their mark.
const RENDER_TEXT = 'Drift, glyphs: \u03a9\u00e9\u4e2d\u0639 \u2603 0.1+0.2';

// canvasTrait is how this browser draws a fixed picture: text in two
// colours over a shape. Graphics chip, driver, fonts and anti-aliasing
// all change the pixels.
function canvasTrait() {
  const canvas = document.createElement('canvas');
  canvas.width = 240;
  canvas.height = 60;
  const g = canvas.getContext('2d');
  if (!g) return '';
  g.textBaseline = 'top';
  g.font = '16px Arial';
  g.fillStyle = '#f60';
  g.fillRect(120, 1, 62, 20);
  g.fillStyle = '#069';
  g.fillText(RENDER_TEXT, 2, 15);
  g.fillStyle = 'rgba(102, 204, 0, 0.7)';
  g.fillText(RENDER_TEXT, 4, 17);
  g.beginPath();
  g.arc(200, 40, 18, 0, Math.PI * 2);
  g.stroke();
  return canvas.toDataURL();
}

// webglTrait is the graphics chip and driver the browser reports, and its
// limits. The context is let go at once, so it holds no GPU memory.
function webglTrait() {
  const gl = document.createElement('canvas').getContext('webgl');
  if (!gl) return '';
  const info = gl.getExtension('WEBGL_debug_renderer_info');
  const trait = [
    info ? gl.getParameter(info.UNMASKED_VENDOR_WEBGL) : '',
    info ? gl.getParameter(info.UNMASKED_RENDERER_WEBGL) : '',
    gl.getParameter(gl.MAX_TEXTURE_SIZE), gl.getParameter(gl.MAX_RENDERBUFFER_SIZE),
    String(gl.getParameter(gl.MAX_VIEWPORT_DIMS)), gl.getParameter(gl.SHADING_LANGUAGE_VERSION),
    (gl.getSupportedExtensions() || []).join(','),
  ].join('~');
  gl.getExtension('WEBGL_lose_context')?.loseContext();
  return trait;
}

// AUDIO_WAIT_MS bounds the audio trait: a browser that never finishes
// rendering gives none rather than holding up the print.
const AUDIO_WAIT_MS = 1000;

// audioTrait is how the browser's audio engine renders a short tone
// through a compressor, offline: nothing plays and no permission is asked.
async function audioTrait() {
  const Offline = window.OfflineAudioContext || window.webkitOfflineAudioContext;
  if (!Offline) return '';
  const ctx = new Offline(1, 5000, 44100);
  const tone = ctx.createOscillator();
  tone.type = 'triangle';
  tone.frequency.value = 10000;
  const squeeze = ctx.createDynamicsCompressor();
  squeeze.threshold.value = -50;
  squeeze.knee.value = 40;
  squeeze.ratio.value = 12;
  squeeze.attack.value = 0;
  squeeze.release.value = 0.25;
  tone.connect(squeeze);
  squeeze.connect(ctx.destination);
  tone.start(0);
  const timeout = new Promise((resolve) => { setTimeout(() => resolve(null), AUDIO_WAIT_MS); });
  const rendered = await Promise.race([ctx.startRendering(), timeout]);
  if (!rendered) return '';
  const samples = rendered.getChannelData(0);
  let sum = 0;
  for (let i = 4500; i < 5000; i++) sum += Math.abs(samples[i]);
  return String(sum);
}

// PROBE_FONTS are fonts that come with one system or popular app and not
// others, so which of them are installed says something about the device.
const PROBE_FONTS = [
  'Arial Black', 'Bahnschrift', 'Calibri', 'Cambria', 'Candara', 'Comic Sans MS', 'Consolas', 'Constantia',
  'Corbel', 'Franklin Gothic Medium', 'Gabriola', 'Segoe UI', 'Segoe Print', 'Leelawadee UI', 'Malgun Gothic',
  'Microsoft YaHei', 'MS Gothic', 'Yu Gothic', 'Helvetica Neue', 'Avenir', 'Avenir Next', 'Futura', 'Gill Sans',
  'Menlo', 'Monaco', 'Optima', 'PingFang SC', 'Hiragino Sans', 'Apple Color Emoji', 'SF Pro Text', 'Roboto',
  'Noto Sans', 'Noto Color Emoji', 'Ubuntu', 'DejaVu Sans', 'Liberation Sans', 'Cantarell', 'Droid Sans',
  'Source Code Pro', 'Fira Sans', 'Open Sans', 'Lato', 'Montserrat',
];

// fontTrait lists the installed PROBE_FONTS: a font is there when text in
// it measures differently from each fallback it names.
function fontTrait() {
  const g = document.createElement('canvas').getContext('2d');
  if (!g) return '';
  const fallbacks = ['monospace', 'sans-serif', 'serif'];
  const width = (font) => { g.font = `72px ${font}`; return g.measureText('mmmmmmmmmmlli10WQ').width; };
  const base = fallbacks.map(width);
  return PROBE_FONTS.filter((name) => fallbacks.some((fb, i) => width(`"${name}", ${fb}`) !== base[i])).join(',');
}

// renderTrait is the render print's input. Each part that fails, such as
// WebGL turned off, is left empty, so the rest still counts.
async function renderTrait() {
  const safe = (fn) => { try { return fn(); } catch { return ''; } };
  const audio = await audioTrait().catch(() => '');
  return [safe(canvasTrait), safe(webglTrait), audio, safe(fontTrait)].join('|');
}

let print = '';
let parts = '';
let signalsDone = !crypto.subtle; // no hashing here: nothing to wait for
let markSignalsDone = () => {};
const signalsReady = new Promise((resolve) => { markSignalsDone = resolve; });
// The hashes need a promise; they start at load and are ready long before
// the first socket (sign-up alone does a proof of work). A socket opened
// before they finish simply goes without them. The print hashes the
// traits in the order it always has, so bans already kept still match.
// The render print follows the three parts as a fourth, once ready; it
// waits a turn so the page draws first.
if (crypto.subtle) {
  const groups = traitGroups();
  const extras = partExtras();
  Promise.all([sha256(groups.flat().join('|')), ...groups.map((g, i) => sha256([...g, ...extras[i]].join('|')))])
    .then(([whole, ...each]) => { print = whole; parts = each.join('.'); })
    .then(() => new Promise((resolve) => { setTimeout(resolve, 0); }))
    .then(renderTrait)
    .then(sha256)
    .then((render) => { if (parts) parts = `${parts}.${render}`; })
    .catch(() => {})
    .finally(() => { signalsDone = true; markSignalsDone(); });
}

// whenSignalsReady resolves once the print, its parts and the render print
// are made, or after ms at most, so a socket does not go out without them
// (the server checks a browser when it arrives) yet never waits long.
export function whenSignalsReady(ms) {
  if (signalsDone) return null;
  return Promise.race([signalsReady, new Promise((resolve) => { setTimeout(resolve, ms); })]);
}

// deviceQuery is the socket URL's device part: "&device=...&print=...&parts=...",
// where parts ends with the render print once it is ready.
export function deviceQuery() {
  return `&device=${encodeURIComponent(deviceId)}&print=${print}&parts=${parts}`;
}
