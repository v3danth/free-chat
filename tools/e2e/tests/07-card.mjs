// Me: my card (two switches that save at once; about and tags saved with
// Save; a member's photo), who can knock (the bar on Tonight and the same
// choices in Me), sounds, and the account: saving a guest card, a new
// password, deleting the account and bringing it back, and Leave Drift.

import { assert, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  cardOf, dialogOpen, dropSocket, formErrorSeen, helloCount, meName, openChatFromList, openChatWith, openDoor, openEnterTab, openMe, openProfile, showSide, signIn, waitLive,
  waitPhase, writeInChat,
} from '../lib/drift.mjs';
import { notAnImage, photoFile } from '../lib/images.mjs';
import { SUITE_KEEP_DELETED_DAYS } from '../lib/server.mjs';
import { test } from '../lib/suite.mjs';

const card = 'dialog[open] form.dlg';
const sheet = 'dialog[open] form';
const enterCard = 'form.make-card';
const reach = '#reach';

async function openCard(page) {
  await openMe(page, 'My card');
  await dialogOpen(page, 'My card');
}

const settingSwitch = (page, label) => page.locator(`${card} .switch-row`, { hasText: label }).locator('input');
const checkedChoice = (page, root) => page.locator(`${root} .choice[aria-checked="true"]`).innerText();
const subOf = (page, id) => page.locator(`.pcard[data-person="${id}"] .sub`).innerText();

export default [
  test('card: the two switches save at once, and others see them', [
    'CARD-1', 'CARD-4', 'CARD-5', 'CARD-14', 'CARD-15', 'CARD-16', 'PEOPLE-5', 'ACCOUNT-1',
  ], async (t) => {
    const a = await t.person({ label: 'Gwen' });
    const b = await t.person({ label: 'Hank', tab: 'Tonight' });
    await cardOf(b.page, a.user.id);
    t.step('Me lists everything about me');
    await openMe(a.page);
    for (const row of ['My card', 'Who can knock on you', 'Sounds', 'Blocked people', 'Save my card', 'Leave Drift']) {
      await seen(a.page, 'dialog[open] .sheet-item', { text: row });
    }
    await a.page.keyboard.press('Escape');
    t.step('hide my gender: it leaves my card for others');
    await openCard(a.page);
    assert((await subOf(b.page, a.user.id)).includes('Woman'), 'the gender was not on the card');
    await settingSwitch(a.page, 'Hide my gender').check();
    await toastSeen(a.page, 'Saved');
    await until(async () => !(await subOf(b.page, a.user.id)).includes('Woman'), 'the gender to leave their card');
    t.step('hide my city');
    await settingSwitch(a.page, 'Hide my city').check();
    await until(async () => (await a.api('GET', '/me')).data.hide_city === true, 'hide_city on /me');
    t.step('the switches stick after Close; unsaved words do not');
    await a.page.fill(`${card} input[placeholder^="One line"]`, 'never saved');
    await a.page.locator(`${card} button`, { hasText: 'Close' }).click();
    await unseen(a.page, 'dialog[open]');
    await openCard(a.page);
    assert(await settingSwitch(a.page, 'Hide my gender').isChecked(), 'hide my gender did not stick');
    assert(await settingSwitch(a.page, 'Hide my city').isChecked(), 'hide my city did not stick');
    assert(await a.page.inputValue(`${card} input[placeholder^="One line"]`) === '', 'an unsaved about was kept');
  }),

  test('card: about and tags save with Save; a failed save keeps the sheet', ['CARD-12', 'CARD-13'], async (t) => {
    const a = await t.person({ label: 'Ivo' });
    const b = await t.person({ label: 'Jan', tab: 'Tonight' });
    a.expectHttpError('/me');
    await openCard(a.page);
    await a.page.fill(`${card} .tag-input`, 'stargazing');
    await a.page.press(`${card} .tag-input`, 'Enter');
    await a.page.fill(`${card} input[placeholder^="One line"]`, 'up late, happy to talk');
    await a.page.route('**/me', (route) => (route.request().method() === 'PATCH'
      ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' })
      : route.continue()));
    await a.page.locator(`${card} button[type=submit]`).click();
    await formErrorSeen(a.page, 'Something went wrong on our side');
    assert(await a.page.inputValue(`${card} input[placeholder^="One line"]`) === 'up late, happy to talk', 'a failed save lost the words');
    await a.page.unroute('**/me');
    await a.page.locator(`${card} button[type=submit]`).click();
    await unseen(a.page, 'dialog[open]');
    await toastSeen(a.page, 'Saved');
    assert((await a.api('GET', '/me')).data.tags.includes('stargazing'), 'the tag was not saved');
    await cardOf(b.page, a.user.id);
    await seen(b.page, `.pcard[data-person="${a.user.id}"] .about`, { text: 'up late, happy to talk' });
  }),

  test('card: a failed switch save goes back to what was saved', ['CARD-6'], async (t) => {
    const a = await t.person({ label: 'Kay' });
    a.expectHttpError('/me');
    await openCard(a.page);
    await a.page.route('**/me', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await settingSwitch(a.page, 'Hide my gender').click();
    await until(async () => !(await settingSwitch(a.page, 'Hide my gender').isChecked()), 'hide my gender to go back to off');
    await formErrorSeen(a.page, 'Not saved. Something went wrong on our side');
    await seen(a.page, '#toasts .toast.bad', { text: 'Your old choice is back.' });
  }),

  test('card: a member changes and removes the photo; a guest cannot add one', [
    'CARD-7', 'CARD-8', 'CARD-9', 'CARD-10', 'CARD-11',
  ], async (t) => {
    const m = await t.person({ label: 'Lev', kind: 'member', card: { gender: 'male' } });
    const g = await t.person({ label: 'Mia' });
    m.expectHttpError('/media/upload');
    const hasPhoto = async () => (await m.api('GET', '/me')).data.has_photo;
    await openCard(m.page);
    t.step('a file that is not a photo');
    await m.page.setInputFiles('#edit-photo', notAnImage());
    await formErrorSeen(m.page, 'only JPEG, PNG, GIF and WebP images are allowed');
    t.step('a photo: the preview shows it, and the refusal of the first file goes (finding F84)');
    await m.page.setInputFiles('#edit-photo', photoFile(61));
    await until(async () => (await m.page.locator(`${card} .sheet-photo`).evaluate((el) => el.style.backgroundImage)).includes('blob:'), 'the photo preview');
    assert((await m.page.locator('#toasts .toast.bad').count()) === 0, 'the refusal of the first file stayed after a photo went through');
    t.step('another wrong file says why as a sentence, and the photo stays (finding F85)');
    await m.page.setInputFiles('#edit-photo', notAnImage());
    await formErrorSeen(m.page, 'Only JPEG, PNG, GIF and WebP images are allowed.', { exact: true });
    await m.page.locator(`${card} button[type=submit]`).click();
    await unseen(m.page, 'dialog[open]');
    await until(hasPhoto, 'has_photo after Save');
    t.step('remove it');
    await openCard(m.page);
    await m.page.locator(`${card} button`, { hasText: 'Remove photo' }).click();
    await m.page.locator(`${card} button[type=submit]`).click();
    await unseen(m.page, 'dialog[open]');
    await until(async () => !(await hasPhoto()), 'has_photo cleared');
    t.step('a guest has no photo buttons, and the server refuses one');
    await openCard(g.page);
    await seen(g.page, card, { text: 'Save your card to add your own photo.' });
    assert(!(await g.page.locator('#edit-photo').count()), 'a guest got a photo picker');
    const res = await g.api('PATCH', '/me', { photo_id: 1 });
    assert(res.status === 403, `a guest photo got ${res.status}`);
  }),

  test('reach: the bar on Tonight saves a choice at once; a failed save goes back', [
    'REACH-1', 'REACH-2', 'REACH-3', 'REACH-4', 'REACH-5', 'REACH-6', 'CHATS-3',
  ], async (t) => {
    const a = await t.person({ label: 'Rhea', tab: 'Tonight' });
    const b = await t.person({ label: 'Saul', tab: 'Tonight' });
    a.expectHttpError('/me');
    await seen(a.page, reach, { text: 'Anyone can knock on you.' });
    t.step('Change shows five choices, the saved one checked');
    await openChatWith(b.page, a.user.id);
    await a.page.locator(`${reach} button`, { hasText: 'Change' }).click();
    assert(await a.page.locator(`${reach} .choice`).count() === 5, 'not five choices');
    assert(await checkedChoice(a.page, reach) === 'Anyone', 'Anyone is not checked');
    t.step('a tap saves it, and the sentence follows');
    await a.page.locator(`${reach} .choice`, { hasText: 'Only members' }).click();
    await toastSeen(a.page, 'Saved');
    await seen(a.page, reach, { text: 'Only members can knock on you.' });
    await writeInChat(b.page, 'may I knock?');
    await toastSeen(b.page, 'they only take knocks from members');
    t.step('a failed save puts the old choice back');
    await a.page.route('**/me', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await a.page.locator(`${reach} button`, { hasText: 'Change' }).click();
    await a.page.locator(`${reach} .choice`, { hasText: 'Only men' }).click();
    await toastSeen(a.page, 'Not saved.');
    await seen(a.page, reach, { text: 'Only members can knock on you.' });
    await a.page.unroute('**/me');
    t.step('Close changes nothing');
    await a.page.locator(`${reach} button`, { hasText: 'Change' }).click();
    await a.page.locator(`${reach} button`, { hasText: 'Close' }).click();
    await seen(a.page, reach, { text: 'Only members can knock on you.' });
    t.step('the same choices in Me');
    await openMe(a.page, 'Who can knock on you');
    assert(await checkedChoice(a.page, 'dialog[open]') === 'Only members', 'Me shows another choice');
    await a.page.locator('dialog[open] .choice', { hasText: 'Anyone' }).click();
    await until(async () => (await a.api('GET', '/me')).data.knocks_from === 'anyone', 'anyone saved');
  }),

  test('reach: the choices stay open when Tonight is built again', ['REACH-8'], async (t) => {
    const a = await t.person({ label: 'Rena', tab: 'Tonight' });
    await a.page.locator(`${reach} button`, { hasText: 'Change' }).click();
    t.step('a reconnect builds the pane again');
    const hellos = await helloCount(a.page);
    await dropSocket(a.page);
    await waitLive(a.page, hellos);
    await seen(a.page, '.people.tonight');
    assert(await a.page.locator(`${reach} .choice`).count() === 5, 'the choices closed when the pane was built again');
    await a.page.locator(`${reach} .choice`, { hasText: 'Only members' }).click();
    await seen(a.page, reach, { text: 'Only members can knock on you.' });
  }),

  test('account: a guest saves the card and keeps the chat; Leave Drift asks once', [
    'ACCOUNT-2', 'ACCOUNT-7', 'ACCOUNT-8',
  ], async (t) => {
    const a = await t.person({ label: 'Tia' });
    const b = await t.person({ label: 'Uri' });
    await openDoor(a, b, a.user, b.user);
    await openMe(a.page, 'Save my card');
    // What the page sent, for the message if the save is refused (it was,
    // now and then, under load: "A valid email is required").
    const sent = [];
    a.page.on('request', (r) => { if (r.url().endsWith('/auth/upgrade')) sent.push(r.postData()); });
    await a.page.fill(`${sheet} input[type=email]`, `${a.name}@e2e.example.test`);
    await a.page.fill(`${sheet} input[type=password]`, 'long enough pw');
    await a.page.locator(`${sheet} button[type=submit]`).click();
    await toastSeen(a.page, 'Card saved').catch((ex) => { throw new Error(`${ex.message}; sent ${JSON.stringify(sent)}; name ${a.name}`); });
    await showSide(a.page, 'Chats');
    await waitPhase(a.page, b.user.id, 'open');
    await writeInChat(a.page, 'still here, now a member');
    await seen(b.page, '.bubbles .msg .bubble', { text: 'still here, now a member' });
    t.step('Leave Drift asks once; Cancel keeps everything');
    await openMe(a.page, 'Leave Drift');
    // Leave only signs out. A guest cannot open that card again, and the
    // server deletes it DATA_RETENTION after the last visit, a time the
    // page does not know (finding F87).
    const leaveHelp = await (await dialogOpen(a.page, 'Leave Drift')).locator('p.fine').textContent();
    assert(leaveHelp === 'Your chats end for everyone. A guest can\'t come back to this card, and Drift deletes it later.', `Leave Drift says "${leaveHelp}"`);
    await a.page.locator('dialog[open] button', { hasText: 'Cancel' }).click();
    await unseen(a.page, 'dialog[open]');
    await never(async () => (await b.page.locator(`.convo[data-peer="${a.user.id}"][data-phase="gone"]`).count()) > 0, 'the chat ended on Cancel');
  }),

  test('account: a sheet focuses its first box at once, so a late timer never moves typing', ['ACCOUNT-9'], async (t) => {
    const a = await t.person({ label: 'Fay' });
    // Hold back zero-delay timers, as a busy phone or test machine does, so
    // a focus() left in one would run after the password box is tapped.
    await a.page.evaluate(() => {
      const realTimeout = window.setTimeout;
      window.heldTimers = [];
      window.setTimeout = (fn, ms, ...args) => {
        if (ms) return realTimeout(fn, ms, ...args);
        window.heldTimers.push(() => fn(...args));
        return 0;
      };
    });
    await openMe(a.page, 'Save my card');
    assert(await a.page.evaluate(() => document.activeElement?.type) === 'email', 'the email box is not focused at once');
    await a.page.focus(`${sheet} input[type=password]`);
    await a.page.evaluate(() => { for (const run of window.heldTimers.splice(0)) run(); });
    await a.page.keyboard.type('long enough pw');
    const [email, password] = await Promise.all([
      a.page.inputValue(`${sheet} input[type=email]`),
      a.page.inputValue(`${sheet} input[type=password]`),
    ]);
    assert(email === '' && password === 'long enough pw', `typing moved: email "${email}", password "${password}"`);
  }),

  test('account: a new password logs in again; a wrong one is refused', ['ACCOUNT-3', 'ACCOUNT-4'], async (t) => {
    const m = await t.person({ label: 'Vic', kind: 'member' });
    m.expectHttpError('/me/password');
    m.expectHttpError('/ws');
    const oldToken = m.token;
    const changePassword = async (old, next) => {
      await openMe(m.page, 'Account');
      await m.page.locator('dialog[open] .sheet-item', { hasText: 'Change password' }).click();
      await m.page.fill(`${sheet} input[autocomplete="current-password"]`, old);
      await m.page.fill(`${sheet} input[autocomplete="new-password"]`, next);
      await m.page.locator(`${sheet} button[type=submit]`).click();
    };
    await changePassword('not my password', 'a brand new pw');
    await formErrorSeen(m.page, 'your current password is not right');
    await m.page.keyboard.press('Escape');
    const hellos = await helloCount(m.page);
    await changePassword(m.password, 'a brand new pw');
    await toastSeen(m.page, 'Password changed.');
    await waitLive(m.page, hellos);
    assert(await m.page.evaluate(() => localStorage.getItem('drift.token')) !== oldToken, 'the new login was not saved');
    const old = await fetch(`${t.base}/me`, { headers: { Authorization: `Bearer ${oldToken}` } });
    assert(old.status === 401, `the old token still works (${old.status})`);
  }),

  test('account: delete needs the name typed, says how long it can come back, and switches the account off; Keep my account brings it back', [
    'ACCOUNT-5', 'ACCOUNT-6', 'ACCOUNT-10', 'ACCOUNT-11', 'ACCOUNT-12', 'ENTRY-36', 'ENTRY-37',
  ], async (t) => {
    const m = await t.person({ label: 'Wes', kind: 'member' });
    const b = await t.person({ label: 'Xia', kind: 'member' });
    for (const url of ['/me', '/ws', '/auth/logout', '/auth/register', '/auth/login']) m.expectHttpError(url);
    await openDoor(m, b, m.user, b.user);
    const deleteAs = async (typed) => {
      await m.page.fill(`${sheet} input`, typed);
      await m.page.locator(`${sheet} button[type=submit]`, { hasText: 'Delete my account' }).click();
    };
    // The suite's server erases a deleted account after
    // SUITE_KEEP_DELETED_DAYS (lib/server.mjs), so every delete word names
    // the days; at 0 they name none (tools/e2e/unit/words.test.mjs).
    const within = `within ${SUITE_KEEP_DELETED_DAYS} days`;
    await openMe(m.page, 'Account');
    await m.page.locator('dialog[open] .sheet-item', { hasText: 'Delete my account' }).click();
    await dialogOpen(m.page, `Type your name, ${m.name}`);
    await dialogOpen(m.page, `sign in with your email and password ${within}. After that it is erased for good. If you forget your password, it cannot come back.`);
    await dialogOpen(m.page, 'A photo or voice note that a report still needs is kept, hidden, for the moderators.');
    await deleteAs('someone else');
    await formErrorSeen(m.page, 'type your name exactly');
    await deleteAs(m.name.toUpperCase());
    await seen(m.page, `${enterCard} .error-text`,
      { text: `Your account is switched off. Sign in with your email and password ${within} to bring it back. After that it is erased for good.` });

    t.step('the chat ends for the other side at once, with no letter to write');
    await waitPhase(b.page, m.user.id, 'gone');
    await seen(b.page, `.convo[data-peer="${m.user.id}"] .composer.ended`);
    assert(!(await b.page.locator(`.convo[data-peer="${m.user.id}"] .composer.ended button`, { hasText: 'Write a letter' }).count()),
      'the chat with a deleted account offers a letter');

    t.step('its email stays taken: Create account says to sign in instead');
    await openEnterTab(m.page, 'join');
    await m.page.fill(`${enterCard} input[name=name]`, `${m.name}_2`);
    await m.page.fill(`${enterCard} input[name=age]`, '30');
    await m.page.locator(`${enterCard} .chips .chip`, { hasText: /^Man$/ }).click();
    await m.page.fill(`${enterCard} input[name=email]`, m.email);
    await m.page.fill(`${enterCard} input[name=password]`, 'another long pw');
    await m.page.setChecked(`${enterCard} input[name=agree]`, true);
    await m.page.click(`${enterCard} button[type=submit]`);
    await seen(m.page, `${enterCard} [data-error="email"]`, { text: 'Sign in with it to bring the account back', timeout: 15000 });

    t.step('signing in says when it was deleted and when it is erased, and brings it back only on Keep my account');
    await signIn(m.page, m.email, m.password);
    const [today, erased] = await m.page.evaluate((days) => [0, days].map((n) => new Date(Date.now() + n * 86400000)
      .toLocaleDateString([], { day: 'numeric', month: 'long', year: 'numeric' })), SUITE_KEEP_DELETED_DAYS);
    await seen(m.page, `${enterCard} .error-text.note`, { text: `You deleted this account on ${today}. It is erased for good on ${erased}.` });
    const hellos = await helloCount(m.page);
    await m.page.locator(`${enterCard} .error-text button`, { hasText: 'Keep my account' }).click();
    await waitLive(m.page, hellos);
    assert(await meName(m.page) === m.name, 'the account came back under another name');
  }),
  test('sounds: two switches, kept after a reload', [
    'SOUNDS-1', 'SOUNDS-2', 'SOUNDS-3', 'SOUNDS-4', 'SOUNDS-6', 'SOUNDS-7',
  ], async (t) => {
    const a = await t.person({ label: 'Ned' });
    const saved = () => a.page.evaluate(() => JSON.parse(localStorage.getItem('drift.sounds') || '{}'));
    const toggle = (label) => a.page.locator('dialog[open] .switch-row', { hasText: label }).locator('input');
    await openMe(a.page, 'Sounds');
    await dialogOpen(a.page, 'Notification sounds');
    assert(await a.page.locator('dialog[open] .switch-row').count() <= 2, 'more than two switches');
    await toggle('Notification sounds').uncheck();
    await until(async () => (await saved()).on === false, 'sounds off saved');
    await toggle('Notification sounds').check();
    await until(async () => (await saved()).on === true, 'sounds on saved');
    if (await toggle('Vibrate').count()) {
      await toggle('Vibrate').uncheck();
      await until(async () => (await saved()).vibrate === false, 'vibrate off saved');
    }
    await toggle('Notification sounds').uncheck();
    await a.page.locator('dialog[open] .actions button', { hasText: 'Close' }).click();
    await unseen(a.page, 'dialog[open]');
    await a.page.reload();
    await waitLive(a.page);
    await openMe(a.page, 'Sounds');
    assert(!(await toggle('Notification sounds').isChecked()), 'sounds came back on after a reload');
  }),

  test('nickname: only this browser knows it, and the real name stays beside it', ['PERSON-11'], async (t) => {
    const a = await t.person({ label: 'Nia' });
    const b = await t.person({ label: 'Nib' });
    const sent = [];
    a.page.on('request', (r) => { if (r.postData()?.includes('Gym friend')) sent.push(r.url()); });
    await a.page.evaluate(() => { const ws = window.__e2e.sockets.at(-1); const s = ws.send.bind(ws); ws.send = (d) => { if (String(d).includes('Gym friend')) window.__leak = true; return s(d); }; });
    await openDoor(a, b, a.user, b.user);
    await openProfile(a.page, b.user.id);
    await a.page.click(`[data-key="nickname-${b.user.id}"]`);
    await a.page.fill('dialog[open] input[name=nickname]', 'Gym friend');
    await a.page.locator('dialog[open] button[type=submit]').click();
    // The profile was opened from the chat, so their card is a tab away.
    await showSide(a.page, 'Tonight');
    await seen(a.page, `[data-person="${b.user.id}"] .who-name`, { text: 'Gym friend' });
    await seen(a.page, `[data-person="${b.user.id}"] .who-name .real-name`, { text: b.name });
    await showSide(a.page, 'Chats');
    await seen(a.page, `.convo .who-name`, { text: 'Gym friend' });
    assert(!sent.length && !(await a.page.evaluate(() => window.__leak)), 'the nickname left the browser');
    t.step('the other person never sees it');
    await showSide(b.page, 'Chats');
    await never(() => b.page.locator('text=Gym friend').count(), 'the nickname reached the other person', 1000);
    t.step('a reload keeps it; Remove brings back the real name alone');
    await a.page.reload();
    await waitLive(a.page);
    await showSide(a.page, 'Tonight');
    await seen(a.page, `[data-person="${b.user.id}"] .who-name`, { text: 'Gym friend' });
    await openProfile(a.page, b.user.id);
    await a.page.click(`[data-key="nickname-${b.user.id}"]`);
    await a.page.locator('dialog[open] button', { hasText: 'Remove' }).click();
    await until(async () => !(await a.page.locator(`[data-person="${b.user.id}"] .real-name`).count()), 'the nickname gone');
  }),

  test('card: a switch saves at once; the city search has Cancel; Account has Close; a refused form can be sent again or cancelled', ['CARD-18', 'CITY-10', 'ACCOUNT-14', 'ACCOUNT-15', 'ACCOUNT-16'], async (t) => {
    await t.server({ DEV_PLACE: 'IN/India/Mumbai' }); // a place, so My card has its City row
    const a = await t.person({ label: 'Swi', kind: 'member' });
    const open = 'dialog[open]';
    t.step('Read receipts off: saved at once, with a note');
    await openMe(a.page, 'My card');
    const receipts = a.page.locator(`${open} .switch-row`, { hasText: 'Read receipts' }).locator('input');
    assert(await receipts.isChecked(), 'Read receipts starts off');
    await receipts.click();
    await seen(a.page, '#toasts .toast', { text: 'Saved' });
    assert(!(await receipts.isChecked()), 'the switch went back on');
    t.step('the city search: Cancel returns to the row and saves nothing');
    const city = await a.page.locator('#my-city').innerText();
    await a.page.click(`${open} [data-key="city-change"]`);
    await seen(a.page, '#city-search');
    await a.page.locator(`${open} .field .actions button`, { hasText: /^Cancel$/ }).click();
    await unseen(a.page, '#city-search');
    assert((await a.page.locator('#my-city').innerText()) === city, 'Cancel in the city search changed the city');
    await a.page.keyboard.press('Escape');
    await unseen(a.page, open);
    t.step('the setting holds after the card is opened again');
    await openMe(a.page, 'My card');
    assert(!(await a.page.locator(`${open} .switch-row`, { hasText: 'Read receipts' }).locator('input').isChecked()), 'Read receipts came back on');
    await a.page.keyboard.press('Escape');
    t.step('Account: Close closes it');
    await openMe(a.page, 'Account');
    await a.page.locator(`${open} .sheet-item`, { hasText: /^Close$/ }).click();
    await unseen(a.page, open);
    t.step('Change password with a wrong current password is refused; typing lets it be sent again');
    a.expectHttpError('/me/password');
    let sent = 0;
    a.page.on('request', (r) => { if (r.method() !== 'GET' && r.url().includes('password')) sent++; });
    await openMe(a.page, 'Account');
    await a.page.locator(`${open} .sheet-item`, { hasText: 'Change password' }).click();
    const fields = a.page.locator(`${open} form input[type=password]`);
    await fields.nth(0).fill('not-my-password');
    await fields.nth(1).fill('a-new-password-1');
    await a.page.locator(`${open} form button[type=submit]`).click();
    await until(() => sent === 1, 'the first send');
    await seen(a.page, '#toasts .toast.bad');
    await fields.nth(0).fill('still-not-my-password');
    await a.page.locator(`${open} form button[type=submit]`).click();
    await until(() => sent === 2, 'a second send after typing');
    t.step('Cancel closes the form; the old password still signs in');
    await a.page.locator(`${open} form button`, { hasText: /^Cancel$/ }).click();
    await unseen(a.page, open);
    const login = await a.api('POST', '/auth/login', { email: a.email, password: a.password, accept_terms: true });
    assert(login.status === 200, `the old password got ${login.status} after a cancelled change`);
  }),

  test('nickname: Cancel changes nothing; a private chat hides when the window loses focus', ['PERSON-24', 'CHATS-18'], async (t) => {
    const a = await t.person({ label: 'Can' });
    const b = await t.person({ label: 'Cab' });
    await openDoor(a, b, a.user, b.user);
    t.step('Cancel on the nickname sheet keeps the real name and opens nothing');
    await openProfile(a.page, b.user.id);
    await a.page.click(`[data-key="nickname-${b.user.id}"]`);
    await a.page.fill('dialog[open] input[name=nickname]', 'Never saved');
    await a.page.locator('dialog[open] .actions button', { hasText: /^Cancel$/ }).click();
    await unseen(a.page, 'dialog[open]');
    const kept = await a.page.evaluate((me) => localStorage.getItem(`drift.nicknames.${me}`), a.user.id);
    assert(!kept || !kept.includes('Never saved'), `Cancel saved the nickname: ${kept}`);
    assert(!(await a.page.locator('body', { hasText: 'Never saved' }).count()), 'the cancelled nickname shows on the page');
    t.step('the window loses focus: the chat hides; focus comes back: it shows');
    await openChatFromList(a.page, b.user.id);
    await a.page.evaluate(() => window.dispatchEvent(new Event('blur')));
    await seen(a.page, 'body[data-away]');
    const blur = await a.page.locator('.bubbles-wrap .bubbles').evaluate((el) => getComputedStyle(el).filter);
    assert(blur.includes('blur'), `the messages are not hidden while away: filter ${blur}`);
    await a.page.bringToFront();
    await a.page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await unseen(a.page, 'body[data-away]');
  }),

  test('account: a password changed while the page still makes its device signals reconnects with the new login', ['CONN-20'], async (t) => {
    const m = await t.person({ label: 'Sig', kind: 'member' });
    m.expectHttpError('/ws');
    // The device signals take half a minute, so every connect waits its
    // full time for them, as on a slow phone just after the page loads.
    await m.ctx.addInitScript(() => {
      const digest = crypto.subtle.digest.bind(crypto.subtle);
      crypto.subtle.digest = (...args) => new Promise((done) => { setTimeout(() => done(digest(...args)), 30000); });
    });
    await m.page.reload();
    await waitLive(m.page);
    // The server closes every socket as it changes the password; its answer,
    // with the new login, is held back a little, as on a slow network, so it
    // lands while the page's reconnect is waiting for the signals.
    await m.page.route('**/me/password', async (route) => {
      const answer = await route.fetch();
      await new Promise((done) => { setTimeout(done, 1200); });
      await route.fulfill({ response: answer });
    });
    const hellos = await helloCount(m.page);
    await openMe(m.page, 'Account');
    await m.page.locator('dialog[open] .sheet-item', { hasText: 'Change password' }).click();
    await m.page.fill(`${sheet} input[autocomplete="current-password"]`, m.password);
    await m.page.fill(`${sheet} input[autocomplete="new-password"]`, 'a new pw for the wait');
    await m.page.locator(`${sheet} button[type=submit]`).click();
    await toastSeen(m.page, 'Password changed.');
    await waitLive(m.page, hellos);
    const tokenInUse = await m.page.evaluate(() => new URL(window.__e2e.sockets.at(-1).url).searchParams.get('token'));
    assert(tokenInUse === await m.page.evaluate(() => localStorage.getItem('drift.token')), 'the socket did not use the new login');
  }),
];
