// Drift helpers for tests: making people through the real API, putting
// them in the room, and the moves a test repeats (knock, reply, open a
// chat). Selectors live here, so a markup change is fixed in one place.

import { createHash, randomBytes, randomInt } from 'node:crypto';
import { assert, seen, toastSeen, until } from './check.mjs';
import { photoFile } from './images.mjs';
import { NAME_HOLD_AFTER_MS } from './server.mjs';
import { WIRE, commandBytes, framesFrom } from '../../../web/core/wire.js';

// solveProof finds the sign-up proof of work the way web/pow-worker.js
// does: SHA-256(challenge + ":" + nonce) starting with difficulty zero bits.
export function solveProof({ challenge, difficulty }) {
  if (!challenge) return null;
  const fullBytes = difficulty >> 3;
  const mask = 0xff << (8 - (difficulty & 7)) & 0xff;
  for (let nonce = 0; ; nonce++) {
    const sum = createHash('sha256').update(`${challenge}:${nonce}`).digest();
    let ok = true;
    for (let i = 0; i < fullBytes && ok; i++) ok = sum[i] === 0;
    if (ok && mask) ok = (sum[fullBytes] & mask) === 0;
    if (ok) return { challenge, nonce: String(nonce) };
  }
}

// apiFor calls the server as someone at ip, with their token once they
// have one. It never throws on a refusal: it returns { status, data }.
export function apiFor(base, ip, token = null) {
  return async (method, path, body) => {
    const headers = { 'X-Forwarded-For': ip };
    if (token) headers.Authorization = `Bearer ${token}`;
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    const res = await fetch(base + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
    const text = await res.text();
    let data;
    try { data = text ? JSON.parse(text) : null; } catch { data = text; }
    return { status: res.status, data };
  };
}

// RUN marks this run's room lines: the room keeps its last lines across
// server restarts, so a fixed text could match a line from an older run.
// Consonants only: a marker of hex digits once came out as "993719", and
// after a name ending in digits the server rightly hid both as a phone
// number. Without vowels it cannot spell an app name or a number word.
export const RUN = Array.from(randomBytes(6), (b) => 'bcdfghjkmnpqrstvwxz'[b % 19]).join('');
export const said = (text) => `${text} ${RUN}`;

// uniqueName is a name nobody else in the shared database has: member
// names are kept for good. The random part is digits only: hex letters
// once spelled "fb", which the name filter rightly refuses as an app name.
// Eight digits, not nine: nine or more read as a phone number, also refused.
export const uniqueName = (prefix) => `${prefix}_${randomInt(1e8).toString().padStart(8, '0')}`;

const card = (over) => ({ gender: 'female', age: 25, tags: [], about: '', location: '', ...over });

async function entryProof(api) {
  const { data } = await api('GET', '/auth/challenge');
  return solveProof(data) || {};
}

// guestProof solves a sign-up proof for ip ahead of time, for a test that
// must sign up within a few seconds of something else happening.
export const guestProof = (base, ip) => entryProof(apiFor(base, ip));

// tryGuestSignUp sends POST /auth/guest from ip and returns the answer as
// { status, data } without judging it, for tests that expect a refusal.
// proof is one from guestProof; without it, one is solved first.
export async function tryGuestSignUp(base, ip, over, proof) {
  const api = apiFor(base, ip);
  const body = { ...card(over), accept_terms: true, website: '', proof: proof ?? await entryProof(api) };
  return api('POST', '/auth/guest', body);
}

// signUpGuest makes a guest card through POST /auth/guest.
export async function signUpGuest(base, ip, over) {
  const res = await tryGuestSignUp(base, ip, over);
  assert(res.status === 201, `guest sign-up for ${over.name} got ${res.status} ${JSON.stringify(res.data)}`);
  return res.data;
}

// signUpMember registers a member and signs them in.
export async function signUpMember(base, ip, over) {
  const api = apiFor(base, ip);
  const email = `${over.name}@e2e.example.test`;
  const password = `pw-${randomBytes(6).toString('hex')}`;
  const reg = await api('POST', '/auth/register', { ...card(over), accept_terms: true, website: '', proof: await entryProof(api), email, password });
  assert(reg.status === 201, `register ${over.name} got ${reg.status} ${JSON.stringify(reg.data)}`);
  const login = await api('POST', '/auth/login', { email, password, accept_terms: true });
  assert(login.status === 200, `login ${over.name} got ${login.status} ${JSON.stringify(login.data)}`);
  return { ...login.data, email, password };
}

// helloCount is how many hello frames this page got; the room is live
// after each one.
export const helloCount = (page) => page.evaluate(() => window.__e2e?.hellos || 0);

export async function waitLive(page, after = 0) {
  await until(async () => (await helloCount(page)) > after, 'the server\'s hello');
  await seen(page, '#stage');
}

// stayForNameHold waits until page's visit, counted from its last hello,
// has lasted NAME_HOLD_AFTER. A drop after that holds the name, so a test
// that a name waits for its owner, or that Leave or a kick frees it, means
// what it says.
export async function stayForNameHold(page) {
  await page.waitForFunction((ms) => Date.now() - window.__e2e.helloAt > ms, NAME_HOLD_AFTER_MS, { polling: 50 });
}

// enterWithToken resumes a saved login, the way a returning visitor does:
// the token is in localStorage when the page boots.
export async function enterWithToken(page, token) {
  await page.goto('/robots.txt');
  await page.evaluate((tok) => localStorage.setItem('drift.token', tok), token);
  await page.goto('/');
  await waitLive(page);
}

// enterForm is the enter screen's one card, with its Guest, Sign in and
// Create account tabs.
const enterForm = 'form.make-card';

export async function openEnterTab(page, mode) {
  await page.click(`${enterForm} .enter-tabs [data-mode=${mode}]`);
  await seen(page, `${enterForm}[data-mode=${mode}]`);
}

// signIn sends Sign in on the enter screen without reloading the page, so
// whatever the last session left in it is still there. It does not wait
// for the room: a wrong password stays on the card.
export async function signIn(page, email, password) {
  await openEnterTab(page, 'signin');
  await page.fill(`${enterForm} input[name=email]`, email);
  await page.fill(`${enterForm} input[name=password]`, password);
  await page.click(`${enterForm} button[type=submit]`);
}

// deliverFrame hands the page a server frame on its live socket, for
// frames only a staff action sends (kick, ban, report actioned).
export const deliverFrame = (page, frame) => page.evaluate((f) => {
  const ws = window.__e2e.sockets.at(-1);
  ws.onmessage(new MessageEvent('message', { data: window.__wire.serverMessage(f) }));
}, frame);

// sendRaw sends a frame on the page's socket, for commands no screen sends.
export const sendRaw = (page, frame) => page.evaluate((f) => window.__e2e.sockets.at(-1).send(window.__wire.commandBytes(f)), frame);

// dropSocket closes the page's socket from the page side, as a network
// drop would.
export const dropSocket = (page) => page.evaluate(() => window.__e2e.sockets.at(-1).close());

// fakeSocketDown makes the page's socket look like it is closing, so the
// next send meets a connection that is down, without the reconnect a real
// drop starts.
export const fakeSocketDown = (page) => page.evaluate(() => {
  const ws = window.__e2e.sockets.at(-1);
  Object.defineProperty(ws, 'readyState', { get: () => WebSocket.CLOSING });
});

// sayInRoom sends a room line from the Lounge and waits for the server to
// echo it.
export async function sayInRoom(page, text) {
  await showSide(page, 'Lounge');
  await page.fill('#room-input', text);
  await page.press('#room-input', 'Enter');
  return seen(page, '#feed .line .text', { text });
}

// lineId is the server id of the room line with this text.
export const lineId = (page, text) => page.locator('#feed .line', { hasText: text }).last().getAttribute('data-id');

// countChimes runs in the page. The mention chime is Web Audio, which a
// test cannot hear, so it counts the buzz played with it instead
// (web/ui/sounds.js fire): same call, same settings, and no other sound
// buzzes 20-40-20.
function countChimes() {
  window.__chimes = 0;
  Object.defineProperty(navigator, 'vibrate', {
    configurable: true,
    value: (pattern) => {
      if (String(pattern) === '20,40,20') window.__chimes += 1;
      return true;
    },
  });
}

// listenForChimes counts the mention chimes page plays from now on, across
// reloads too, so a room's history can be checked to stay quiet.
export async function listenForChimes(page) {
  await page.addInitScript(countChimes);
  await page.evaluate(countChimes);
}

// chimeCount is how many mention chimes page played since it last loaded.
export const chimeCount = (page) => page.evaluate(() => window.__chimes);

// showSide shows the Tonight, Lounge or Chats tab: in the top bar on a
// wide screen, along the bottom on a phone.
export async function showSide(page, label) {
  await page.locator('.main-tabs .tab:visible', { hasText: label }).click();
}

// cardOf is someone's card on Tonight.
export async function cardOf(page, userId) {
  await showSide(page, 'Tonight');
  return seen(page, `.pcard[data-person="${userId}"]`);
}

// openProfile opens someone's profile from Tonight. Their card opens it,
// unless I am already talking to them: then the card opens the chat, and
// the chat's header opens the profile.
export async function openProfile(page, userId) {
  await cardOf(page, userId);
  await page.click(`[data-key="card-${userId}"]`);
  const profile = `dialog[open] #person-sheet[data-person="${userId}"]`;
  const header = `.convo[data-peer="${userId}"] .who-btn`;
  const reached = await seen(page, `${profile}, ${header}`);
  if (await reached.evaluate((el) => el.matches('.who-btn'))) await page.click(header);
  return seen(page, profile);
}

// openChatWith opens the chat with someone from their card: the card
// opens their profile, and Knock there opens the chat. The card of someone
// I am already talking to opens the chat itself.
export async function openChatWith(page, userId) {
  await cardOf(page, userId);
  await page.click(`[data-key="card-${userId}"]`);
  const knock = `dialog[open] [data-key="sheet-knock-${userId}"]`;
  const reached = await seen(page, `${knock}, .convo[data-peer="${userId}"]`);
  if (await reached.evaluate((el) => el.matches('button'))) await page.click(knock);
  return seen(page, `.convo[data-peer="${userId}"]`);
}

// writeInChat sends text in the open chat.
export async function writeInChat(page, text) {
  await page.fill('#dm-input', text);
  await page.press('#dm-input', 'Enter');
}

// phaseOf is the chat's phase as drawn (the CHAT machine's state).
export const phaseOf = (page, userId) => page.locator(`.convo[data-peer="${userId}"]`).getAttribute('data-phase');

export const waitPhase = (page, userId, phase) => seen(page, `.convo[data-peer="${userId}"][data-phase="${phase}"]`);

// knock opens a chat with them from a's card and sends the knock.
export async function knock(page, userId, text) {
  await openChatWith(page, userId);
  await writeInChat(page, text);
  await waitPhase(page, userId, 'outgoing');
}

// openChatFromList opens a chat from the Chats list.
export async function openChatFromList(page, userId) {
  await showSide(page, 'Chats');
  await page.click(`.convo-item[data-peer="${userId}"]`);
  return seen(page, `.convo[data-peer="${userId}"]`);
}

// openDoor has a knock on b and b reply, so both sides end with an open chat.
export async function openDoor(a, b, aUser, bUser) {
  await knock(a.page, bUser.id, `hello from ${aUser.name}`);
  await seen(b.page, '#toasts .toast', { text: `${aUser.name} knocked` });
  await b.page.locator('#toasts .toast', { hasText: aUser.name }).locator('.toast-act', { hasText: 'See' }).click();
  await waitPhase(b.page, aUser.id, 'incoming');
  await writeInChat(b.page, `hi ${aUser.name}`);
  await waitPhase(b.page, aUser.id, 'open');
  await waitPhase(a.page, bUser.id, 'open');
}

// getCloser presses Get closer on both sides of an open chat.
export async function getCloser(a, b, aUser, bUser) {
  await a.page.locator(`.convo[data-peer="${bUser.id}"] .closer-bar button`, { hasText: 'Get closer' }).click();
  await seen(a.page, '.closer-bar', { text: `Waiting for ${bUser.name}` });
  await b.page.locator(`.convo[data-peer="${aUser.id}"] .closer-bar button`, { hasText: 'Get closer' }).click();
  for (const page of [a.page, b.page]) await seen(page, '.closer-bar', { text: 'You are close' });
}

// sheetItem is the item labelled label in the open action sheet.
export const sheetItem = (page, label) => page.locator('dialog[open] .sheet-item', { hasText: label });

// openLeave opens the Leave sheet of the chat on screen.
export async function openLeave(page) {
  await page.locator('.convo-head button', { hasText: 'Leave' }).click();
  await seen(page, 'dialog[open] .leave-sheet');
}

// dialogOpen is the open dialog (sheets are dialogs too).
export const dialogOpen = (page, text) => seen(page, 'dialog[open]', text == null ? {} : { text });

// formErrorSeen waits until the island says text as a refusal, and checks
// it is drawn as one: black on white with the ! mark, so it never rests
// on colour alone. Every form's refusal shows there and in no box of its
// own (owner, 2026-12-12). With exact, the note must say text and nothing
// else, capital letter and full stop included: the server's reasons come
// lower-case with no full stop (finding F85).
export async function formErrorSeen(page, text, { exact = false } = {}) {
  const note = await seen(page, '#toasts .toast.bad', { text: exact ? withoutFullStop(text) : text });
  const look = await note.evaluate((el) => ({
    colours: `${getComputedStyle(el).backgroundColor} ${getComputedStyle(el).color}`,
    mark: getComputedStyle(el, '::before').content,
    said: el.textContent,
    inBar: el.getBoundingClientRect().bottom <= (document.querySelector('.topbar')?.getBoundingClientRect().bottom ?? Infinity),
  }));
  assert(look.colours === 'rgb(255, 255, 255) rgb(0, 0, 0)' && look.mark === '"!"', `the error "${text}" is drawn ${look.colours} with the mark ${look.mark}; want black on white with "!"`);
  assert(!exact || look.said === text, `the note says "${look.said}"; want "${text}"`);
  return note;
}

// exactToastSeen waits for the toast with text's words, then checks it
// says text exactly. toastSeen ignores case, and a server reason toasted
// as it came is lower-case with no full stop (finding F85).
export async function exactToastSeen(page, text) {
  const toast = await toastSeen(page, withoutFullStop(text));
  const said = await toast.textContent();
  assert(said === text, `the toast says "${said}"; want "${text}"`);
  return toast;
}

// withoutFullStop is text to wait for, so the wait also finds the words
// shown without their full stop, and the exact check says what was shown.
const withoutFullStop = (text) => text.replace(/\.$/, '');

// createBot is a guest with a socket and no browser: a cheap other person
// for a test that needs someone to knock, or to be knocked on. It keeps
// every frame it gets, read as the page reads them (short frames opened).
export async function createBot(base, ip, name) {
  const made = await signUpGuest(base, ip, { name, gender: 'male', age: 30 });
  const frames = [];
  const hellos = () => frames.filter((f) => f.type === 'hello').length;
  // connect opens a socket with the bot's login and waits for its hello.
  const connect = async () => {
    const before = hellos();
    const socket = new WebSocket(`${base.replace(/^http/, 'ws')}/ws?token=${encodeURIComponent(made.token)}&wire=${WIRE}`);
    socket.binaryType = 'arraybuffer';
    socket.addEventListener('message', (e) => {
      if (typeof e.data === 'string') return;
      frames.push(...framesFrom(new Uint8Array(e.data)));
    });
    await until(() => hellos() > before, `${name}'s hello`);
    return socket;
  };
  let ws = await connect();
  return {
    user: made.user,
    token: made.token,
    name,
    frames,
    send: (frame) => ws.send(commandBytes(frame)),
    // waitFrame resolves with the first frame of type that matches.
    waitFrame: (type, match = () => true) => until(() => frames.find((f) => f.type === type && match(f)), `a ${type} frame for ${name}`),
    close: () => ws.close(),
    // rejoin comes back after close with the same login, as a phone does
    // once its connection returns.
    rejoin: async () => { ws = await connect(); },
  };
}

// viewerPoint finds where to click in the open photo viewer. 'beside' is a
// spot inside the viewer that is not the photo or a button (the gap below
// or beside it); 'backdrop' is the dark screen around it; 'photo' is the
// middle of the photo.
export function viewerPoint(page, where) {
  return page.evaluate((spot) => {
    const d = document.querySelector('dialog.lightbox[open]');
    const photo = d.querySelector('.viewer-stage') || d.querySelector('.viewer-photo');
    const r = d.getBoundingClientRect();
    if (spot === 'photo') {
      const p = photo.getBoundingClientRect();
      return { x: p.x + p.width / 2, y: p.y + p.height / 2 };
    }
    if (spot === 'backdrop') {
      const x = r.x > 20 ? 6 : innerWidth - 6;
      return { x, y: 6 };
    }
    const empty = new Set([d, d.querySelector('.viewer'), d.querySelector('.viewer-foot')]);
    for (let y = r.y + 2; y < r.bottom; y += 4) {
      for (let x = r.x + 2; x < r.right; x += 4) {
        if (empty.has(document.elementFromPoint(x, y)) && !photo.contains(document.elementFromPoint(x, y))) return { x, y };
      }
    }
    return null;
  }, where);
}

// clickBesidePhoto clicks an empty spot beside the open photo, which
// closes the viewer.
export async function clickBesidePhoto(page) {
  const beside = await viewerPoint(page, 'beside');
  assert(beside, 'no empty spot beside the photo to click');
  await page.mouse.click(beside.x, beside.y);
}

// pressOnPhoto puts the mouse down in the middle of the open photo. Held
// down, the photo shows; let go, it hides again.
export async function pressOnPhoto(page) {
  const mid = await viewerPoint(page, 'photo');
  await page.mouse.move(mid.x, mid.y);
  await page.mouse.down();
}

// pressScreenshotKeys presses Command and Shift, how the macOS screenshot
// shortcuts start, which the photo viewer treats as a capture.
export async function pressScreenshotKeys(page) {
  await page.keyboard.down('Meta');
  await page.keyboard.down('Shift');
  await page.keyboard.up('Shift');
  await page.keyboard.up('Meta');
}

// givePhoto sets a member's profile photo through the API and returns the
// photo's media id.
export async function givePhoto(base, p, seed) {
  const up = await uploadAs(base, p, photoFile(seed));
  const res = await p.api('PATCH', '/me', { photo_id: up.id });
  assert(res.status === 200 && res.data.has_photo, `setting a photo got ${res.status}`);
  return up.id;
}

// uploadAs uploads a picture through the API as person p.
export async function uploadAs(base, p, file) {
  const form = new FormData();
  form.append('image', new Blob([file.buffer], { type: file.mimeType }), file.name);
  const res = await fetch(`${base}/media/upload`, { method: 'POST', headers: { Authorization: `Bearer ${p.token}`, 'X-Forwarded-For': p.ip }, body: form });
  assert(res.status === 201, `upload got ${res.status}`);
  return res.json();
}

// openMe opens Me and, when row is given, that row's panel.
export async function openMe(page, row) {
  await page.click('.me-pill');
  const list = await seen(page, 'dialog[open] .sheet-list');
  // Whole text: "My card" is also inside "Save my card".
  if (row) await list.locator('.sheet-item', { hasText: new RegExp(`^${row}$`) }).click();
}

// leaveDrift leaves through Me, confirming once.
export async function leaveDrift(page) {
  await openMe(page, 'Leave Drift');
  await page.locator('dialog[open] button.danger', { hasText: 'Leave Drift' }).click();
}

// meName is the name on the open Me list, read without opening anything else.
export async function meName(page) {
  await page.click('.me-pill');
  const name = await (await seen(page, 'dialog[open] .sheet-head b')).innerText();
  await page.keyboard.press('Escape');
  return name;
}

// openShare brings up Photo, Voice note and GIF beside the message box of
// the open, close chat: on a laptop they are there already, on a phone a
// tap on the plus shows them. It returns the group they are in.
export async function openShare(page) {
  const attach = await seen(page, '.convo .composer .attach');
  const more = attach.locator('.attach-more');
  if (await more.isVisible() && (await attach.getAttribute('data-open')) !== 'true') await more.click();
  await seen(page, '.convo .composer [data-key="attach-photo"]');
  return attach;
}

// pickSharePhoto chooses a photo with the Photo button's own file box.
export async function pickSharePhoto(page, file) {
  await seen(page, '.convo .composer .attach');
  await page.locator('.convo .composer #share-photo').setInputFiles(file);
}

// sendPlainPhoto sends a private photo that is not view once. The app
// always sends view once now, so only a raw frame does this.
export async function sendPlainPhoto(base, p, to, file) {
  const up = await uploadAs(base, p, file);
  await sendRaw(p.page, { type: 'dm', to, media_id: up.id });
  return up;
}
