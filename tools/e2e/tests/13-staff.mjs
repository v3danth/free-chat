// Staff against the real server: two-step sign-in and the attack
// switches. The suite's server makes a fresh admin for each run
// (lib/server.mjs SUITE_ADMIN); the codes come from lib/totp.mjs, the same
// maths an authenticator app runs.

import { assert, never, seen, toastSeen, until } from '../lib/check.mjs';
import {
  RUN, apiFor, cardOf, chimeCount, dialogOpen, dropSocket, enterWithToken, listenForChimes, meName, openChatFromList, openChatWith, openDoor, openLeave,
  openMe, phaseOf, said, sheetItem, showSide, signIn, signUpGuest, stayForNameHold, uniqueName, waitLive, waitPhase,
} from '../lib/drift.mjs';
import { SUITE_ADMIN } from '../lib/server.mjs';
import { test } from '../lib/suite.mjs';
import { createAuthenticator } from '../lib/totp.mjs';

const form = 'form.make-card';
const submit = `${form} button[type=submit]`;
const deskMain = '.desk main';
const row = (page, text) => page.locator(`${deskMain} .table > *`, { hasText: text }).first();

// adminApp is the suite admin's authenticator once two-step is on. The
// first test turns it on through the screens; a test run alone turns it on
// through the API instead.
let adminApp = null;
// adminToken is a signed-in admin session, kept so a later test does not
// wait up to 30 seconds for a fresh code.
let adminToken = '';

// adminApi signs the suite admin in, with two-step on, for tests that need
// a real staff action.
async function adminApi(t, ip) {
  if (adminToken) return apiFor(t.base, ip, adminToken);
  const api = apiFor(t.base, ip);
  if (!adminApp) {
    const first = await login(api, SUITE_ADMIN);
    const staff = apiFor(t.base, ip, first.data.token);
    const setup = await staff('POST', '/staff/two-step/start');
    adminApp = createAuthenticator(setup.data.secret);
    const on = await staff('POST', '/staff/two-step/on', { code: await adminApp.nextCode() });
    assert(on.status === 204, `two-step on: ${on.status} ${JSON.stringify(on.data)}`);
  }
  const res = await login(api, SUITE_ADMIN, await adminApp.nextCode());
  assert(res.status === 200, `admin login: ${res.status} ${JSON.stringify(res.data)}`);
  adminToken = res.data.token;
  return apiFor(t.base, ip, adminToken);
}

const login = (api, who, code) => api('POST', '/auth/login', { email: who.email, password: who.password, accept_terms: true, code });

// moderatorInAChat opens a chat between two new members, then has the
// admin make the second a moderator, whose two-step sign-in is not on yet.
async function moderatorInAChat(t, admin) {
  const a = await t.person({ label: 'Ida', kind: 'member' });
  const mod = await t.person({ label: 'Mod', kind: 'member' });
  await openDoor(a, mod, a.user, mod.user);
  const role = await admin('PUT', `/admin/users/${mod.user.id}/role`, { role: 'moderator' });
  assert(role.status === 204, `make a moderator: ${role.status} ${JSON.stringify(role.data)}`);
  // Signed out: the page's reconnect and saved login are refused.
  mod.expectHttpError('/ws');
  mod.expectHttpError('/me');
  return { a, mod };
}

// chatWaitsFor checks that a's chat with who waits for them, as after a
// dropped connection, instead of ending at once as after Leave.
async function chatWaitsFor(a, who) {
  await seen(a.page, `.convo[data-peer="${who.user.id}"] .convo-head small`, { text: 'Away, chat stays open' });
  const phase = await phaseOf(a.page, who.user.id);
  assert(phase === 'open', `the chat with ${who.name} is ${phase}: it ended at once, as after Leave`);
}

// meRows is the text of each row Me offers, read with Me open, then closed.
// Me draws its rows from my role each time it opens.
async function meRows(page) {
  await openMe(page);
  const rows = await page.locator('dialog[open] .sheet-list .sheet-item').allInnerTexts();
  await page.keyboard.press('Escape');
  return rows;
}

const savedToken = (page) => page.evaluate(() => localStorage.getItem('drift.token'));

// removeWord takes word off the banned list the way the desk's Banned
// words page does. It returns why it could not ('' once the word is gone)
// instead of throwing, so a cleanup in a finally never hides the test's
// own failure.
async function removeWord(admin, word) {
  const list = await admin('GET', '/admin/words');
  const found = list.status === 200 && list.data.find((w) => w.word === word);
  if (!found) return `not on the list: ${list.status} ${JSON.stringify(list.data)}`;
  const gone = await admin('DELETE', `/admin/words/${found.id}`);
  return gone.status === 204 ? '' : `delete: ${gone.status} ${JSON.stringify(gone.data)}`;
}

export default [
  test('staff: two-step sign-in and the attack switches', [
    'DESK-34', 'DESK-35', 'DESK-36', 'DESK-37', 'DESK-38', 'DESK-39', 'DESK-40', 'DESK-41', 'DESK-42', 'DESK-43', 'DESK-44',
    'MENTION-21', 'DESK-60'], async (t) => {
    const p = await t.person({ label: 'Ada', kind: 'visitor' });
    const api = apiFor(t.base, p.ip);
    p.expectHttpError('/admin/');
    p.expectHttpError('/staff/two-step/on');
    p.expectHttpError('/auth/login');

    t.step('a password alone signs in, but no staff tool answers');
    const first = await login(api, SUITE_ADMIN);
    assert(first.status === 200, `admin login: ${first.status} ${JSON.stringify(first.data)}`);
    const before = await apiFor(t.base, p.ip, first.data.token)('GET', '/admin/overview');
    assert(before.status === 403 && before.data.code === 'two_step_needed', `overview before two-step: ${before.status} ${JSON.stringify(before.data)}`);
    await enterWithToken(p.page, first.data.token);
    t.step('the @ list offers no @all yet: the server would send it as a plain line');
    await showSide(p.page, 'Lounge');
    await p.page.type('#room-input', '@a');
    await seen(p.page, '.mention-pop .mention-opt.call', { text: '@any' });
    await p.page.type('#room-input', 'll');
    await never(async () => await p.page.locator('.mention-pop .mention-opt.call', { hasText: '@all' }).count(), '@all offered before two-step');
    await p.page.fill('#room-input', '');
    await p.page.goto('/#desk');
    await seen(p.page, `${deskMain} .error-state`, { text: 'two-step sign-in first' });

    t.step('set up two-step in Me: a wrong code is refused, the right one signs out');
    await p.page.goto('/');
    await seen(p.page, '.me-pill');
    await openMe(p.page, 'Two-step sign-in');
    const key = (await (await seen(p.page, 'dialog[open] .two-step-key')).textContent()).replace(/\s/g, '');
    assert(/^[A-Z2-7]{32}$/.test(key), `setup key: ${key}`);
    const link = await p.page.locator('dialog[open] .two-step a').getAttribute('href');
    assert(link.startsWith('otpauth://totp/') && link.includes(`secret=${key}`), `setup link: ${link}`);
    const app = createAuthenticator(key);
    adminApp = app;
    await p.page.fill('dialog[open] input[name=code]', '000000');
    await p.page.locator('dialog[open] button[type=submit]').click();
    await seen(p.page, '#toasts .toast.bad', { text: 'That code is wrong or already used' });
    await p.page.fill('dialog[open] input[name=code]', await app.nextCode());
    await p.page.locator('dialog[open] button[type=submit]').click();
    await seen(p.page, `${form} .error-text`, { text: 'Two-step sign-in is on. Sign in again' });
    const old = await apiFor(t.base, p.ip, first.data.token)('GET', '/me');
    assert(old.status === 401, `the session from before two-step still works: ${old.status}`);

    t.step('signing in asks for the code in place, keeping the password');
    await p.page.click(`${form} .enter-tabs [data-mode=signin]`);
    await p.page.fill(`${form} input[name=email]`, SUITE_ADMIN.email);
    await p.page.fill(`${form} input[name=password]`, SUITE_ADMIN.password);
    await p.page.click(submit);
    await seen(p.page, `${form} input[name=code]`);
    assert(await p.page.inputValue(`${form} input[name=password]`) === SUITE_ADMIN.password, 'the password was emptied');
    await p.page.fill(`${form} input[name=code]`, '123456');
    await p.page.click(submit);
    await seen(p.page, `${form} [data-error=code]`, { text: 'That code is wrong or already used' });
    await p.page.fill(`${form} input[name=code]`, await app.nextCode());
    await p.page.click(submit);
    await seen(p.page, '.me-pill');

    t.step('the control panel works now; Me says two-step is on');
    await openMe(p.page, 'Two-step sign-in');
    await seen(p.page, 'dialog[open] .dlg', { text: 'Two-step sign-in is on' });
    await p.page.keyboard.press('Escape');
    await p.page.goto('/#desk');
    await seen(p.page, '.overview .tiles');

    t.step('pause new accounts: sign-ups are refused with a plain message, then turn back on');
    await p.page.locator('.desk nav button', { hasText: 'Switches' }).click();
    await row(p.page, 'New accounts').locator('button', { hasText: 'Pause' }).click();
    await toastSeen(p.page, 'New accounts: paused.');
    await seen(row(p.page, 'New accounts'), '.tag', { text: 'Paused' });
    const stranger = apiFor(t.base, '198.18.7.7');
    const name = uniqueName('paused');
    const refused = await stranger('POST', '/auth/register', {
      name, gender: 'female', age: 25, tags: [], accept_terms: true, website: '', proof: {}, email: `${name}@e2e.example.test`, password: 'a-good-password',
    });
    assert(refused.status === 503 && /new accounts are paused/.test(refused.data.error), `register while paused: ${refused.status} ${JSON.stringify(refused.data)}`);
    await row(p.page, 'New accounts').locator('button', { hasText: 'Turn back on' }).click();
    await toastSeen(p.page, 'New accounts: back on.');
    await seen(row(p.page, 'New accounts'), '.tag', { text: 'On' });

    t.step('a new moderator is held at the same gate; the admin can reset two-step');
    adminToken = (await login(api, SUITE_ADMIN, await app.nextCode())).data.token;
    const admin = apiFor(t.base, p.ip, adminToken);
    const mod = { email: `${uniqueName('mod')}@e2e.example.test`, password: 'a-good-password' };
    const made = await admin('POST', '/admin/staff', { name: uniqueName('mod'), gender: 'male', age: 30, email: mod.email, password: mod.password, role: 'moderator', accept_terms: true });
    assert(made.status === 201, `create moderator: ${made.status} ${JSON.stringify(made.data)}`);
    const modToken = (await login(api, mod)).data.token;
    const modTry = await apiFor(t.base, p.ip, modToken)('GET', '/admin/reports');
    assert(modTry.status === 403 && modTry.data.code === 'two_step_needed', `moderator before two-step: ${modTry.status}`);
    const reset = await admin('POST', `/admin/users/${made.data.id}/two-step/reset`);
    assert(reset.status === 204, `reset: ${reset.status}`);
    const audit = await admin('GET', '/admin/audit');
    const kinds = audit.data.map((a) => a.action);
    assert(kinds.includes('set_switch') && kinds.includes('reset_two_step'), `audit: ${kinds.slice(0, 6)}`);
  }),

  test('staff: a ban during an open chat', ['SESSION-11', 'CHAT-14'], async (t) => {
    const a = await t.person({ label: 'Bea', kind: 'member' });
    const b = await t.person({ label: 'Cal', kind: 'member' });
    await openDoor(a, b, a.user, b.user);
    const admin = await adminApi(t, '198.18.9.9');
    const ban = await admin('POST', `/admin/users/${b.user.id}/ban`, { minutes: 60, reason: 'e2e: ban during a chat' });
    assert(ban.status === 204, `ban: ${ban.status} ${JSON.stringify(ban.data)}`);
    t.step('the banned person lands on the enter card with the reason, never a blank page');
    await seen(b.page, `${form} .error-text`, { text: 'You have been banned.' });
    t.step('the other side sees the chat end');
    await waitPhase(a.page, b.user.id, 'gone');
    t.step('a reload stays out: the saved login is refused');
    b.expectHttpError('/me');
    await b.page.reload();
    await seen(b.page, form);
    const again = await login(apiFor(t.base, b.ip), b);
    assert(again.status === 403, `a banned member signed in again: ${again.status}`);
  }),

  test('staff: a kicked guest comes straight back with Continue as', ['SESSION-2'], async (t) => {
    const p = await t.person({ label: 'Kip' });
    // A returning visitor's page: the card kept on the device fills the
    // form, so the way back reads Continue as.
    await p.page.reload();
    await waitLive(p.page);
    await stayForNameHold(p.page); // a visit that would hold the name, so the kick has one to free
    const admin = await adminApi(t, '198.18.9.9');
    const kick = await admin('POST', `/admin/users/${p.user.id}/kick`);
    assert(kick.status === 204, `kick: ${kick.status} ${JSON.stringify(kick.data)}`);
    await seen(p.page, `${form} .error-text`, { text: 'A moderator removed you from the chat.' });
    t.step('Continue as: the same name at once, inside the rejoin grace (a kick holds no name)');
    await p.page.check(`${form} input[name=agree]`);
    await p.page.locator(submit, { hasText: `Continue as ${p.name}` }).click();
    await waitLive(p.page);
    assert(await meName(p.page) === p.name, 'came back with another name');
  }),

  test('staff: a page error reaches the control panel, without what anyone typed', ['DESK-45'], async (t) => {
    const p = await t.person({ label: 'Dov' });
    const marker = `e2e page error ${RUN}`;
    await p.page.evaluate((m) => { setTimeout(() => { throw new Error(m); }); }, marker);
    await until(() => p.errors.length > 0, 'the page error');
    // The suite fails a test on any page error; this one was on purpose.
    p.errors.splice(0);
    const admin = await adminApi(t, '198.18.9.10');
    let found;
    await until(async () => {
      const o = await admin('GET', '/admin/overview');
      found = o.data.page_errors.find((e) => e.message.includes(marker));
      return found;
    }, 'the error on the overview');
    // Code run by the test has no script file, so source is empty here; a
    // real error carries "/file.js line:col" (unit test in Go).
    assert(found.count === 1 && !found.source.includes('?'), `page error: ${JSON.stringify(found)}`);
  }),

  test('staff: taps are counted by name, and nothing says who', ['DESK-46'], async (t) => {
    const admin = await adminApi(t, '198.18.9.11');
    const before = (await admin('GET', '/admin/overview')).data.taps_24h;
    const p = await t.person({ label: 'Eli' });
    const sent = p.page.waitForRequest((r) => r.url().endsWith('/events'));
    await p.page.click('#room-head .room-switch');
    await seen(p.page, 'dialog[open] .rooms-sheet');
    await p.page.keyboard.press('Escape');
    // A hidden tab sends what it counted.
    await p.page.evaluate(() => {
      Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });
      document.dispatchEvent(new Event('visibilitychange'));
    });
    // A beacon's body is not readable here; the request going out, and the
    // count on the server, are what is checked. The body is only names and
    // counts (web/core/events.js; uievents drops anything else).
    await sent;
    await until(async () => {
      const after = (await admin('GET', '/admin/overview')).data.taps_24h;
      return (after.rooms_open || 0) > (before.rooms_open || 0);
    }, 'the tap on the overview');
  }),

  test('staff: @all calls everyone in the room, with the chime, the @ badge and a toast', [
    'MENTION-13', 'MENTION-17', 'MENTION-19', 'MENTION-20',
  ], async (t) => {
    const p = await t.person({ label: 'Gus', tab: 'Tonight' });
    await listenForChimes(p.page);
    await adminApi(t, '198.18.9.12');
    const alex = await t.bot('Alex');
    const a = await t.person({ label: 'Ada', kind: 'visitor' });
    await enterWithToken(a.page, adminToken);
    // The people list a page gets first can be up to a second old, so
    // Alex may come in the next presence batch: wait for his card.
    await cardOf(a.page, alex.user.id);
    await showSide(a.page, 'Lounge');
    t.step('"@al" offers Alex first and no @all, so Tab writes his name');
    await a.page.type('#room-input', '@al');
    await seen(a.page, '.mention-pop .mention-opt:first-child', { text: alex.name });
    assert(!(await a.page.locator('.mention-pop .mention-opt.call', { hasText: '@all' }).count()), '"@al" offered @all');
    await a.page.press('#room-input', 'Tab');
    const written = await a.page.inputValue('#room-input');
    assert(written === `@${alex.name} `, `Tab wrote "${written}", want "@${alex.name} "`);
    await a.page.fill('#room-input', '');
    t.step('the whole word "@all" offers @all, and Enter picks it');
    await a.page.type('#room-input', '@all');
    await seen(a.page, '.mention-pop .mention-opt.call[aria-selected="true"]', { text: '@all' });
    await a.page.press('#room-input', 'Enter');
    const line = said('the Lounge closes for five minutes');
    await a.page.type('#room-input', line);
    await a.page.press('#room-input', 'Enter');
    t.step('on Tonight: the chime, @1 on the Lounge tab, and a toast that names the room');
    await toastSeen(p.page, `${SUITE_ADMIN.name} called everyone in Lounge`);
    await seen(p.page, '.main-tabs .tab:visible .badge', { text: '@1' });
    await until(async () => (await chimeCount(p.page)) === 1, 'the mention chime');
    t.step('in the Lounge the line is marked as one for them');
    await showSide(p.page, 'Lounge');
    await seen(p.page, '#feed .line.at-me.call-all', { text: line });
    t.step('a reload on Tonight: the history keeps the mark, with no chime and no badge');
    await showSide(p.page, 'Tonight');
    await p.page.reload();
    await waitLive(p.page);
    await never(async () => (await chimeCount(p.page)) > 0
      || await p.page.locator('.main-tabs .tab:visible .badge', { hasText: '@' }).count(), 'the history rang or counted');
    await showSide(p.page, 'Lounge');
    await seen(p.page, '#feed .line.at-me.call-all', { text: line });
  }),

  test("staff: an admin's first message opens the chat with no knock; a guest still knocks on the admin", ['CHAT-21', 'CHAT-22'], async (t) => {
    const p = await t.person({ label: 'Nok', tab: 'Tonight' });
    const adminCall = await adminApi(t, '198.18.9.15');
    const admin = (await adminCall('GET', '/me')).data.id;
    const a = await t.person({ label: 'Adk', kind: 'visitor' });
    await enterWithToken(a.page, adminToken);
    t.step('the admin is not asked to knock');
    await openChatWith(a.page, p.user.id);
    await seen(a.page, '.knock-panel', { text: 'As the admin you need no knock.' });
    assert(await a.page.getAttribute('#dm-input', 'placeholder') === 'Message...', 'the admin is asked to write a knock');
    const first = said('about your account');
    await a.page.fill('#dm-input', first);
    await a.page.press('#dm-input', 'Enter');
    await waitPhase(a.page, p.user.id, 'open');
    t.step('the person gets a plain message in an open chat, with nothing to accept, and answers');
    await openChatFromList(p.page, admin);
    await seen(p.page, '.bubbles .msg .bubble', { text: first });
    assert(await phaseOf(p.page, admin) === 'open', 'the chat with the admin is not open');
    assert(!(await p.page.locator('.knock-panel').count()), 'the person was shown a knock to answer');
    const answer = said('thanks');
    await p.page.fill('#dm-input', answer);
    await p.page.press('#dm-input', 'Enter');
    await seen(a.page, '.bubbles .msg .bubble', { text: answer });
    t.step('someone else still knocks on the admin');
    const q = await t.person({ label: 'Nkq', tab: 'Tonight' });
    await openChatWith(q.page, admin);
    await q.page.fill('#dm-input', said('hello admin'));
    await q.page.press('#dm-input', 'Enter');
    await waitPhase(q.page, admin, 'outgoing');
  }),

  test('staff: nobody is offered Report for an admin, in the room or on the card', ['REPORT-18'], async (t) => {
    const p = await t.person({ label: 'Hal', tab: 'Tonight' });
    await adminApi(t, '198.18.9.14');
    const alex = await t.bot('Alex');
    const a = await t.person({ label: 'Ada', kind: 'visitor' });
    await enterWithToken(a.page, adminToken);
    // A line is drawn with what the page knows of its writer then, so the
    // admin's card must have reached Hal before the admin speaks.
    await seen(p.page, '.pcard', { text: SUITE_ADMIN.name });
    await showSide(a.page, 'Lounge');
    const notice = said('a notice from the admin');
    await a.page.type('#room-input', notice);
    await a.page.press('#room-input', 'Enter');
    const plain = said('a line from alex');
    alex.send({ type: 'join', room_id: 1 });
    alex.send({ type: 'chat', room_id: 1, content: plain });
    await showSide(p.page, 'Lounge');
    t.step("Alex's line has the flag; the admin's line has none");
    const alexLine = await seen(p.page, '#feed .line', { text: plain });
    assert(await alexLine.locator('button[aria-label="Report"]').count() === 1, "no Report on a guest's line");
    const adminLine = await seen(p.page, '#feed .line', { text: notice });
    assert(await adminLine.locator('button[aria-label="Report"]').count() === 0, "Report is offered on an admin's line");
    t.step("Alex's card offers Report; the admin's card does not");
    await (await cardOf(p.page, alex.user.id)).locator('.photo').click();
    await seen(p.page, '#person-sheet .quiet-actions button', { text: `Report ${alex.name}` });
    await p.page.keyboard.press('Escape');
    await p.page.locator('.pcard', { hasText: SUITE_ADMIN.name }).locator('.photo').click();
    await seen(p.page, '#person-sheet .quiet-actions button', { text: `Block ${SUITE_ADMIN.name}` });
    assert(await p.page.locator('#person-sheet button', { hasText: 'Report' }).count() === 0, "Report is offered on an admin's card");
  }),

  test('staff: a masked word in a letter asks for a second look; Edit opens the letter again', ['LETTER-8'], async (t) => {
    const a = await t.person({ label: 'Lena', kind: 'member' });
    const b = await t.person({ label: 'Milo', kind: 'member' });
    await openDoor(a, b, a.user, b.user);
    const admin = await adminApi(t, '198.18.9.14');
    // The word filter is shared by every test, so the word is one only this
    // letter holds. RUN alone would not do: every said() line has it as a
    // word of its own.
    const word = `flagged${RUN}`;
    const added = await admin('POST', '/admin/words', { word, action: 'mask' });
    assert(added.status === 204, `add the masked word: ${added.status} ${JSON.stringify(added.data)}`);
    const sheetsOpen = () => a.page.locator('dialog[open]').count();
    let passed = false;
    let left;
    try {
      t.step('a letter with the word: the sheet gives way to the second look');
      const letter = `You were ${word} tonight.`;
      await openLeave(a.page);
      await sheetItem(a.page, 'Write a letter').click();
      await a.page.fill('dialog[open] textarea', letter);
      await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
      await dialogOpen(a.page, 'Send this as it is?');
      await seen(a.page, 'dialog[open] .knock-quote', { text: letter });
      await until(async () => (await sheetsOpen()) === 1, 'the letter sheet to close behind the second look');
      t.step('Edit opens the letter again, with the words kept');
      await a.page.locator('dialog[open] button', { hasText: 'Edit' }).click();
      await dialogOpen(a.page, 'A letter takes a few hours to arrive.');
      await until(async () => (await sheetsOpen()) === 1, 'the second look to close');
      assert(await a.page.inputValue('dialog[open] textarea') === letter, 'Edit did not keep the letter\'s words');
      passed = true;
    } finally {
      left = await removeWord(admin, word).catch((ex) => `the request failed: ${ex.message}`);
      if (left && !passed) console.warn(`      (after the failure, ${word} may still be on the banned list: ${left})`);
    }
    assert(!left, `remove the masked word: ${left}`);
  }),

  test('staff: a deleted moderator comes back only with the next code', ['ENTRY-38', 'DESK-50'], async (t) => {
    const ip = '198.18.9.13';
    const admin = await adminApi(t, ip);
    const api = apiFor(t.base, ip);
    const mod = { name: uniqueName('mod'), email: `${uniqueName('mod')}@e2e.example.test`, password: 'a-good-password' };
    const made = await admin('POST', '/admin/staff', { name: mod.name, gender: 'male', age: 30, email: mod.email, password: mod.password, role: 'moderator', accept_terms: true });
    assert(made.status === 201, `create moderator: ${made.status} ${JSON.stringify(made.data)}`);
    const before = apiFor(t.base, ip, (await login(api, mod)).data.token);
    const app = createAuthenticator((await before('POST', '/staff/two-step/start')).data.secret);
    const on = await before('POST', '/staff/two-step/on', { code: await app.nextCode() });
    assert(on.status === 204, `two-step on: ${on.status} ${JSON.stringify(on.data)}`);
    const modApi = apiFor(t.base, ip, (await login(api, mod, await app.nextCode())).data.token);
    const gone = await modApi('DELETE', '/me', { name: mod.name });
    assert(gone.status === 204, `delete: ${gone.status} ${JSON.stringify(gone.data)}`);
    const staffNames = async () => (await admin('GET', '/admin/staff')).data.map((s) => s.name);
    assert(!(await staffNames()).includes(mod.name), 'a deleted moderator is still on the staff list');

    t.step('password, then code, then the note; Keep my account asks for the next code, as each works once');
    const p = await t.person({ label: 'Moe', kind: 'visitor' });
    p.expectHttpError('/auth/login');
    await p.page.goto('/');
    await signIn(p.page, mod.email, mod.password);
    await seen(p.page, `${form} input[name=code]`);
    await p.page.fill(`${form} input[name=code]`, await app.nextCode());
    await p.page.click(submit);
    await seen(p.page, `${form} .error-text.note`, { text: 'You deleted this account on' });
    await p.page.locator(`${form} .error-text button`, { hasText: 'Keep my account' }).click();
    await seen(p.page, `${form} .error-text`, { text: 'Each code works once.' });
    assert(await p.page.inputValue(`${form} input[name=code]`) === '', 'the used code is still in the box');
    await p.page.fill(`${form} input[name=code]`, await app.nextCode());
    await p.page.click(submit);
    await seen(p.page, '.me-pill');

    t.step('back on the staff list; the audit log has the delete and the bring-back');
    assert((await staffNames()).includes(mod.name), 'the moderator did not come back to the staff list');
    const kinds = (await admin('GET', '/admin/audit')).data.filter((a) => a.target_user_id === made.data.id).map((a) => a.action);
    assert(kinds.includes('delete_account') && kinds.includes('restore_account'), `audit for the moderator: ${kinds}`);
  }, { timeout: 150000, background: true }), // it waits for two fresh codes

  test('staff: turning two-step on keeps the chats waiting', ['SESSION-15'], async (t) => {
    const admin = await adminApi(t, '198.18.9.15');
    const { a, mod } = await moderatorInAChat(t, admin);
    t.step('the moderator turns two-step on: signed out, but they sign straight back in, so the chat waits');
    const app = createAuthenticator((await mod.api('POST', '/staff/two-step/start')).data.secret);
    const on = await mod.api('POST', '/staff/two-step/on', { code: await app.nextCode() });
    assert(on.status === 204, `two-step on: ${on.status} ${JSON.stringify(on.data)}`);
    await chatWaitsFor(a, mod);
  }),

  test('staff: an admin\'s two-step reset keeps the chats waiting', ['SESSION-16'], async (t) => {
    const admin = await adminApi(t, '198.18.9.16');
    const { a, mod } = await moderatorInAChat(t, admin);
    t.step('the admin resets the moderator\'s two-step: signed out, and the chat waits for them');
    const reset = await admin('POST', `/admin/users/${mod.user.id}/two-step/reset`);
    assert(reset.status === 204, `reset: ${reset.status} ${JSON.stringify(reset.data)}`);
    await chatWaitsFor(a, mod);
  }),

  test('staff: a role taken away counts on the page at once', ['DESK-52', 'MENTION-23'], async (t) => {
    const ip = '198.18.9.17';
    const admin = await adminApi(t, ip);
    const api = apiFor(t.base, ip);
    const mod = { name: uniqueName('mod'), email: `${uniqueName('mod')}@e2e.example.test`, password: 'a-good-password' };
    const made = await admin('POST', '/admin/staff', { name: mod.name, gender: 'male', age: 30, email: mod.email, password: mod.password, role: 'moderator', accept_terms: true });
    assert(made.status === 201, `create moderator: ${made.status} ${JSON.stringify(made.data)}`);
    const before = apiFor(t.base, ip, (await login(api, mod)).data.token);
    const app = createAuthenticator((await before('POST', '/staff/two-step/start')).data.secret);
    const on = await before('POST', '/staff/two-step/on', { code: await app.nextCode() });
    assert(on.status === 204, `two-step on: ${on.status} ${JSON.stringify(on.data)}`);
    const session = await login(api, mod, await app.nextCode());
    assert(session.status === 200, `moderator login: ${session.status} ${JSON.stringify(session.data)}`);
    const p = await t.person({ label: 'Moa', kind: 'visitor' });
    await enterWithToken(p.page, session.data.token);
    await showSide(p.page, 'Lounge');

    t.step('two-step is on: Me offers the control panel, and the @ list offers @all');
    assert((await meRows(p.page)).some((r) => r.includes('Control panel')), 'Me offers no control panel to a moderator');
    await p.page.type('#room-input', '@all');
    await seen(p.page, '.mention-pop .mention-opt.call', { text: '@all' });
    await p.page.fill('#room-input', '');

    t.step('an admin takes the role away: both go at once, with no reload (finding F111)');
    const role = await admin('PUT', `/admin/users/${made.data.id}/role`, { role: 'user' });
    assert(role.status === 204, `take the role: ${role.status} ${JSON.stringify(role.data)}`);
    await until(async () => !(await meRows(p.page)).some((r) => r.includes('Control panel')), 'the control panel gone from Me');
    await p.page.type('#room-input', '@all');
    await never(async () => await p.page.locator('.mention-pop .mention-opt.call', { hasText: '@all' }).count(), '@all offered after the role was taken away');
  }, { timeout: 150000, background: true }), // it waits for a fresh code

  test('staff: a banned network keeps a guest\'s login, with Try again', ['SESSION-19'], async (t) => {
    const admin = await adminApi(t, '198.18.9.19');
    const a = await t.person({ label: 'Val' });
    a.expectHttpError('/ws');
    a.expectHttpError('/me');

    t.step('another account that signed up on the same network is banned with its network');
    const other = await signUpGuest(t.base, a.ip, { name: uniqueName('vnb') });
    const ban = await admin('POST', `/admin/users/${other.user.id}/ban`, { minutes: 2, ip: true, reason: 'e2e: a banned network' });
    assert(ban.status === 204, `ban: ${ban.status} ${JSON.stringify(ban.data)}`);

    t.step('the socket drops, and coming back is refused for the network: the login stays, with Try again (finding F114)');
    await dropSocket(a.page);
    const refused = `${form} .error-state`;
    await seen(a.page, refused, { text: 'you are banned' });
    assert(await savedToken(a.page) === a.token, 'the refusal dropped the login');
    t.step('a reload says the same, and keeps the login');
    await a.page.reload();
    await seen(a.page, refused, { text: 'you are banned' });
    assert(await savedToken(a.page) === a.token, 'the reload dropped the login');

    t.step('on another network, Try again walks back in as the same guest');
    await a.ctx.setExtraHTTPHeaders({ 'X-Forwarded-For': '198.18.9.20' });
    await a.page.click(`${refused} button`);
    await waitLive(a.page);
    assert(await meName(a.page) === a.name, 'came back as someone else');
  }),
];
