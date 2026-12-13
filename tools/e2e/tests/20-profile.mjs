// Profiles: a card on Tonight has no button and opens the person's
// profile; a profile leads on to the next person with Next, the arrow keys
// or, on a phone, a swipe; a swipe left opens the box to say hi and sends
// nothing (web/room/people.js, browse.js, swipe.js). Also the heads of
// Tonight's sections and the Bio line on the front page.

import { assert, seen, unseen, until } from '../lib/check.mjs';
import { cardOf, knock, leaveDrift, openChatFromList, openDoor, openMe, phaseOf, sayInRoom, showSide, signIn, uniqueName, waitLive } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const sheet = 'dialog[open] #person-sheet';
const sheetOf = (id) => `${sheet}[data-person="${id}"]`;
const listed = (page) => page.locator('#side .pcard').evaluateAll((els) => els.map((el) => Number(el.dataset.person)));

// swipe drags one finger from one point to another, as a phone would.
async function swipe(p, from, to) {
  const cdp = await p.ctx.newCDPSession(p.page);
  const touch = (type, at) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [at] });
  await touch('touchStart', from);
  for (let i = 1; i <= 8; i++) {
    await touch('touchMove', { x: from.x + (to.x - from.x) * i / 8, y: from.y + (to.y - from.y) * i / 8 });
    await p.page.waitForTimeout(16);
  }
  await touch('touchEnd', to);
}

export default [
  test('profile: Next, Previous and the arrow keys go through Tonight in its order, and stop at the ends', ['PERSON-15', 'PERSON-16'], async (t) => {
    const a = await t.person({ label: 'Ona', tab: 'Tonight' });
    const bots = [await t.bot('pone'), await t.bot('ptwo'), await t.bot('pthree')];
    for (const bot of bots) await cardOf(a.page, bot.user.id);
    const order = await listed(a.page);
    assert(order.length === 3, `Tonight lists ${order.length} people, want 3`);

    t.step('a card opens the profile, which says where I am in the list');
    await a.page.click(`[data-key="card-${order[0]}"]`);
    await seen(a.page, `${sheetOf(order[0])} .profile-place`, { text: '1 of 3' });
    assert(await a.page.locator(`${sheet} [data-key="profile-previous"]`).isDisabled(), 'Previous is on for the first person');

    t.step('Next goes on without closing the profile');
    await a.page.click(`${sheet} [data-key="profile-next"]`);
    await seen(a.page, `${sheetOf(order[1])} .profile-place`, { text: '2 of 3' });
    await seen(a.page, `${sheetOf(order[1])} [data-key="sheet-knock-${order[1]}"]`, { text: 'Knock' });

    t.step('the arrow keys do the same, and the last person has no Next');
    await a.page.keyboard.press('ArrowDown');
    await seen(a.page, `${sheetOf(order[2])} .profile-place`, { text: '3 of 3' });
    assert(await a.page.locator(`${sheet} [data-key="profile-next"]`).isDisabled(), 'Next is on for the last person');
    await a.page.keyboard.press('ArrowDown');
    await seen(a.page, sheetOf(order[2]));
    await a.page.keyboard.press('ArrowUp');
    await seen(a.page, sheetOf(order[1]));

    t.step('someone who leaves is skipped');
    await a.page.keyboard.press('ArrowUp');
    await seen(a.page, sheetOf(order[0]));
    bots.find((bot) => bot.user.id === order[1]).close();
    await unseen(a.page, `[data-key="card-${order[1]}"]`);
    await a.page.keyboard.press('ArrowDown');
    await seen(a.page, `${sheetOf(order[2])} .profile-place`, { text: '2 of 2' });

    t.step('Back closes it');
    await a.page.click(`${sheet} button[aria-label="Back"]`);
    await unseen(a.page, 'dialog[open]');
  }),

  test('profile: on a phone, swipes go through people; a swipe left opens the box and sends nothing; Back returns', ['PERSON-17', 'PERSON-18'], async (t) => {
    const a = await t.person({ label: 'Uma', phone: true, tab: 'Tonight' });
    const bots = [await t.bot('sone'), await t.bot('stwo')];
    for (const bot of bots) await cardOf(a.page, bot.user.id);
    const order = await listed(a.page);
    const size = a.page.viewportSize();
    const mid = { x: size.width / 2, y: size.height / 2 };

    t.step('the profile is the whole page, and the first one says how to swipe');
    await a.page.click(`[data-key="card-${order[0]}"]`);
    await seen(a.page, `${sheetOf(order[0])} .profile-hint`, { text: 'Swipe up for the next person. Swipe left to say hi.' });
    const box = await a.page.locator('dialog[open].profile').boundingBox();
    assert(box.width === size.width && box.height === size.height, `the profile is ${box.width}x${box.height} on a ${size.width}x${size.height} phone`);

    t.step('a short drag does nothing');
    await swipe(a, mid, { x: mid.x, y: mid.y - 30 });
    await a.page.waitForTimeout(200);
    await seen(a.page, sheetOf(order[0]));

    t.step('swipe up: the next person, with no hint again; swipe down: back');
    await swipe(a, { x: mid.x, y: mid.y + 120 }, { x: mid.x, y: mid.y - 120 });
    await seen(a.page, `${sheetOf(order[1])} .profile-place`, { text: '2 of 2' });
    assert(!(await a.page.locator(`${sheet} .profile-hint`).count()), 'the hint shows on the second profile too');
    await swipe(a, { x: mid.x, y: mid.y - 120 }, { x: mid.x, y: mid.y + 120 });
    await seen(a.page, sheetOf(order[0]));

    t.step('swipe left: the box to say hi, and nothing is sent');
    await swipe(a, { x: mid.x + 120, y: mid.y }, { x: mid.x - 120, y: mid.y });
    await unseen(a.page, 'dialog[open]');
    await seen(a.page, `.convo[data-peer="${order[0]}"] #dm-input`);
    assert((await phaseOf(a.page, order[0])) === 'none', `a swipe left the chat in phase ${await phaseOf(a.page, order[0])}`);
    assert(!(await a.page.locator('.convo .msg').count()), 'a swipe sent a message');

    t.step('Back from the box returns to the profile, on Tonight');
    await a.page.click('.convo button[aria-label="Back"]');
    await seen(a.page, `${sheetOf(order[0])} [data-key="sheet-knock-${order[0]}"]`, { text: 'Knock' });

    t.step('after a knock too, Back returns to the profile, and Next goes on');
    await a.page.click(`${sheet} [data-key="sheet-knock-${order[0]}"]`);
    await a.page.fill('#dm-input', 'hi there');
    await a.page.press('#dm-input', 'Enter');
    await until(async () => (await phaseOf(a.page, order[0])) !== 'none', 'the knock on its way');
    await a.page.click('.convo button[aria-label="Back"]');
    await seen(a.page, `${sheetOf(order[0])} [data-key="sheet-knock-${order[0]}"]`, { text: 'Open chat' });
    // Tonight may have been drawn again while the chat was up, so step by
    // the order it shows now.
    const now = await listed(a.page);
    const at = now.indexOf(order[0]);
    await a.page.keyboard.press(at === 0 ? 'ArrowDown' : 'ArrowUp');
    await seen(a.page, sheetOf(now[at === 0 ? 1 : at - 1]));
  }),

  test('profile: a knock does not stop going through profiles', ['PERSON-19', 'PERSON-21', 'PEOPLE-22'], async (t) => {
    const a = await t.person({ label: 'Kno', tab: 'Tonight' });
    const bots = [await t.bot('kone'), await t.bot('ktwo'), await t.bot('kthree')];
    for (const bot of bots) await cardOf(a.page, bot.user.id);
    const order = await listed(a.page);
    const knocker = bots.find((bot) => bot.user.id === order[2]);

    t.step('a knock arrives while a profile is open: the profile stays, and Next works');
    await a.page.click(`[data-key="card-${order[0]}"]`);
    await seen(a.page, sheetOf(order[0]));
    knocker.send({ type: 'dm', to: a.user.id, content: 'knock knock' });
    await seen(a.page, '#toasts .toast', { text: `${knocker.user.name} knocked` });
    await seen(a.page, sheetOf(order[0]));
    await a.page.keyboard.press('ArrowDown');
    await seen(a.page, sheetOf(order[1]));
    await a.page.keyboard.press('ArrowDown');
    await seen(a.page, `${sheetOf(order[2])} [data-key="sheet-knock-${order[2]}"]`, { text: 'Open chat' });
    await a.page.keyboard.press('ArrowUp');
    await seen(a.page, sheetOf(order[1]));
    await a.page.keyboard.press('Escape');
    await unseen(a.page, 'dialog[open]');

    t.step('the knocker\'s card says so, and still opens their profile');
    await seen(a.page, `.pcard[data-person="${order[2]}"] .card-note.on`, { text: 'Knocked on you' });
    await a.page.click(`.pcard[data-person="${order[2]}"] .sub`);
    await seen(a.page, sheetOf(order[2]));
    assert(!(await a.page.locator('.convo[data-peer]').count()), 'the card of someone who knocked opened the chat');

    t.step('the white button opens their knock; Back returns to the profile');
    await a.page.click(`${sheet} [data-key="sheet-knock-${order[2]}"]`);
    await seen(a.page, `.convo[data-peer="${order[2]}"]`);
    await a.page.click('.convo button[aria-label="Back"]');
    await seen(a.page, sheetOf(order[2]));

    t.step('a chat opened another way forgets the profile: Back leads to the chat list');
    await a.page.click(`${sheet} [data-key="sheet-knock-${order[2]}"]`);
    await seen(a.page, `.convo[data-peer="${order[2]}"]`);
    bots.find((bot) => bot.user.id === order[1]).send({ type: 'dm', to: a.user.id, content: 'me too' });
    await a.page.click('.convo button[aria-label="Back"]');
    await seen(a.page, sheetOf(order[2]));
    await a.page.keyboard.press('Escape');
    await showSide(a.page, 'Chats');
    await a.page.click(`.convo-item[data-peer="${order[1]}"]`);
    await seen(a.page, `.convo[data-peer="${order[1]}"]`);
    await a.page.click('.convo button[aria-label="Back"]');
    await seen(a.page, `.convo-item[data-peer="${order[1]}"]`);
    assert(!(await a.page.locator('dialog[open]').count()), 'a profile opened after a chat from the list');
  }),

  test('profile: someone who leaves while their profile is open does not stop Next', ['PERSON-20'], async (t) => {
    const a = await t.person({ label: 'Lev', tab: 'Tonight' });
    const bots = [await t.bot('lone'), await t.bot('ltwo'), await t.bot('lthree')];
    for (const bot of bots) await cardOf(a.page, bot.user.id);
    const order = await listed(a.page);
    await a.page.click(`[data-key="card-${order[1]}"]`);
    await seen(a.page, sheetOf(order[1]));
    t.step('the person shown leaves: the profile stays and says so');
    bots.find((bot) => bot.user.id === order[1]).close();
    await seen(a.page, `${sheetOf(order[1])} [data-key="sheet-knock-${order[1]}"]`, { text: 'Not here now' });
    t.step('Next goes to who took their place; Previous from there to the one before');
    await a.page.keyboard.press('ArrowDown');
    await seen(a.page, sheetOf(order[2]));
    await a.page.keyboard.press('ArrowUp');
    await seen(a.page, sheetOf(order[0]));
  }),

  test('tonight: a card has no button; the card of someone I talk to says Chatting and opens their profile', ['PEOPLE-22'], async (t) => {
    const a = await t.person({ label: 'Vik' });
    const b = await t.person({ label: 'Wyn' });
    const stranger = await t.bot('stranger');
    await openDoor(a, b, a.user, b.user);
    await showSide(a.page, 'Tonight');
    await cardOf(a.page, stranger.user.id);
    assert(!(await a.page.locator('#side .pcard .info button').count()), 'a Tonight card still has a button under its name');
    await seen(a.page, `.pcard[data-person="${b.user.id}"] .card-note.on`, { text: 'Chatting' });
    assert(!(await a.page.locator(`.pcard[data-person="${stranger.user.id}"] .card-note`).count()), 'a stranger\'s card has a note');

    t.step('a press on the words of a stranger\'s card opens their profile');
    await a.page.click(`.pcard[data-person="${stranger.user.id}"] .sub`);
    await seen(a.page, `${sheetOf(stranger.user.id)} [data-key="sheet-knock-${stranger.user.id}"]`, { text: 'Knock' });
    await a.page.keyboard.press('Escape');

    t.step('a press on the card of someone I talk to opens their profile too; its button opens the chat');
    await a.page.click(`.pcard[data-person="${b.user.id}"] .sub`);
    await a.page.click(`${sheetOf(b.user.id)} [data-key="sheet-knock-${b.user.id}"]`);
    await seen(a.page, `.convo[data-peer="${b.user.id}"]`);
  }),

  test('tonight: a section below the first has its own head, with a count that follows who is there', ['PEOPLE-23'], async (t) => {
    await t.server({ DEV_PLACE: 'IN/India/Mumbai' });
    const a = await t.person({ label: 'Xan', tab: 'Tonight' });
    const b = await t.person({ label: 'Yul', tab: 'Tonight' });
    const c = await t.person({ label: 'Zed', tab: 'Tonight' });
    // Someone stays in my city throughout: the last card out of a section
    // builds the list again, which is not what this test is about.
    const stays = await t.bot('stays');
    await cardOf(a.page, stays.user.id);
    for (const p of [b, c]) await cardOf(a.page, p.user.id);
    assert(!(await a.page.locator('#side .section-title').count()), 'one section has a head of its own');

    t.step('someone in another city of my country: "Also up in India", 1');
    // A picked city counts from the person's next connection.
    const moveToPune = async (p) => {
      const res = await p.api('PATCH', '/me', { city: 'Pune' });
      assert(res.status === 200, `PATCH /me city Pune answered ${res.status}`);
      await p.page.reload();
      await waitLive(p.page);
    };
    await moveToPune(b);
    const head = '#side .section-title';
    await seen(a.page, `${head} span:first-child`, { text: 'Also up in India' });
    await seen(a.page, `${head} .section-count`, { text: /^1$/ });
    const line = await a.page.locator(head).evaluate((el) => getComputedStyle(el).borderTopWidth);
    assert(line === '1px', `the head has a ${line} line above it, want 1px`);

    t.step('a second one: 2, without building the list again');
    await a.page.locator(head).evaluate((el) => { el.dataset.kept = 'yes'; });
    await moveToPune(c);
    await seen(a.page, `${head}[data-kept="yes"] .section-count`, { text: /^2$/ });

    t.step('one of them leaves: 1');
    await c.close();
    await seen(a.page, `${head} .section-count`, { text: /^1$/ });
  }),

  test('entry: a Bio line on the front page shows on the card and the profile', ['ENTRY-44'], async (t) => {
    const watcher = await t.person({ label: 'Abe', tab: 'Tonight' });
    const p = await t.person({ label: 'Bea', kind: 'visitor' });
    const form = 'form.make-card';
    const name = uniqueName('bea');
    const bio = 'Night owl, here to talk slowly';
    await p.page.goto(t.base);
    await seen(p.page, `${form} label[data-field="about"] span`, { text: 'Bio (one line, optional)' });
    assert((await p.page.getAttribute(`${form} input[name=about]`, 'maxlength')) === '140', 'the Bio line takes 140 characters');
    await p.page.fill(`${form} input[name=name]`, name);
    await p.page.fill(`${form} input[name=age]`, '27');
    await p.page.locator(`${form} .chips .chip`, { hasText: /^Woman$/ }).click();
    await p.page.fill(`${form} input[name=about]`, bio);
    await p.page.setChecked(`${form} input[name=agree]`, true);
    await p.page.click(`${form} button[type=submit]`);
    await waitLive(p.page);

    t.step('other people read it on the card and on the profile');
    const card = watcher.page.locator('#side .pcard', { hasText: name });
    await until(async () => (await card.locator('.about').textContent().catch(() => '')) === bio, 'the bio on the card');
    await card.locator('.photo').click();
    await seen(watcher.page, `${sheet} .about`, { text: bio });
    await watcher.page.keyboard.press('Escape');

    t.step('My card calls the same line Bio');
    await openMe(p.page, 'My card');
    const field = p.page.locator('dialog[open] label.field', { hasText: /^Bio/ });
    assert((await field.locator('input').inputValue()) === bio, 'My card does not hold the bio under Bio');
  }),

  test('profile: a name on a room line and the chat header both open the profile; Me and empty Chats have their ways out', ['PERSON-23', 'PERSON-25', 'PERSON-26', 'CHATS-17', 'ACCOUNT-13'], async (t) => {
    const a = await t.person({ label: 'Nam' });
    const b = await t.person({ label: 'Nab' });
    t.step('empty Chats: Go to Tonight shows Tonight');
    await showSide(a.page, 'Chats');
    await a.page.locator('#side .empty button', { hasText: 'Go to Tonight' }).click();
    await seen(a.page, '#stage[data-view="people"] .tonight-head');
    t.step('Me: the Close row closes the list');
    await openMe(a.page, 'Close');
    await unseen(a.page, 'dialog[open]');
    t.step('a name on a room line opens their profile; my own name does nothing');
    await showSide(a.page, 'Lounge');
    // Unique words: the Lounge keeps lines from earlier runs.
    const [theirLine, myLine] = [uniqueName('theirs'), uniqueName('mine')];
    await sayInRoom(b.page, theirLine);
    await sayInRoom(a.page, myLine);
    const theirs = a.page.locator('#feed .line', { hasText: theirLine }).locator('button.who-name');
    await theirs.click();
    await seen(a.page, sheetOf(b.user.id));
    await a.page.keyboard.press('Escape');
    await unseen(a.page, 'dialog[open]');
    const mine = a.page.locator('#feed .line', { hasText: myLine }).locator('.who-name').first();
    await mine.click({ force: true });
    await a.page.waitForTimeout(200);
    assert(!(await a.page.locator('dialog[open]').count()), 'my own name on a line opened a sheet');
    t.step('the face and name in a chat header open the profile over the chat; closing it returns to the chat');
    await a.page.locator('#feed .line', { hasText: theirLine }).locator('button.who-name').click();
    await a.page.click(`${sheet} [data-key="sheet-knock-${b.user.id}"]`);
    await seen(a.page, `.convo[data-peer="${b.user.id}"] #dm-input`);
    await a.page.click(`.convo[data-peer="${b.user.id}"] .who-btn`);
    await seen(a.page, sheetOf(b.user.id));
    await a.page.keyboard.press('Escape');
    await unseen(a.page, 'dialog[open]');
    await seen(a.page, `.convo[data-peer="${b.user.id}"] #dm-input`);
  }),

  test('profile: the way back to a profile ends with the session; after signing in again, Back from a chat leads to the list', ['PERSON-27'], async (t) => {
    const a = await t.person({ label: 'Ses', kind: 'member', phone: true, tab: 'Tonight' });
    const b = await t.person({ label: 'Bak' });
    t.step('the message box opened from a profile, nothing sent');
    await cardOf(a.page, b.user.id);
    await a.page.click(`[data-key="card-${b.user.id}"]`);
    await a.page.click(`${sheetOf(b.user.id)} [data-key="sheet-knock-${b.user.id}"]`);
    await seen(a.page, `.convo[data-peer="${b.user.id}"] #dm-input`);
    t.step('leave, and sign in again on the same page');
    const hellos = await a.page.evaluate(() => window.__e2e.hellos);
    await leaveDrift(a.page);
    await signIn(a.page, a.email, a.password);
    await waitLive(a.page, hellos);
    t.step('they knock; the chat opened from the list goes back to the list');
    await knock(b.page, a.user.id, 'hello again');
    await a.page.locator('.phone-tabs .tab', { hasText: 'Chats' }).click();
    await openChatFromList(a.page, b.user.id);
    await a.page.click('.convo button[aria-label="Back"]');
    await seen(a.page, `.chats[data-open="false"] .convo-item[data-peer="${b.user.id}"]`);
    assert(!(await a.page.locator('dialog[open]').count()), 'Back opened the profile the last session was looking at');
  }),
];
