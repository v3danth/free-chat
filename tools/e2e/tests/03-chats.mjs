// Private chats: knocking, the knock toast, passing, the chats list,
// reloads, and someone leaving. Two browsers (or a browser and a bot) walk
// the CHAT machine from both sides.

import { assert, clearToasts, never, readable, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  cardOf, dropSocket, enterWithToken, helloCount, knock, leaveDrift, openChatFromList, openChatWith, openDoor, openLeave, openMe, phaseOf, sendRaw, showSide, waitLive,
  waitPhase, writeInChat,
} from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const knockToast = (page, name) => toastSeen(page, `${name} knocked`);
const seeKnock = (page, name) => page.locator('#toasts .toast', { hasText: name }).locator('.toast-act', { hasText: 'See' }).click();
const chatsCount = '.main-tabs .tab:visible .badge';

export default [
  test('chats: a knock, the toast, See, and the door opens on both sides', [
    'CHATS-1', 'CHATS-2', 'CHATS-5', 'CHATS-6', 'CHATS-8', 'CHATS-9', 'CHATS-11', 'CHAT-1', 'CHAT-2', 'CHAT-5', 'CHAT-9', 'CHAT-12',
    'CHAT-13', 'KNOCK-1', 'KNOCK-2', 'KNOCK-3', 'PEOPLE-8',
  ], async (t) => {
    const a = await t.person({ label: 'Amy' });
    const b = await t.person({ label: 'Ben', card: { gender: 'male' } });
    t.step('no chats yet, with the way to Tonight');
    await showSide(b.page, 'Chats');
    await seen(b.page, '#side .empty', { text: 'No chats yet' });
    await b.page.locator('#side .empty button', { hasText: 'Go to Tonight' }).click();
    await seen(b.page, '.tonight-head');
    await showSide(b.page, 'Lounge');
    t.step('A knocks; one knock until they reply');
    await knock(a.page, b.user.id, 'knock knock from amy');
    assert(await a.page.locator('#dm-input').isDisabled(), 'the box is open after a knock');
    await seen(a.page, '.knock-panel', { text: `You can write more once ${b.name} replies.` });
    await sendRaw(a.page, { type: 'dm', to: b.user.id, content: 'a second message' });
    await toastSeen(a.page, 'wait for them to reply before sending more');
    t.step('B gets one toast and a count on Chats, and opens the knock with See');
    await knockToast(b.page, a.name);
    await seen(b.page, chatsCount, { text: '1' });
    await seeKnock(b.page, a.name);
    await waitPhase(b.page, a.user.id, 'incoming');
    await seen(b.page, '.knock-msg', { text: 'knock knock from amy' });
    await writeInChat(b.page, 'come in, amy');
    await waitPhase(b.page, a.user.id, 'open');
    await waitPhase(a.page, b.user.id, 'open');
    await seen(a.page, '.door-banner', { text: 'You are talking now.' });
    t.step('gender colour only inside an open chat');
    await seen(a.page, `.convo[data-peer="${b.user.id}"] .convo-head .who-name[data-gender="male"]`);
    t.step('messages flow; unread counts while the chat is not on screen');
    await writeInChat(a.page, 'thanks ben');
    await seen(b.page, '.bubbles .msg .bubble', { text: 'thanks ben' });
    await b.page.locator('.convo-head button[aria-label="Back"]').click();
    await seen(b.page, '#side .convo .empty', { text: 'Pick a chat on the left.' });
    await showSide(b.page, 'Tonight');
    await writeInChat(a.page, 'are you there');
    await seen(b.page, chatsCount, { text: '1' });
    await openChatFromList(b.page, a.user.id);
    await seen(b.page, '.bubbles .msg .bubble', { text: 'are you there' });
    await unseen(b.page, chatsCount);
  }),

  test('chats: Pass on a knock; a second knock is refused', [
    'KNOCK-4', 'CHAT-6', 'CHAT-10', 'CHAT-15', 'CHAT-16', 'CHATS-7', 'KNOCK-6',
  ], async (t) => {
    const a = await t.person({ label: 'Cal' });
    const b = await t.person({ label: 'Dot' });
    await knock(a.page, b.user.id, 'hi dot, from cal');
    await knockToast(b.page, a.name);
    await seeKnock(b.page, a.name);
    t.step('Pass can be undone: the knock leaves the list, the knocker hears nothing, Undo brings it back');
    await b.page.locator('.knock-panel button', { hasText: 'Pass' }).click();
    await seen(b.page, '#toasts .toast', { text: `Passed on ${a.name}.` });
    // The toast counts down the undo time.
    const left = async () => Number((await b.page.locator('#toasts .toast', { hasText: 'Passed on' }).textContent()).match(/(\d+)s to undo/)?.[1]);
    const first = await left();
    await b.page.waitForTimeout(2100);
    const later = await left();
    assert(first >= 28 && later <= first - 1, `countdown ${first} then ${later}`);
    await showSide(b.page, 'Chats');
    await never(() => b.page.locator(`.convo-item[data-peer="${a.user.id}"]`).count(), 'a passed knock stayed in the list', 500);
    await b.page.locator('#toasts .toast', { hasText: 'Passed on' }).locator('.toast-act', { hasText: 'Undo' }).click();
    await seen(b.page, `.convo-item[data-peer="${a.user.id}"]`);
    await never(async () => (await a.page.locator(`.convo[data-peer="${b.user.id}"][data-phase="declined"]`).count()) > 0, 'an undone pass reached the knocker', 9000);
    t.step('Pass again and let it go: after the undo time the knocker sees it');
    await openChatFromList(b.page, a.user.id);
    await b.page.locator('.knock-panel button', { hasText: 'Pass' }).click();
    t.step('the knocker sees it was passed and cannot knock again');
    await seen(a.page, `.convo[data-peer="${b.user.id}"][data-phase="declined"]`, { timeout: 35000 });
    await seen(a.page, '.composer.ended', { text: `${b.name} passed on this chat.` });
    await sendRaw(a.page, { type: 'dm', to: b.user.id, content: 'please?' });
    await toastSeen(a.page, 'they passed on this chat');
    t.step('the one who passed may knock; declined moves to incoming');
    await showSide(b.page, 'Chats');
    await never(() => b.page.locator(`.convo-item[data-peer="${a.user.id}"]`).count(), 'the passed chat stayed in the list', 500);
    await knock(b.page, a.user.id, 'sorry cal, hi again');
    await waitPhase(a.page, b.user.id, 'incoming');
    t.step('Pass from inside the chat');
    await a.page.locator('.knock-panel button', { hasText: 'Pass' }).click();
    await seen(b.page, `.convo[data-peer="${a.user.id}"][data-phase="declined"]`, { timeout: 35000 });
    await until(async () => !(await a.page.locator(`.convo[data-peer="${b.user.id}"]`).count()), 'the passed chat to close');
    t.step('the one who passed leaves');
    await a.page.close();
    await waitPhase(b.page, a.user.id, 'gone');
  }, { timeout: 150000 }), // two passes wait out the 30 s undo time

  test('chats: two knocks head the list; a knocker who leaves', ['KNOCK-3', 'KNOCK-5', 'CHAT-11', 'CHATS-10', 'LEAVE-8'], async (t) => {
    const a = await t.person({ label: 'Eli' });
    const knocker = async (label, text) => {
      const bot = await t.bot(label);
      bot.send({ type: 'dm', to: a.user.id, content: text });
      return bot;
    };
    const fin = await knocker('fin', 'hello from fin');
    await knockToast(a.page, fin.name);
    const gil = await knocker('gil', 'hello from gil');
    await knockToast(a.page, gil.name);
    await seen(a.page, chatsCount, { text: '2' });
    t.step('knocks come first in the list');
    await showSide(a.page, 'Chats');
    await seen(a.page, `.convo-item.knock-in[data-peer="${fin.user.id}"]`);
    await seen(a.page, `.convo-item.knock-in[data-peer="${gil.user.id}"]`);
    t.step('the knocker leaves: the row says they left, and its words and unread count stay readable');
    gil.close();
    await seen(a.page, `.convo-item.gone[data-peer="${gil.user.id}"]`, { text: `${gil.name} left` });
    await readable(a.page, `.convo-item.gone[data-peer="${gil.user.id}"]`);
    t.step('the ended chat is removed without a block (LEAVE-8)');
    await a.page.click(`.convo-item[data-peer="${gil.user.id}"]`);
    await openLeave(a.page);
    await a.page.click(`dialog[open] [data-key="remove-chat-${gil.user.id}"]`);
    await until(async () => !(await a.page.locator(`.convo[data-peer="${gil.user.id}"], .convo-item[data-peer="${gil.user.id}"]`).count()), 'the removed chat to go');
    assert(!(await a.page.evaluate((id) => JSON.parse(localStorage.getItem(`drift.blocked.${id}`) || '[]').length, a.user.id)), 'Remove chat blocked someone');
    await seen(a.page, `.convo-item.knock-in[data-peer="${fin.user.id}"]`);
  }),

  test('chats: knocks refused by the other person\'s settings and by the knock limit', ['CHATS-3', 'CHATS-4', 'CHAT-3', 'CHAT-7'], async (t) => {
    const a = await t.person({ label: 'Kim' });
    const shy = await t.bot('shy');
    const picky = await t.bot('picky');
    // Their card turns Knock off once it says so, so each one changes the
    // setting after the chat is open: the knock still meets the server's no.
    t.step('they take no knocks');
    await openChatWith(a.page, shy.user.id);
    await setKnocks(t, shy, 'nobody');
    await writeInChat(a.page, 'hello shy');
    await toastSeen(a.page, 'they are not taking knocks right now');
    assert(await phaseOf(a.page, shy.user.id) === 'none', 'a refused knock moved the chat');
    await openChatWith(a.page, picky.user.id);
    await setKnocks(t, picky, 'members');
    await writeInChat(a.page, 'hello picky');
    await toastSeen(a.page, 'they only take knocks from members');
    t.step('six knocks in ten minutes, then the limit');
    const targets = [];
    for (let i = 0; i < 6; i++) {
      const target = await t.bot(`tgt${i}`);
      targets.push(target);
      await openChatWith(a.page, target.user.id);
      await writeInChat(a.page, `knock number ${i}`);
      await waitPhase(a.page, target.user.id, 'outgoing');
      // A person's pace: six lines in a few seconds trips the burst limit
      // (5 in 5 s) before the knock limit this step is about.
      await new Promise((r) => setTimeout(r, 1000));
    }
    const last = await t.bot('tgtlast');
    await clearToasts(a.page);
    await openChatWith(a.page, last.user.id);
    await writeInChat(a.page, 'one knock too many');
    await toastSeen(a.page, 'you have knocked on a lot of people; give them time to answer');
    t.step('they leave before a knock, and after one');
    last.close();
    await waitPhase(a.page, last.user.id, 'gone');
    await showSide(a.page, 'Chats');
    targets[0].close();
    await seen(a.page, `.convo-item.gone[data-peer="${targets[0].user.id}"]`);
  }, { timeout: 90000 }),

  test('chats: Knock is off, with the reason, on the cards of members-only people', [
    'PEOPLE-11', 'PEOPLE-12', 'PERSON-9',
  ], async (t) => {
    const a = await t.person({ label: 'Ola', tab: 'Tonight' });
    const m = await t.person({ label: 'Pia', kind: 'member', tab: 'Tonight' });
    const picky = await t.bot('picky');
    await setKnocks(t, picky, 'members');
    const pickyNote = `.pcard[data-person="${picky.user.id}"] .card-note`;
    await seen(a.page, pickyNote, { text: 'Takes knocks from members' });
    t.step('a member may knock on members-only people: their card says nothing against it');
    await cardOf(m.page, picky.user.id);
    await unseen(m.page, pickyNote);
    t.step('the sheet says the same');
    await a.page.click(`[data-key="card-${picky.user.id}"]`);
    await seen(a.page, 'dialog[open] button[disabled]', { text: 'Takes knocks from members' });
    await a.page.keyboard.press('Escape');
    await unseen(a.page, 'dialog[open]');
    t.step('they change their mind: the card changes with them');
    await setKnocks(t, picky, 'anyone');
    await unseen(a.page, pickyNote);
  }),

  test('card sheet: Knock follows their setting, their leaving and coming back, and their knock', ['PERSON-13'], async (t) => {
    const a = await t.person({ label: 'Sol', tab: 'Tonight' });
    const picky = await t.bot('picky');
    const knockOn = `dialog[open] [data-key="sheet-knock-${picky.user.id}"]`;
    await a.page.click(`[data-key="card-${picky.user.id}"]`);
    await seen(a.page, `${knockOn}:not([disabled])`, { text: 'Knock' });
    t.step('they take knocks from members only: Knock turns off with the reason, the sheet stays');
    await setKnocks(t, picky, 'members');
    await seen(a.page, `${knockOn}[disabled][aria-disabled="true"]`, { text: 'Takes knocks from members' });
    t.step('they take anyone again: Knock is back');
    await setKnocks(t, picky, 'anyone');
    await seen(a.page, `${knockOn}:not([disabled])`, { text: 'Knock' });
    t.step('they leave: Knock is off and says so; Report stays');
    picky.close();
    await seen(a.page, `${knockOn}[disabled]`, { text: 'Not here now' });
    await seen(a.page, 'dialog[open] .quiet-actions button', { text: `Report ${picky.name}` });
    t.step('they come back: Knock is back');
    await picky.rejoin();
    await seen(a.page, `${knockOn}:not([disabled])`, { text: 'Knock' });
    t.step('they knock on me: Open chat, and it opens their knock');
    picky.send({ type: 'dm', to: a.user.id, content: 'knock from picky' });
    await seen(a.page, `${knockOn}:not([disabled])`, { text: 'Open chat' });
    await a.page.click(knockOn);
    await unseen(a.page, 'dialog[open]');
    await waitPhase(a.page, picky.user.id, 'incoming');
  }),

  test('card sheet: Knock is right after my connection drops and comes back, and Block keeps their name', ['PERSON-14', 'PERSON-4'], async (t) => {
    const a = await t.person({ label: 'Tam', tab: 'Tonight' });
    a.expectHttpError('/ws');
    a.expectHttpError('/me');
    a.expectHttpError('/avatar/');
    const quiet = await t.bot('quiet');
    const watcher = await t.bot('watcher');
    const knockOn = `dialog[open] [data-key="sheet-knock-${quiet.user.id}"]`;
    await a.page.click(`[data-key="card-${quiet.user.id}"]`);
    await seen(a.page, `${knockOn}:not([disabled])`, { text: 'Knock' });
    t.step('my connection drops, and they leave while I am away');
    const hellos = await helloCount(a.page);
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    quiet.close();
    // The watcher sees their leave go out, so the hello after I come back
    // is the only way left for me to learn it.
    await watcher.waitFrame('presence', (f) => f.event === 'leave' && f.user_id === quiet.user.id);
    t.step('back online: after the hello, Knock says they are not here');
    await a.ctx.setOffline(false);
    // Try now is behind the open sheet, so this waits for the next retry.
    await until(async () => (await helloCount(a.page)) > hellos, 'the hello after the drop', 25000);
    await seen(a.page, `${knockOn}[disabled]`, { text: 'Not here now' });
    t.step('Block from the sheet: Blocked people names them, though they left and we had no chat');
    await a.page.locator('dialog[open] .quiet-actions button', { hasText: `Block ${quiet.name}` }).click();
    await toastSeen(a.page, 'Blocked. Undo in Me, Blocked people.');
    await openMe(a.page, 'Blocked people');
    await seen(a.page, `dialog[open] .blocked-row[data-blocked="${quiet.user.id}"]`, { text: quiet.name });
  }, { timeout: 60000 }),

  test('chats: a reload comes back to the chat that was open, on the Chats tab', ['CHATS-13'], async (t) => {
    const a = await t.person({ label: 'Rem' });
    const b = await t.person({ label: 'Ren' });
    await openDoor(a, b, a.user, b.user);
    await seen(a.page, `.convo[data-peer="${b.user.id}"]`);
    // Every tab the page shows while it loads: Tonight must never flash
    // before the saved tab (seen on a laptop for about a second).
    await a.page.addInitScript(() => {
      window.__views = [];
      new MutationObserver(() => {
        const v = document.getElementById('stage')?.dataset.view;
        if (v && window.__views.at(-1) !== v) window.__views.push(v);
      }).observe(document, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-view'] });
    });
    await a.page.reload();
    await waitLive(a.page);
    await seen(a.page, `.convo[data-peer="${b.user.id}"]`);
    const views = await a.page.evaluate(() => window.__views);
    assert(!views.includes('people'), `Tonight showed while reloading: ${views}`);
    await seen(a.page, '.main-tabs .tab[aria-selected="true"]:visible', { text: 'Chats' });
    t.step('Back to the list, reload: the list, not the chat');
    await a.page.locator('.convo .icon-btn[aria-label="Back"]').click();
    await seen(a.page, `.convo-item[data-peer="${b.user.id}"]`);
    await a.page.reload();
    await waitLive(a.page);
    await seen(a.page, `.convo-item[data-peer="${b.user.id}"]`);
    assert(!(await a.page.locator(`.convo[data-peer="${b.user.id}"]`).count()), 'a closed chat opened again after a reload');
  }),

  test('chats: a reload keeps the open chat and the waiting knock', ['SESSION-10', 'CHAT-19'], async (t) => {
    const a = await t.person({ label: 'Lia' });
    const b = await t.person({ label: 'Max' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(a.page, 'remember this line');
    await seen(b.page, '.bubbles .msg .bubble', { text: 'remember this line' });
    const nia = await t.bot('nia');
    nia.send({ type: 'dm', to: a.user.id, content: 'knock from nia' });
    await knockToast(a.page, nia.name);
    t.step('reload');
    await a.page.reload();
    await waitLive(a.page);
    await showSide(a.page, 'Chats');
    await seen(a.page, `.convo-item.knock-in[data-peer="${nia.user.id}"]`, { text: 'knock from nia' });
    await openChatFromList(a.page, b.user.id);
    await waitPhase(a.page, b.user.id, 'open');
    await seen(a.page, '.bubbles .msg .bubble', { text: 'remember this line' });
    await never(async () => (await phaseOf(b.page, a.user.id)) !== 'open', 'the other side saw the chat end');
  }),

  test('chats: they leave, the chat ends and stays readable; they come back', [
    'CHAT-14', 'CHATS-10', 'CHATS-12', 'CONN-1', 'SCREEN-2',
  ], async (t) => {
    const a = await t.person({ label: 'Ned' });
    const b = await t.person({ label: 'Ora' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(a.page, 'remember this line');
    await seen(b.page, '.bubbles .msg .bubble', { text: 'remember this line' });
    t.step('B leaves');
    await b.page.close();
    await waitPhase(a.page, b.user.id, 'gone');
    await seen(a.page, '.composer.ended', { text: `${b.name} left. This chat has ended.` });
    t.step('its row in the list, open and ended, stays readable');
    await readable(a.page, `.convo-item.gone[aria-current="true"][data-peer="${b.user.id}"]`);
    t.step('the ended chat is kept on the device');
    await a.page.evaluate(() => window.dispatchEvent(new Event('pagehide')));
    await a.page.reload();
    await waitLive(a.page);
    await openChatFromList(a.page, b.user.id);
    await waitPhase(a.page, b.user.id, 'past');
    await seen(a.page, '.bubbles .msg .bubble', { text: 'remember this line' });
    await seen(a.page, '.composer.ended', { text: 'This chat has ended.' });
    t.step('B comes back: a new knock is possible');
    const back = await b.newTab();
    await enterWithToken(back, b.token);
    await seen(a.page, '.composer.ended button', { text: 'Knock again' });
    await a.page.locator('.composer.ended button', { hasText: 'Knock again' }).click();
    await waitPhase(a.page, b.user.id, 'none');
  }),

  test('chats: a guest who left and came back under the same name keeps one chat, old messages above', ['CHATS-16'], async (t) => {
    const a = await t.person({ label: 'Pia' });
    const b = await t.person({ label: 'Quin' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(a.page, 'first talk');
    await seen(b.page, '.bubbles .msg .bubble', { text: 'first talk' });
    t.step('B leaves Drift and comes back: a new account with the same name');
    await leaveDrift(b.page);
    await waitPhase(a.page, b.user.id, 'gone');
    const back = await t.person({ label: 'QuinBack', card: { name: b.name } });
    assert(back.user.id !== b.user.id, 'the returning guest kept their id; this test needs a new one');
    t.step('A has one chat under that name, the old messages in it');
    await seen(a.page, `.convo[data-peer="${back.user.id}"] .bubbles .msg .bubble`, { text: 'first talk' });
    await showSide(a.page, 'Chats');
    await until(async () => (await a.page.locator('.convo-item', { hasText: b.name }).count()) === 1, 'one chat row with their name');
    assert(!(await a.page.locator(`.convo-item[data-peer="${b.user.id}"]`).count()), 'the chat with the old account is still listed');
    t.step('they knock again: the knock lands in the same chat, below a divider');
    await knock(back.page, a.user.id, 'back again');
    await seen(a.page, `.convo[data-peer="${back.user.id}"] .knock-msg`, { text: 'back again' });
    await seen(a.page, `.convo[data-peer="${back.user.id}"] .bubbles .msg .bubble`, { text: 'first talk' });
    await seen(a.page, `.convo[data-peer="${back.user.id}"] .door-banner`, { text: 'New chat. Your earlier messages are above.' });
    assert((await a.page.locator('.convo-item', { hasText: b.name }).count()) === 1, 'the same name is listed twice in Chats');
    t.step('it holds after a reload');
    await a.page.evaluate(() => window.dispatchEvent(new Event('pagehide')));
    await a.page.reload();
    await waitLive(a.page);
    await showSide(a.page, 'Chats');
    await until(async () => (await a.page.locator('.convo-item', { hasText: b.name }).count()) === 1, 'one chat row after a reload');
  }),

  test('chats: a registered person who comes back and knocks again lands in the same chat, old messages above', ['CHATS-16'], async (t) => {
    const a = await t.person({ label: 'Rae' });
    const b = await t.person({ label: 'Sol', kind: 'member' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(a.page, 'member talk');
    await seen(b.page, '.bubbles .msg .bubble', { text: 'member talk' });
    t.step('B leaves; A reloads, so the chat is only what the device kept');
    await b.page.close();
    await waitPhase(a.page, b.user.id, 'gone');
    await a.page.evaluate(() => window.dispatchEvent(new Event('pagehide')));
    await a.page.reload();
    await waitLive(a.page);
    t.step('B signs in again and knocks');
    const back = await b.newTab();
    await enterWithToken(back, b.token);
    await knock(back, a.user.id, 'member again');
    await showSide(a.page, 'Chats');
    await until(async () => (await a.page.locator('.convo-item', { hasText: b.name }).count()) === 1, 'one chat row with their name');
    await openChatFromList(a.page, b.user.id);
    await seen(a.page, '.knock-msg', { text: 'member again' });
    await seen(a.page, '.bubbles .msg .bubble', { text: 'member talk' });
  }),
];

// setKnocks changes who may knock on a bot, through PATCH /me as the bot.
async function setKnocks(t, bot, value) {
  const res = await fetch(`${t.base}/me`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${bot.token}` },
    body: JSON.stringify({ knocks_from: value }),
  });
  assert(res.ok, `PATCH /me knocks_from=${value} got ${res.status}`);
}
