// The control panel, against canned /admin/* answers (lib/fake-desk.mjs),
// so each test starts as a moderator or an admin with known reports, words
// and log rows; the page itself is the real one, served by the real server.
// Real staff sign-in, against the real server, is in 13-staff.mjs.

import { assert, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { deliverFakeFrame, deskMain, installFakeDesk, onFakeDesk } from '../lib/fake-desk.mjs';
import { leaveDrift, openMe, showSide } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const deskTab = (page, label) => page.locator('.desk nav button', { hasText: label }).click();

async function staff(t, label, role = 'admin', path = '/#desk') {
  const p = await t.person({ label, kind: 'visitor' });
  const d = await installFakeDesk(p, role);
  await p.page.goto(path);
  return { p, d };
}

const row = (page, text) => page.locator(`${deskMain} .table > *`, { hasText: text }).first();

export default [
  test('desk: in and out, and only for staff', onFakeDesk([
    'SCREEN-3', 'SCREEN-10', 'SCREEN-12', 'SCREEN-13', 'DESK-1', 'DESK-2', 'DESK-3', 'DESK-4', 'DESK-20', 'PERSON-8',
  ]), async (t) => {
    const { p } = await staff(t, 'Uli', 'moderator', '/');
    await showSide(p.page, 'Tonight');
    await seen(p.page, '.tonight-head');
    t.step('a card offers staff actions');
    await p.page.click('[data-key="card-10"]');
    await p.page.locator('dialog[open] .mod-box button', { hasText: 'Kick' }).click();
    await toastSeen(p.page, 'maya was removed from the chat.');
    await openMe(p.page, 'Control panel');
    await seen(p.page, '.overview .tiles');
    assert(!(await p.page.locator('.desk nav button', { hasText: 'Staff' }).count()), 'a moderator sees the Staff tab');
    await p.page.locator('.topbar button', { hasText: 'Back to chat' }).click();
    await seen(p.page, '#stage');
    await p.page.goto('/#desk');
    await seen(p.page, '.overview .tiles');
    await leaveDrift(p.page);
    await seen(p.page, 'form.make-card .error-text', { text: 'You left the room.' });
    t.step('not staff: #desk shows the room');
    const { p: user } = await staff(t, 'Val', 'user');
    await seen(user.page, '#stage');
    assert(!(await user.page.locator('.desk').count()), 'a non-staff user got the desk');
  }),

  test('card sheet: staff see Unmute in place of Mute on someone muted', onFakeDesk(['PERSON-12']), async (t) => {
    const { p, d } = await staff(t, 'Ari', 'moderator', '/');
    p.expectHttpError('/admin/mutes');
    await showSide(p.page, 'Tonight');
    await seen(p.page, '.tonight-head');
    const openCard = (id) => p.page.click(`[data-key="card-${id}"]`);
    const onSheet = (selector) => `dialog[open] .mod-box ${selector}`;
    t.step('Mute waits, off, for the list of who is muted');
    let answer;
    const held = new Promise((resolve) => { answer = resolve; });
    await p.page.route('**/admin/mutes', async (route) => { await held; await route.fallback(); });
    await openCard(10);
    await seen(p.page, onSheet('button[disabled][aria-busy="true"]'), { text: 'Mute 30 min' });
    answer();
    await p.page.click(onSheet('[data-key="mute-10"]'));
    await toastSeen(p.page, 'maya is muted for 30 minutes.');
    await p.page.unroute('**/admin/mutes');
    t.step('the next open says until when, with Unmute in place of Mute');
    await openCard(10);
    await seen(p.page, onSheet('.muted-until'), { text: 'Muted until' });
    assert(!(await p.page.locator(onSheet('[data-key="mute-10"]')).count()), 'Mute showed beside Unmute');
    await p.page.click(onSheet('[data-key="unmute-10"]'));
    await toastSeen(p.page, 'maya can write again.');
    assert(d.requests.includes('POST /admin/users/10/unmute'), 'Unmute sent nothing');
    t.step('unmuted: the card offers Mute again');
    await openCard(10);
    await seen(p.page, onSheet('[data-key="mute-10"]'));
    await p.page.keyboard.press('Escape');
    await unseen(p.page, 'dialog[open]');
    t.step('a mute given somewhere else shows too');
    d.mutes.push({ user_id: 11, until: new Date(Date.now() + 20 * 60_000).toISOString() });
    await openCard(11);
    await seen(p.page, onSheet('[data-key="unmute-11"]'));
    await p.page.keyboard.press('Escape');
    await unseen(p.page, 'dialog[open]');
    t.step('the list fails to load: a toast says so, and Mute shows');
    d.fail = { '/admin/mutes': 500 };
    await openCard(12);
    await toastSeen(p.page, 'Could not load who is muted.');
    await seen(p.page, onSheet('[data-key="mute-12"]'));
  }),

  test('desk: pages load, come up empty, fail and try again', onFakeDesk([
    'DESK-5', 'DESK-6', 'DESK-7', 'DESK-8',
  ]), async (t) => {
    const { p, d } = await staff(t, 'Wim');
    p.expectHttpError('/admin/');
    await seen(p.page, '.overview .tiles');
    t.step('empty pages say why');
    d.fail = { '/admin/reports': 'empty', '/admin/words': 'empty', '/admin/audit': 'empty' };
    await deskTab(p.page, 'Reports');
    await seen(p.page, deskMain, { text: 'Nothing waiting. Quiet night.' });
    await deskTab(p.page, 'Banned words');
    await seen(p.page, deskMain, { text: 'No banned words yet. Add one above.' });
    await deskTab(p.page, 'Audit log');
    await seen(p.page, deskMain, { text: 'Nothing has been done yet.' });
    t.step('a failed page says why and offers Try again');
    d.fail = { '/admin/reports': 500 };
    await deskTab(p.page, 'Reports');
    await seen(p.page, `${deskMain} .error-state`, { text: 'Could not load reports.' });
    d.fail = {};
    await p.page.locator(`${deskMain} .error-state button`, { hasText: 'Try again' }).click();
    await seen(p.page, `${deskMain} .report`);
    t.step('the overview keeps its numbers when a refresh fails');
    await deskTab(p.page, 'Overview');
    await seen(p.page, '.overview .tiles');
    d.fail = { '/admin/overview': 500 };
    await seen(p.page, '.desk-head', { text: 'Could not refresh. Showing numbers from', timeout: 20000 });
    await seen(p.page, '.overview .tiles');
  }, { timeout: 60000 }),

  test('desk: act on reports, with a confirm before a ban', onFakeDesk([
    'DESK-9', 'DESK-10', 'DESK-11', 'DESK-12', 'DESK-13', 'DESK-14', 'DESK-47',
  ]), async (t) => {
    const { p, d } = await staff(t, 'Xan');
    p.expectHttpError('/admin/');
    await deskTab(p.page, 'Reports');
    const report = (text) => p.page.locator(`${deskMain} .report`, { hasText: text });
    await seen(p.page, `${deskMain} .report`, { text: 'buy now' });
    t.step('the most urgent first: harassment (25 min) above an older spam report (50 min)');
    await seen(p.page, `${deskMain} .report:first-of-type .reason`, { text: 'Harassment' });
    const waited = await report('buy now').locator('.top').textContent();
    assert(/Waiting [0-9]+ min/.test(waited) && !waited.includes('over the'), `waiting label: ${waited}`);
    t.step('a ban asks first; Cancel sends nothing');
    await report('kit').locator('button', { hasText: 'Ban 24h' }).first().click();
    await seen(p.page, 'dialog[open]', { text: 'Ban kit for 24 hours?' });
    const before = d.requests.length;
    await p.page.locator('dialog[open] button', { hasText: 'Cancel' }).click();
    await unseen(p.page, 'dialog[open]');
    assert(d.requests.length === before, 'Cancel still sent the ban');
    t.step('a failed action keeps the page');
    d.fail = { '/admin/users/12/mute': 500 };
    await report('kit').locator('button', { hasText: 'Mute 30 min' }).click();
    await toastSeen(p.page, 'Something went wrong on our side');
    await seen(p.page, `${deskMain} .report`, { text: 'kit' });
    d.fail = {};
    t.step('the ban goes through after the confirm');
    await report('kit').locator('button', { hasText: 'Ban 24h' }).first().click();
    await p.page.locator('dialog[open] button.danger', { hasText: 'Ban kit' }).click();
    await toastSeen(p.page, 'kit is banned for 24 hours.');
    await until(async () => !(await report('kit').count()), 'the report on kit to go');
    t.step('remove a message, dismiss a report');
    d.reports.push({ ...d.reports[0], id: 2, target_id: 78, evidence: { message: { id: 78, room_id: 1, sender_id: 11, sender_name: 'rahul', body: 'dismiss me' } } });
    await report('buy now').locator('button', { hasText: 'Remove message' }).click();
    await toastSeen(p.page, 'Message removed.');
    await report('dismiss me').locator('button', { hasText: 'Dismiss report' }).click();
    await toastSeen(p.page, 'Report dismissed.');
    await seen(p.page, deskMain, { text: 'Nothing waiting. Quiet night.' });
  }),

  test('desk: a report about a deleted account offers Remove and Ban, not Mute or Kick; an erased one only Dismiss; the audit log names deletes', onFakeDesk([
    'DESK-49', 'DESK-50', 'DESK-51',
  ]), async (t) => {
    const { p, d } = await staff(t, 'Zoe');
    const deletedAt = new Date(Date.now() - 6 * 86400000).toISOString();
    const about = { reporter_id: 11, reason: 'scam', note: '', status: 'open', created_at: new Date().toISOString() };
    const ofDeleted = { ...about, target_user_id: 40, target_deleted_at: deletedAt };
    d.reports = [
      { ...ofDeleted, id: 5, target_type: 'message', target_id: 81, evidence: { message: { id: 81, room_id: 1, sender_id: 40, sender_name: 'gone_guy', body: 'send me money' } } },
      // The server keeps a photo an open report needs when its owner
      // deletes the account (F62), so Remove photo still works.
      { ...ofDeleted, id: 6, target_type: 'media', target_id: 82, evidence: { image: { id: 82, owner_id: 40, url: '/media/own/82/full' } } },
      // Erased for good: the row is gone, and its lines and images went with it.
      { ...about, id: 7, target_type: 'media', target_id: 83, target_user_id: null, evidence: { image: { id: 83, owner_id: 41, url: '/media/own/83/full' } } },
    ];
    d.audit.unshift(
      { id: 8, actor_id: 40, actor_name: 'gone_guy', action: 'delete_account', target_user_id: 40, target_name: 'gone_guy', created_at: deletedAt },
      { id: 9, actor_id: 41, actor_name: 'back_again', action: 'restore_account', target_user_id: 41, target_name: 'back_again', created_at: new Date().toISOString() });
    await deskTab(p.page, 'Reports');
    const report = (text) => p.page.locator(`${deskMain} .report`, { hasText: text });
    const buttonsOn = (text) => report(text).locator('.report-actions button').allInnerTexts();
    const day = await p.page.evaluate((at) => new Date(at).toLocaleDateString([], { day: 'numeric', month: 'long', year: 'numeric' }), deletedAt);
    t.step('a deleted account can come back: Remove and Ban stay, and the card says why Mute and Kick are gone');
    await seen(report('send me money'), '.fine', { text: `Deleted by its owner on ${day}. They can sign in to bring it back, so what you do here still counts.` });
    for (const [text, remove] of [['send me money', 'Remove message'], ['Photo #82', 'Remove photo']]) {
      const buttons = await buttonsOn(text);
      assert(buttons.includes(remove) && buttons.some((b) => b.includes('Ban 24h')) && !buttons.some((b) => /Mute|Kick/.test(b)),
        `buttons on a deleted account's report "${text}": ${buttons}`);
    }
    await report('Photo #82').locator('button', { hasText: 'Remove photo' }).click();
    await toastSeen(p.page, 'Photo removed.');
    t.step('an erased account took its lines and images with it: only the report can be closed');
    await seen(report('Photo #83'), '.fine', { text: 'This account no longer exists, so only the report can be closed.' });
    const left = await buttonsOn('Photo #83');
    assert(left.length === 1 && left[0] === 'Dismiss report', `buttons on an erased account's report: ${left}`);
    t.step('the audit log names a delete and a bring-back');
    await deskTab(p.page, 'Audit log');
    await seen(row(p.page, 'gone_guy'), '.tag', { text: 'Deleted account' });
    await seen(row(p.page, 'back_again'), '.tag', { text: 'Brought account back' });
  }),

  test('desk: people, banned words, staff and the audit log', onFakeDesk([
    'DESK-15', 'DESK-16', 'DESK-17', 'DESK-18', 'DESK-19', 'DESK-21', 'DESK-22', 'DESK-23', 'DESK-24', 'DESK-31', 'DESK-33',
  ]), async (t) => {
    const { p } = await staff(t, 'Yul');
    p.expectHttpError('/admin/words');
    await deskTab(p.page, 'People online');
    await seen(p.page, `${deskMain} .table`, { text: 'rahul' });
    t.step('possible ban evasion: listed above, marked on the row, strength said');
    await seen(p.page, `${deskMain} .evasion`, { text: 'Possible ban evasion (2)' });
    await seen(p.page, `${deskMain} .evasion li`, { text: 'lookalike · Similar device to banned troll' });
    await seen(row(p.page, 'kit'), '.evasion-tag', { text: 'Same browser as banned troll' });
    assert(!(await row(p.page, 'maya').locator('.evasion-tag').count()), 'maya is marked');
    t.step('karma: score and band on each row, why in the title');
    await seen(row(p.page, 'kit'), '.karma-tag.low', { text: 'Karma -35 · low' });
    await seen(row(p.page, 'rahul'), '.karma-tag.trusted', { text: 'Karma 60 · trusted' });
    const why = await row(p.page, 'kit').locator('.karma-tag').getAttribute('title');
    assert(why.startsWith('-30 muted for spam (2)'), `karma reasons: ${why}`);
    await p.page.fill(`${deskMain} input[type=search]`, 'nobody-like-this');
    await seen(p.page, deskMain, { text: 'Nobody online has a name with "nobody-like-this" in it.' });
    await p.page.fill(`${deskMain} input[type=search]`, '');
    t.step('mute and unmute');
    await row(p.page, 'maya').locator('button', { hasText: 'Mute 30 min' }).click();
    await toastSeen(p.page, 'maya is muted for 30 minutes.');
    await seen(p.page, `${deskMain} .table > *`, { text: 'Muted until' });
    await row(p.page, 'maya').locator('button', { hasText: 'Unmute' }).click();
    await toastSeen(p.page, 'maya can write again.');
    await seen(p.page, `${deskMain} .table > *:has-text("maya") button`, { text: 'Mute 30 min' });
    await row(p.page, 'rahul').locator('button', { hasText: 'Kick' }).click();
    await toastSeen(p.page, 'rahul was removed from the chat.');
    await until(async () => !(await row(p.page, 'rahul').count()), 'rahul to leave the list');
    t.step('banned words');
    await deskTab(p.page, 'Banned words');
    await seen(p.page, `${deskMain} .table`, { text: 'badword' });
    await p.page.locator(`${deskMain} .word-form button`, { hasText: 'Add word' }).click();
    await seen(p.page, '#toasts .toast.bad', { text: 'Type a word or phrase first.' });
    await p.page.fill(`${deskMain} .word-form input`, 'two words');
    await p.page.locator(`${deskMain} .word-form button`, { hasText: 'Add word' }).click();
    await seen(p.page, '#toasts .toast.bad', { text: 'A phrase can only be blocked.' });
    await p.page.fill(`${deskMain} .word-form input`, 'badword');
    await p.page.locator(`${deskMain} .word-form button`, { hasText: 'Add word' }).click();
    await seen(p.page, '#toasts .toast.bad', { text: 'That word is already on the list.' });
    await p.page.fill(`${deskMain} .word-form input`, 'newword');
    await p.page.locator(`${deskMain} .word-form button`, { hasText: 'Add word' }).click();
    await toastSeen(p.page, '"newword" added.');
    await seen(p.page, `${deskMain} .table`, { text: 'newword' });
    await p.page.locator(`${deskMain} button[aria-label='Remove "newword"']`).click();
    await toastSeen(p.page, '"newword" removed.');
    await never(() => row(p.page, 'newword').count(), 'the removed word stayed', 800);
    t.step('staff');
    await deskTab(p.page, 'Staff');
    await row(p.page, 'mod_dana').locator('button', { hasText: 'Make admin' }).click();
    await p.page.locator('dialog[open] button.danger', { hasText: 'Make admin' }).click();
    await toastSeen(p.page, 'mod_dana is now an admin.');
    t.step('audit: unban');
    await deskTab(p.page, 'Audit log');
    await row(p.page, 'troll').locator('button', { hasText: 'Unban' }).click();
    await toastSeen(p.page, 'troll is no longer banned.');
  }),

  test('desk: two of the print\'s three parts read as a partly similar device', onFakeDesk(['DESK-55']), async (t) => {
    const { p, d } = await staff(t, 'Uma', 'moderator');
    d.evasion.push({ user_id: 48, name: 'cousin', last_seen: new Date().toISOString(), signal: 'parts',
      banned_user_id: 30, banned_name: 'troll', banned_until: '9999-12-31T00:00:00Z' });
    await deskTab(p.page, 'People online');
    const cousin = p.page.locator(`${deskMain} .evasion li`, { hasText: 'cousin' });
    await seen(cousin, ':scope', { text: 'cousin · Partly similar device to banned troll' });
    assert(!(await cousin.locator('button').count()), 'a hint that is not a ban offered a ban');
  }),

  test('desk: the same render print alone reads as a hint (finding F129)', onFakeDesk(['DESK-59']), async (t) => {
    const { p, d } = await staff(t, 'Una', 'moderator');
    d.evasion.push({ user_id: 49, name: 'twinphone', last_seen: new Date().toISOString(), signal: 'render',
      banned_user_id: 30, banned_name: 'troll', banned_until: '9999-12-31T00:00:00Z' });
    await deskTab(p.page, 'People online');
    const twin = p.page.locator(`${deskMain} .evasion li`, { hasText: 'twinphone' });
    await seen(twin, ':scope', { text: 'twinphone · Draws like the device of banned troll' });
    assert(!(await twin.locator('button').count()), 'a hint that is not a ban offered a ban');
  }),

  test('desk: an automatic ban on a similar device is listed and can get the full ban', onFakeDesk(['DESK-48']), async (t) => {
    const { p, d } = await staff(t, 'Vic', 'moderator');
    const inMinutes = (n) => new Date(Date.now() + n * 60_000).toISOString();
    // Drift banned these three by itself, for at most 7 days: twin matched
    // a permanent ban, echo a 30-day one, shadow one that ends sooner.
    const autoBanned = { last_seen: inMinutes(-10), signal: 'print', until: inMinutes(7 * 1440) };
    d.evasion.push(
      { ...autoBanned, user_id: 45, name: 'twin', banned_user_id: 30, banned_name: 'troll', banned_until: '9999-12-31T00:00:00Z' },
      { ...autoBanned, user_id: 46, name: 'echo', banned_user_id: 31, banned_name: 'spammer', banned_until: inMinutes(30 * 1440) },
      { ...autoBanned, user_id: 47, name: 'shadow', banned_user_id: 32, banned_name: 'flooder', until: inMinutes(180), banned_until: inMinutes(180) },
    );
    await deskTab(p.page, 'People online');
    const item = (name) => p.page.locator(`${deskMain} .evasion li`, { hasText: name });
    const banLikeButton = (name) => item(name).locator('button', { hasText: 'Same ban as' });
    const bansSent = () => d.requests.filter((r) => /^POST \/admin\/users\/\d+\/ban$/.test(r)).length;
    t.step('each automatic ban says until when; only a shorter one than the ban it matched offers more');
    await seen(p.page, `${deskMain} .evasion`, { text: 'Possible ban evasion (5)' });
    for (const name of ['twin', 'echo', 'shadow']) {
      const text = await item(name).textContent();
      assert(text.includes(`${name} · Similar device to banned`) && text.includes('banned automatically until'), `${name}: ${text}`);
    }
    await seen(item('twin'), 'button', { text: 'Same ban as troll' });
    await seen(item('echo'), 'button', { text: 'Same ban as spammer' });
    assert(!(await banLikeButton('shadow').count()), 'a ban as long as the one it matched offered more');
    assert(!(await item('lookalike').locator('button').count()), 'a hint that is not a ban offered a ban');
    assert(!(await item('lookalike').textContent()).includes('banned automatically'), 'a hint said it was banned');
    t.step('it asks first; Cancel sends nothing');
    await banLikeButton('twin').click();
    await seen(p.page, 'dialog[open]', { text: 'Give twin the same ban as troll?' });
    const before = bansSent();
    await p.page.locator('dialog[open] button', { hasText: 'Cancel' }).click();
    await unseen(p.page, 'dialog[open]');
    assert(bansSent() === before, 'Cancel still sent the ban');
    t.step('confirmed: a permanent ban stays permanent, and the row leaves the box');
    await banLikeButton('twin').click();
    await p.page.locator('dialog[open] button.danger', { hasText: 'Ban twin' }).click();
    await toastSeen(p.page, 'twin now has the same ban as troll.');
    const forTwin = d.bans.at(-1);
    assert(forTwin.user_id === 45 && forTwin.permanent === true && forTwin.minutes === undefined && forTwin.ip === false, `ban sent: ${JSON.stringify(forTwin)}`);
    await seen(p.page, `${deskMain} .evasion`, { text: 'Possible ban evasion (4)' });
    assert(!(await item('twin').count()), 'twin is still in the box');
    t.step('a timed ban is copied in minutes, to the end of the one it matched');
    await banLikeButton('echo').click();
    await p.page.locator('dialog[open] button.danger', { hasText: 'Ban echo' }).click();
    await toastSeen(p.page, 'echo now has the same ban as spammer.');
    const forEcho = d.bans.at(-1);
    assert(forEcho.user_id === 46 && !forEcho.permanent && forEcho.minutes > 30 * 1440 - 10 && forEcho.minutes <= 30 * 1440, `ban sent: ${JSON.stringify(forEcho)}`);
    await seen(p.page, `${deskMain} .evasion`, { text: 'Possible ban evasion (3)' });
  }),

  test('desk: a second tab takes over from the desk', onFakeDesk(['SESSION-8', 'SCREEN-16', 'SCREEN-17']), async (t) => {
    const { p } = await staff(t, 'Zoe');
    await seen(p.page, '.overview .tiles');
    const tab2 = await p.newTab();
    await tab2.goto('/');
    await seen(tab2, '#stage');
    await seen(p.page, '.enter-main .hero p', { text: 'Drift is open in another tab.' });
    await p.page.locator('button', { hasText: 'Use here' }).click();
    await seen(p.page, '.overview .tiles');
  }),

  test('desk: tabs, a reported photo, See messages, Ban 24h on a row, and a new staff account', onFakeDesk([
    'DESK-61', 'DESK-62', 'DESK-63', 'DESK-64', 'DESK-65', 'DESK-66', 'DESK-67', 'DESK-68',
  ]), async (t) => {
    const { p, d } = await staff(t, 'Zoe');
    p.expectHttpError('/admin/evidence');
    d.reports.push({
      id: 9, reporter_id: 11, target_type: 'media', target_id: 55, target_user_id: 12, reason: 'nudity', note: '',
      evidence: { message: { id: 55, sender_id: 12, sender_name: 'kit', recipient_id: 11, body: '' }, image: { url: '/admin/evidence/55.png' } },
      status: 'open', created_at: new Date().toISOString(),
    });
    const photoReport = p.page.locator(`${deskMain} article.report`, { has: p.page.locator('.reported-image') });

    t.step('a tab press shows that page and marks the tab');
    await deskTab(p.page, 'Reports');
    await seen(p.page, '.desk nav button[aria-current="page"]', { text: 'Reports' });
    assert((await p.page.locator('.desk nav button[aria-current="page"]').count()) === 1, 'two desk tabs are marked');
    await seen(p.page, deskMain, { text: 'buy now' });

    t.step('Show the photo: a file that is gone says why; then it shows in the card');
    d.evidenceDown = true;
    await photoReport.locator('button', { hasText: 'Show the photo' }).click();
    await seen(p.page, '#toasts .toast.bad');
    d.evidenceDown = false;
    await photoReport.locator('button', { hasText: 'Show the photo' }).click();
    await seen(p.page, `${deskMain} .reported-image img[alt="The reported photo"]`);

    t.step('Mute 30 min on the report: said, and the report stays');
    await photoReport.locator('.report-actions button', { hasText: 'Mute 30 min' }).click();
    await toastSeen(p.page, 'kit is muted for 30 minutes.');
    await seen(p.page, `${deskMain} .reported-image`);

    t.step('Remove photo: the report goes with the photo');
    await photoReport.locator('.report-actions button', { hasText: 'Remove photo' }).click();
    await until(async () => !(await p.page.locator(`${deskMain} .reported-image`).count()), 'the photo report to go');
    assert(d.requests.includes('POST /admin/media/55/remove'), `Remove photo sent ${d.requests.filter((r) => r.includes('media')).join(', ') || 'nothing'}`);

    t.step('See messages: Private or Room before each line; words when there are none');
    await deskTab(p.page, 'People online');
    await row(p.page, 'maya').locator('button', { hasText: 'See messages' }).click();
    await seen(p.page, 'dialog[open] h3', { text: 'Recent messages from maya' });
    await seen(p.page, 'dialog[open] .message-list li', { text: 'Room buy now' });
    await seen(p.page, 'dialog[open] .message-list li', { text: 'Private psst, a deal' });
    await p.page.locator('dialog[open] .actions button', { hasText: 'Close' }).click();
    await unseen(p.page, 'dialog[open]');
    await row(p.page, 'rahul').locator('button', { hasText: 'See messages' }).click();
    await seen(p.page, 'dialog[open]', { text: 'rahul has not written anything we still keep.' });
    await p.page.locator('dialog[open] .actions button', { hasText: 'Close' }).click();

    t.step('Ban 24h on a row asks first; on confirm they leave the list');
    await row(p.page, 'rahul').locator('button', { hasText: 'Ban 24h' }).click();
    await seen(p.page, 'dialog[open] button.danger');
    assert(await row(p.page, 'rahul').count(), 'rahul was banned before the confirm');
    await p.page.locator('dialog[open] button.danger').click();
    await toastSeen(p.page, 'rahul is banned for 24 hours.');
    await until(async () => !(await row(p.page, 'rahul').count()), 'rahul to leave the list');
    assert(d.bans.some((b) => b.user_id === 11 && b.ip === false), `the ban sent: ${JSON.stringify(d.bans)}`);

    t.step('a staff account is made with the gender and role picked');
    await deskTab(p.page, 'Staff');
    const form = `${deskMain} form.staff-form`;
    await p.page.fill(`${form} [name=name]`, 'mod_new');
    await p.page.fill(`${form} [name=age]`, '33');
    await p.page.locator(`${form} .chips[aria-label="Gender"] .chip[data-v="male"]`).click();
    await p.page.fill(`${form} [name=email]`, 'new@example.test');
    await p.page.fill(`${form} [name=password]`, 'a-temporary-pass');
    await p.page.locator(`${form} .chips[aria-label="Role"] .chip[data-v="admin"]`).click();
    await p.page.locator(`${form} button[type=submit]`).click();
    await toastSeen(p.page, 'Staff account for mod_new created.');
    await seen(p.page, `${deskMain} .table`, { text: 'mod_new' });
    assert(d.staffMade?.role === 'admin' && d.staffMade?.gender === 'male' && d.staffMade?.age === 33, `the staff account sent: ${JSON.stringify({ ...d.staffMade, password: 'hidden' })}`);
  }),

  test('desk: the bin on a room line removes it, says so, and the line goes when the server says', onFakeDesk(['FEED-12']), async (t) => {
    const { p, d } = await staff(t, 'Bin', 'moderator', '/');
    await showSide(p.page, 'Lounge');
    const line = '#feed .line[data-id="31337"]';
    await deliverFakeFrame(p.page, { type: 'chat', id: 31337, room_id: 1, sender_id: 10, name: 'maya', content: 'a line a moderator removes', ts: Math.floor(Date.now() / 1000) });
    await seen(p.page, line, { text: 'a line a moderator removes' });
    await p.page.locator(`${line} .acts button[aria-label="Remove"]`).click({ force: true });
    await toastSeen(p.page, 'Message removed.');
    assert(d.requests.includes('POST /admin/messages/31337/remove'), `the bin sent ${d.requests.filter((r) => r.includes('messages')).join(', ') || 'nothing'}`);
    await deliverFakeFrame(p.page, { type: 'removed', message_id: 31337 });
    await unseen(p.page, line);
  }),
];
