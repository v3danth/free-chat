// The enter screen: one card with Guest, Sign in and Create account tabs,
// every check the form or the server makes (each shown under its field),
// the Terms of Service box, the proof of work wait, and coming back.

import { assert, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { deliverFrame, leaveDrift, meName, openEnterTab, openMe, signIn, uniqueName, waitLive } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const form = 'form.make-card';
const errorText = `${form} .error-text`;
const submit = `${form} button[type=submit]`;
const sheet = 'dialog[open] form';

async function fillCard(page, { name, age = '25', gender = 'Woman', agree = true }) {
  if (name != null) await page.fill(`${form} input[name=name]`, name);
  await page.fill(`${form} input[name=age]`, age);
  if (gender) await page.locator(`${form} .chips .chip`, { hasText: new RegExp(`^${gender}$`) }).click();
  await page.setChecked(`${form} input[name=agree]`, agree);
}

const expectError = (page, text) => seen(page, '#toasts .toast.bad', { text, timeout: 15000 });
// expectNote is the calm note the enter card opens with, which says why
// the person is back on this page and stays in the card's own box.
const expectNote = (page, text) => seen(page, errorText, { text, timeout: 15000 });
// expectFieldError waits for the message under one field.
const expectFieldError = (page, field, text) => seen(page, `${form} [data-error="${field}"]`, { text, timeout: 15000 });

// meOnPage is /me as the page's own login sees it, for someone who came in
// through the card (their test api has no token).
const meOnPage = (page) => page.evaluate(() => fetch('/me', { headers: { Authorization: `Bearer ${localStorage.getItem('drift.token')}` } }).then((r) => r.json()));

// savedCardId is the account id of the card the browser keeps.
const savedCardId = (page) => page.evaluate(() => JSON.parse(localStorage.getItem('drift.profile'))?.id);

// keysOf lists what the browser keeps for account id alone.
const keysOf = (page, id) => page.evaluate((who) => Object.keys(localStorage).filter((k) => k.startsWith('drift.') && k.endsWith(`.${who}`)), id);

// hidePage fires pagehide, as when the tab closes: the page saves its
// chats then (web/app.js), so this is when an old one would write back.
const hidePage = (page) => page.evaluate(() => dispatchEvent(new PageTransitionEvent('pagehide')));

// enterAsGuest makes a new guest card on page, which shows the enter card,
// and returns the new account's id.
async function enterAsGuest(page, name) {
  await fillCard(page, { name });
  await page.click(submit);
  await waitLive(page);
  return savedCardId(page);
}

// secondTab opens another tab of p's browser, with both on the enter card.
async function secondTab(p) {
  const tab2 = await p.newTab();
  for (const page of [p.page, tab2]) {
    await page.goto('/');
    await seen(page, form);
  }
  return tab2;
}

// twoTabsAsGuests opens two tabs of one browser on the enter card, enters
// a guest in the first and has the browser keep its chats, then makes a
// second guest in the other tab. It returns both ids and the second tab.
async function twoTabsAsGuests(t, p) {
  const tab2 = await secondTab(p);
  t.step('tab 1 enters as a guest, and the browser keeps its chats');
  const first = await enterAsGuest(p.page, p.name);
  await hidePage(p.page);
  assert((await keysOf(p.page, first)).length > 0, 'the browser kept nothing for the first guest, so the test proves nothing');
  t.step('tab 2 makes a new card: another account');
  const second = await enterAsGuest(tab2, uniqueName(`${p.name.slice(0, 3)}b`));
  assert(second !== first, 'tab 2 came in as the same account');
  return { tab2, first, second };
}

// saveCard fills Save my card in Me and sends it.
async function saveCard(page, email, password) {
  await openMe(page, 'Save my card');
  await page.fill(`${sheet} input[type=email]`, email);
  await page.fill(`${sheet} input[type=password]`, password);
  await page.locator(`${sheet} button[type=submit]`).click();
}

export default [
  test('entry: a guest walks in, with a slow proof of work', [
    'PUBLIC-1', 'SCREEN-1', 'SCREEN-4', 'SCREEN-5', 'ENTRY-1', 'ENTRY-4', 'ENTRY-6', 'ENTRY-8', 'ENTRY-23', 'ENTRY-26', 'CONN-1', 'CONN-3',
  ], async (t) => {
    const p = await t.person({ label: 'Gita', kind: 'visitor' });
    // The challenge answers late, so the wait for the proof shows.
    await p.page.route('**/auth/challenge', async (route) => { await new Promise((r) => setTimeout(r, 1500)); await route.continue(); });
    await p.page.goto('/');
    await seen(p.page, form);
    t.step('a free name is already filled in, and the 18+ box links the Terms of Service');
    assert(/^[A-Z][a-z]+_\d\d$/.test(await p.page.inputValue(`${form} input[name=name]`)), 'no suggested name');
    for (const href of ['/terms', '/privacy']) await seen(p.page, `${form} .agree a[href="${href}"]`);
    assert(!(await p.page.isChecked(`${form} input[name=agree]`)), 'the Terms of Service box starts ticked');
    await fillCard(p.page, { name: p.name });
    t.step('submit waits for the proof: the card is sending, the button and tabs locked');
    await p.page.click(submit);
    await seen(p.page, `${form}[data-state=sending]`);
    assert(await p.page.locator(submit).isDisabled(), 'the button is not disabled while the proof is solved');
    await p.page.click(`${form} .enter-tabs [data-mode=signin]`, { force: true });
    assert(await p.page.getAttribute(form, 'data-mode') === 'guest', 'a tab switched while the card was sending');
    await waitLive(p.page);
    await seen(p.page, '#room-head', { text: 'Lounge' }); // the app opens on the Lounge
    assert(await meName(p.page) === p.name, 'Me does not show the new card');
  }),

  test('entry: a name that only looks like the name of someone online is refused', ['ENTRY-48'], async (t) => {
    // Bill4521 is online. BiII4521 (capital I's) reads the same in Drift's
    // font, so a second person could pass as the first. Digits stay
    // digits: the owner wants N0va and nova to be two names, so Bi114521
    // goes in.
    const tail = String(Date.now()).slice(-4);
    await t.person({ label: 'Bill', card: { name: `Bill${tail}` } });
    const p = await t.person({ label: 'Copy', kind: 'visitor' });
    p.expectHttpError('/auth/guest');
    await p.page.goto('/');
    await seen(p.page, form);
    await fillCard(p.page, { name: `BiII${tail}` });
    await p.page.click(submit);
    await expectFieldError(p.page, 'name', 'Someone here is using that name');
    t.step('a name that differs by a digit goes in');
    await fillCard(p.page, { name: `Bi11${tail}` });
    await p.page.click(submit);
    await waitLive(p.page);
  }),

  test('entry: the form\'s own checks', ['ENTRY-2', 'ENTRY-3', 'ENTRY-25', 'ENTRY-27', 'ENTRY-43'], async (t) => {
    const p = await t.person({ label: 'Hana', kind: 'visitor' });
    await p.page.goto('/');
    t.step('an empty card names every missing field under that field');
    await p.page.fill(`${form} input[name=name]`, '');
    await p.page.click(submit);
    await expectFieldError(p.page, 'name', 'Pick a name of 2 to 32 characters.');
    await expectFieldError(p.page, 'age', 'Enter your age.');
    await expectFieldError(p.page, 'gender', 'Pick who you are.');
    await expectFieldError(p.page, 'agree', 'Tick the box to agree to the Terms of Service.');
    // ENTRY-43: the top of the page says the first problem and counts the
    // rest, in the island where every note shows.
    const note = await toastSeen(p.page, 'more below.');
    const noteWords = await note.textContent();
    assert(/^.+\. And \d more below\.$/.test(noteWords), `the note names one problem and counts the rest: ${noteWords}`);
    const noteBox = await note.boundingBox();
    const barBox = await p.page.locator('.topbar').boundingBox();
    assert(noteBox.y >= barBox.y && noteBox.y + noteBox.height <= barBox.y + barBox.height, 'the note sits inside the top bar');
    const brandBox = await p.page.locator('.topbar .brand').boundingBox();
    const middle = noteBox.x + noteBox.width / 2;
    assert(Math.abs(middle - barBox.width / 2) <= 2, `the note is in the middle of the bar, not at ${Math.round(middle)} of ${barBox.width}`);
    assert(noteBox.x >= brandBox.x + brandBox.width, 'the note leaves the Drift name uncovered');
    await seen(p.page, `${form}[data-state=invalid]`);
    assert(await p.page.evaluate(() => document.activeElement?.name) === 'name', 'the cursor did not go to the first problem');
    t.step('a space in a name is caught before the server');
    await p.page.fill(`${form} input[name=name]`, 'Ravi K');
    await p.page.click(submit);
    await expectFieldError(p.page, 'name', 'No spaces in a name.');
    t.step('fixing a field clears its message and the card is editing again');
    await p.page.fill(`${form} input[name=name]`, p.name);
    await unseen(p.page, `${form} [data-error=name]`);
    await unseen(p.page, '#toasts .toast');
    await seen(p.page, `${form}[data-state=editing]`);
    t.step('under 18 and the unticked box are caught before the server');
    await fillCard(p.page, { name: p.name, age: '17', agree: false });
    await p.page.click(submit);
    await expectFieldError(p.page, 'age', 'You must be 18 or older.');
    await expectFieldError(p.page, 'agree', 'Tick the box');
    t.step('Sign in and Create account are tabs; Guest goes back to the card');
    await openEnterTab(p.page, 'signin');
    await p.page.click(submit);
    await expectFieldError(p.page, 'email', 'Enter your email.');
    await expectFieldError(p.page, 'password', 'Enter your password.');
    await openEnterTab(p.page, 'join');
    await seen(p.page, `${form} input[name=email]`);
    await openEnterTab(p.page, 'guest');
    assert(await p.page.inputValue(`${form} input[name=name]`) === p.name, 'switching tabs lost the name');
  }),

  test('entry: Create account takes only mainstream email providers', ['ENTRY-24'], async (t) => {
    const p = await t.person({ label: 'Hiro', kind: 'visitor' });
    p.expectHttpError('/auth/register');
    await p.page.goto('/');
    await openEnterTab(p.page, 'join');
    await fillCard(p.page, { name: p.name });
    await p.page.fill(`${form} input[name=email]`, `${p.name}@mycompany.com`);
    await p.page.fill(`${form} input[name=password]`, 'long enough pw');
    await p.page.click(submit);
    await expectFieldError(p.page, 'email', 'Use an email from Gmail, Outlook, Yahoo, iCloud or AOL.');
    t.step('an allowed provider makes the account and signs in');
    await p.page.fill(`${form} input[name=email]`, `${p.name}@e2e.example.test`);
    await p.page.click(submit);
    await waitLive(p.page);
    assert((await meOnPage(p.page)).kind === 'member', 'the new account is not a member');
  }),

  test('entry: the server refuses a card, then takes the fixed one', [
    'ENTRY-9', 'ENTRY-10', 'ENTRY-11', 'ENTRY-16', 'ENTRY-35',
  ], async (t) => {
    const here = await t.person({ label: 'Ines' });
    const p = await t.person({ label: 'Joy', kind: 'visitor' });
    p.expectHttpError('/auth/guest');
    await p.page.goto('/');
    t.step('a staff word');
    await fillCard(p.page, { name: 'admin' });
    await p.page.click(submit);
    await expectFieldError(p.page, 'name', 'that name is reserved');
    await seen(p.page, `${form}[data-state=refused]`);
    assert(await p.page.locator(submit).isEnabled(), 'the button stayed locked after a refusal');
    t.step('a word that would call a room, like @everyone');
    await fillCard(p.page, { name: 'Everyone' });
    await unseen(p.page, `${form} [data-error="name"]`, { text: 'that name is reserved' });
    await p.page.click(submit);
    await expectFieldError(p.page, 'name', 'that name is reserved');
    t.step('a name someone here uses');
    await fillCard(p.page, { name: here.name.toUpperCase() });
    await p.page.click(submit);
    await expectFieldError(p.page, 'name', 'someone here is using that name');
    t.step('fixed: a fresh proof goes with it');
    await fillCard(p.page, { name: p.name });
    await p.page.click(submit);
    await waitLive(p.page);
  }),

  test('entry: the page as the owner checked it by hand', [
    'ENTRY-23', 'ENTRY-28', 'ENTRY-29', 'ENTRY-30', 'ENTRY-31', 'ENTRY-33', 'ENTRY-39',
  ], async (t) => {
    const p = await t.person({ label: 'Ivy', kind: 'visitor' });
    await p.page.goto('/');
    await seen(p.page, form);
    t.step('the card fits without scrolling on a phone and a laptop, on every tab');
    for (const size of [{ width: 320, height: 568 }, { width: 390, height: 664 }, { width: 1366, height: 657 }]) {
      await p.page.setViewportSize(size);
      for (const mode of ['guest', 'signin', 'join']) {
        await openEnterTab(p.page, mode);
        const bottom = await p.page.evaluate((sel) => document.querySelector(sel).getBoundingClientRect().bottom, submit);
        assert(bottom <= size.height, `${mode} at ${size.width}x${size.height}: the button ends at ${Math.round(bottom)}, below the screen`);
      }
    }
    await openEnterTab(p.page, 'guest');
    t.step('the guest line promises only what the server keeps: a card goes after the last visit, not on leaving');
    const guestLine = await p.page.innerText(`${form} .mode-help`);
    assert(guestLine === 'No email needed. If you stop visiting, your card is deleted.', `the guest line says "${guestLine}"`);
    t.step('Age is a small box beside Name');
    const age = await p.page.locator(`${form} input[name=age]`).boundingBox();
    const name = await p.page.locator(`${form} input[name=name]`).boundingBox();
    assert(age.width < 120, `the age box is ${Math.round(age.width)} px wide`);
    assert(Math.abs(age.y - name.y) < 4, 'Age is not on the same line as Name');
    t.step('the Terms of Service show on every tab');
    for (const mode of ['guest', 'join', 'signin']) {
      await openEnterTab(p.page, mode);
      await seen(p.page, `${form} .agree a[href="/terms"]`, { text: 'Terms of Service' });
    }
    await openEnterTab(p.page, 'guest');
    t.step('an own tag, typed in, is saved on the card');
    await p.page.fill(`${form} input[name=name]`, p.name);
    await p.page.fill(`${form} .tag-input`, 'night owl');
    await p.page.press(`${form} .tag-input`, 'Enter');
    await seen(p.page, `${form} .tag-chip`, { text: 'night owl' });
    await fillCard(p.page, {});
    await p.page.click(submit);
    await waitLive(p.page);
    assert((await meOnPage(p.page)).tags?.includes('night owl'), 'the typed tag was not saved');
    t.step('the top bar shows my own name, not "Me", on a laptop and a phone');
    await seen(p.page, '.me-pill .label', { text: p.name });
    assert(await p.page.innerText('.me-pill .label') === p.name, 'the top bar does not show the name');
    await p.page.setViewportSize({ width: 320, height: 568 });
    await seen(p.page, '.me-pill .label');
    assert(!(await p.page.evaluate(() => document.documentElement.scrollWidth > innerWidth)), 'the page scrolls sideways on a 320 wide phone');
    t.step('the back button closes a sheet and stays on Drift');
    await p.page.click('.me-pill');
    await seen(p.page, 'dialog[open]');
    await p.page.goBack();
    await unseen(p.page, 'dialog[open]');
    assert(new URL(p.page.url()).pathname === '/', 'back left Drift');
    await seen(p.page, '.me-pill');
  }),

  test('entry: server fault and no network say so plainly', ['ENTRY-14', 'ENTRY-15'], async (t) => {
    const p = await t.person({ label: 'Kai', kind: 'visitor' });
    p.expectHttpError('/auth/guest');
    await p.page.goto('/');
    await fillCard(p.page, { name: p.name });
    await p.page.route('**/auth/guest', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await p.page.click(submit);
    await expectError(p.page, 'Something went wrong on our side. Please try again in a moment.');
    assert(!(await p.page.locator('#toasts .toast.bad').innerText()).includes('internal server error'), 'the raw server words reached the page');
    await p.page.unroute('**/auth/guest');
    await p.page.route('**/auth/guest', (route) => route.abort('internetdisconnected'));
    await p.page.click(submit);
    await expectError(p.page, 'Could not reach Drift. Check your internet connection and try again.');
    assert(await p.page.locator(submit).isEnabled(), 'the button stayed disabled after a failure');
  }),

  test('entry: the proof of work cannot be fetched', ['ENTRY-7'], async (t) => {
    const p = await t.person({ label: 'Lena', kind: 'visitor' });
    p.expectHttpError('/auth/challenge');
    await p.page.route('**/auth/challenge', (route) => route.abort('internetdisconnected'));
    await p.page.goto('/');
    await fillCard(p.page, { name: p.name });
    await p.page.click(submit);
    await expectError(p.page, 'Could not reach Drift');
    assert(!(await p.page.locator('#toasts .toast.bad').innerText()).includes('Failed to fetch'), 'the browser\'s own words reached the page');
  }),

  test('entry: a browser that blocks site data still lets a guest in', ['ENTRY-40'], async (t) => {
    const p = await t.person({ label: 'Noa', kind: 'visitor' });
    // Where a browser blocks site data, even reading localStorage or
    // sessionStorage throws. The page once stayed blank (finding F94).
    await p.page.addInitScript(() => {
      for (const name of ['localStorage', 'sessionStorage']) {
        Object.defineProperty(window, name, { configurable: true, get() { throw new DOMException('The operation is insecure.', 'SecurityError'); } });
      }
    });
    await p.page.goto('/');
    await seen(p.page, form);
    await fillCard(p.page, { name: p.name });
    await p.page.click(submit);
    await waitLive(p.page);
    await seen(p.page, '#room-head', { text: 'Lounge' }); // the app opens on the Lounge
    t.step('nothing could be kept, so a reload shows the card again');
    await p.page.reload();
    await seen(p.page, form);
  }),

  test('entry: a new card after a guest\'s login ran out leaves nothing of that guest here', ['ENTRY-41'], async (t) => {
    const p = await t.person({ label: 'Ola' });
    const earlier = p.user.id;
    const member = earlier + 1000; // a member who used this browser too
    t.step('the guest\'s chats, nicknames and blocked list are kept here, and a member\'s letters');
    await p.page.evaluate(([me, other]) => {
      localStorage.setItem(`drift.chats.${me}`, '[]');
      localStorage.setItem(`drift.nicknames.${me}`, '{"1":"Sunny"}');
      localStorage.setItem(`drift.blocked.${me}`, '[]');
      localStorage.setItem(`drift.letters.${other}`, '[]');
    }, [earlier, member]);
    t.step('the 24-hour login runs out, and a new card comes in: a new account');
    await p.page.evaluate(() => localStorage.removeItem('drift.token'));
    await p.page.reload();
    await seen(p.page, form);
    const name = uniqueName('olb');
    await fillCard(p.page, { name });
    await p.page.click(submit);
    await waitLive(p.page);
    t.step('nobody can be the old guest again, so what it kept here is gone (finding F97)');
    const kept = await p.page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('drift.')).sort());
    const left = kept.filter((k) => k.endsWith(`.${earlier}`));
    assert(left.length === 0, `the earlier guest's keys stayed: ${left.join(', ')}`);
    assert(kept.includes(`drift.letters.${member}`), 'a member\'s letters went, and the server never sends them again');
    assert(kept.includes('drift.device'), 'the device number went');
    const card = await p.page.evaluate(() => JSON.parse(localStorage.getItem('drift.profile')));
    assert(card.name === name && card.id !== earlier, `the saved card is ${JSON.stringify(card)}`);
  }),

  test('entry: a new card in another tab ends this tab\'s guest and keeps the new login', ['SESSION-17'], async (t) => {
    const p = await t.person({ label: 'Rae', kind: 'visitor' });
    const { tab2, first, second } = await twoTabsAsGuests(t, p);
    t.step('tab 1 ends its session and says why: nobody can use that guest again (finding F112)');
    await seen(p.page, errorText, { text: 'Another tab is now using a different account.' });
    await hidePage(p.page);
    const left = await keysOf(tab2, first);
    assert(left.length === 0, `the first guest's keys are back: ${left.join(', ')}`);
    t.step('the login tab 2 saved stays: a reload walks straight back in (finding F113)');
    await tab2.reload();
    await waitLive(tab2);
    assert(await savedCardId(tab2) === second, 'tab 2 came back as another account');
  }),

  test('entry: without tab messages, a tab still holding an earlier guest writes nothing back', ['SESSION-18'], async (t) => {
    const p = await t.person({ label: 'Sol', kind: 'visitor' });
    // Browsers without BroadcastChannel (Safari before 15.4): this tab
    // never hears what the other one does.
    await p.page.addInitScript(() => { delete window.BroadcastChannel; });
    const { tab2, first, second } = await twoTabsAsGuests(t, p);
    t.step('tab 1 never hears of it and stays in; hidden, it keeps nothing of the first guest (finding F110)');
    await seen(p.page, '#stage');
    await hidePage(p.page);
    const left = await keysOf(tab2, first);
    assert(left.length === 0, `tab 1 wrote the first guest's keys back: ${left.join(', ')}`);
    t.step('tab 1 is kicked: its session ends, and the login tab 2 saved stays (finding F113)');
    await deliverFrame(p.page, { type: 'notice', code: 'kicked', text: 'a moderator removed you from the chat' });
    await expectNote(p.page, 'a moderator removed you from the chat');
    await tab2.reload();
    await waitLive(tab2);
    assert(await savedCardId(tab2) === second, 'tab 2 came back as another account');
  }),

  test('entry: Try again after a new card in another tab comes back as that card', ['SESSION-20'], async (t) => {
    const p = await t.person({ label: 'Tia', kind: 'visitor' });
    const tab2 = await secondTab(p);
    t.step('tab 1 enters as a guest, then reloads while the network is down: Try again');
    const first = await enterAsGuest(p.page, p.name);
    p.expectHttpError('/me');
    await p.page.route('**/me', (route) => route.abort('internetdisconnected'));
    await p.page.reload();
    const failed = `${form} .error-state`;
    await seen(p.page, failed, { text: 'Could not reach Drift' });
    t.step('tab 2 makes a new card: another account, and the first guest is gone from this browser');
    const name = uniqueName(`${p.name.slice(0, 3)}b`);
    assert(await enterAsGuest(tab2, name) !== first, 'tab 2 came in as the same account');
    t.step('Try again in tab 1 comes back as the login saved now, as a reload would (finding F116)');
    await p.page.unroute('**/me');
    await p.page.click(`${failed} button`);
    await waitLive(p.page);
    const shown = await meName(p.page);
    assert(shown === name, `tab 1 came back as ${shown}, not as the account saved since`);
  }),

  test('entry: a guest saves the card, leaves, and signs in', [
    'ENTRY-5', 'ENTRY-9', 'ENTRY-11', 'ENTRY-12', 'ENTRY-17', 'ENTRY-32', 'CARD-12', 'CARD-14', 'SESSION-1', 'SESSION-14', 'SCREEN-8',
    'CONN-7', 'ENTRY-42',
  ], async (t) => {
    const p = await t.person({ label: 'Mara' });
    p.expectHttpError('/auth/');
    const email = `${p.name}@e2e.example.test`;
    const password = 'long enough pw';
    t.step('Save my card: bad email, a private email, short password, then saved');
    await saveCard(p.page, 'not-an-email', password);
    await seen(p.page, '#toasts .toast.bad', { text: 'a valid email is required' });
    await p.page.fill(`${sheet} input[type=email]`, `${p.name}@mycompany.com`);
    await p.page.locator(`${sheet} button[type=submit]`).click();
    await seen(p.page, '#toasts .toast.bad', { text: 'Use an email from Gmail, Outlook, Yahoo, iCloud or AOL' });
    await p.page.fill(`${sheet} input[type=email]`, email);
    await p.page.fill(`${sheet} input[type=password]`, 'short');
    await p.page.locator(`${sheet} button[type=submit]`).click();
    await seen(p.page, '#toasts .toast.bad', { text: 'password must be 8-72 bytes' });
    await p.page.fill(`${sheet} input[type=password]`, password);
    await p.page.locator(`${sheet} button[type=submit]`).click();
    await toastSeen(p.page, 'Card saved');
    await until(async () => (await p.api('GET', '/me')).data?.kind === 'member', 'kind member on /me');
    t.step('Me now offers Account, not Save my card');
    await openMe(p.page);
    await seen(p.page, 'dialog[open] .sheet-item', { text: 'Account' });
    await p.page.keyboard.press('Escape');
    t.step('Leave Drift forgets every account this browser kept, and the tab\'s place (SESSION-14)');
    const device = await p.page.evaluate((me) => {
      const earlier = me + 1000; // a guest visit before this one, so another account
      localStorage.setItem(`drift.nicknames.${me}`, '{"1":"Sunny"}');
      localStorage.setItem(`drift.notes.${me}`, '{}'); // written by builds before 2026-12-06
      localStorage.setItem('drift.recents', '[]'); // the same: photos this browser sent
      localStorage.setItem(`drift.chats.${earlier}`, '[]');
      localStorage.setItem(`drift.blocked.${earlier}`, '[]');
      localStorage.setItem('drift.sounds', '{"on":false}');
      localStorage.setItem('drift.sendPrefs', '{"blur":true,"once":false}');
      sessionStorage.setItem('drift.place', JSON.stringify({ view: 'chats', active: earlier }));
      return localStorage.getItem('drift.device');
    }, p.user.id);
    assert(device, 'the browser had no device number before Leave');
    await leaveDrift(p.page);
    await seen(p.page, errorText, { text: 'You left the room.' });
    assert(await p.page.evaluate(() => localStorage.getItem('drift.token')) === null, 'the token is still saved after Leave');
    const kept = await p.page.evaluate(() => [...Object.keys(localStorage), ...Object.keys(sessionStorage)].filter((k) => k.startsWith('drift.')).sort());
    assert(kept.join() === 'drift.device,drift.lastCard,drift.sendPrefs,drift.sounds', `Leave kept ${kept.join(', ')}`);
    assert(await p.page.evaluate(() => localStorage.getItem('drift.device')) === device, 'Leave changed the device number');
    t.step('the guest card comes back filled in after Leave and a reload, never the email (ENTRY-42)');
    for (const when of ['after Leave', 'after a reload']) {
      if (when === 'after a reload') await p.page.reload();
      await openEnterTab(p.page, 'guest');
      const filled = await p.page.evaluate((sel) => [...document.querySelectorAll(`${sel} input[name=name], ${sel} input[name=age]`)].map((i) => i.value), form);
      assert(filled[0] === p.name && filled[1] !== '', `${when} the card held ${JSON.stringify(filled)}, not ${p.name} with an age`);
    }
    assert(!(await p.page.evaluate(() => localStorage.getItem('drift.lastCard'))).includes('@'), 'the kept card holds the email');
    t.step('sign in: wrong password, then the right one');
    await signIn(p.page, email, 'wrong password');
    await expectError(p.page, 'Wrong email or password.');
    await p.page.fill(`${form} input[name=password]`, password);
    await p.page.click(submit);
    await waitLive(p.page);
    assert(await meName(p.page) === p.name, 'signed in as someone else');
    t.step('a member sent back to the enter screen gets Sign in, email filled in');
    await deliverFrame(p.page, { type: 'notice', code: 'kicked', text: 'a moderator removed you from the chat' });
    await seen(p.page, `${form}[data-mode=signin] input[name=email]`);
    assert(await p.page.inputValue(`${form} input[name=email]`) === email, 'the email was not filled in');
    t.step('another guest cannot save a card with the same email');
    const q = await t.person({ label: 'Mira' });
    q.expectHttpError('/auth/upgrade');
    await saveCard(q.page, email, password);
    await seen(q.page, '#toasts .toast.bad', { text: 'email already registered' });
  }),

  test('entry: too many sign-in tries', ['ENTRY-13'], async (t) => {
    const p = await t.person({ label: 'Nia', kind: 'visitor' });
    p.expectHttpError('/auth/login');
    await p.page.goto('/');
    await signIn(p.page, `${p.name}@e2e.example.test`, 'not the password');
    // The per-email limit is 3 wrong tries in 10 minutes (F130).
    for (let i = 0; i < 3; i++) {
      await expectError(p.page, 'Wrong email or password.');
      await p.page.evaluate(() => { document.querySelector('#toasts .toast.bad')?.remove(); });
      await p.page.click(submit);
    }
    await expectError(p.page, 'too many sign-in attempts, try again in a few minutes');
  }),

  test('entry: coming back with a saved login', [
    'SCREEN-2', 'ENTRY-18', 'ENTRY-19', 'ENTRY-20', 'ENTRY-21', 'ENTRY-22', 'SESSION-2 (fake frame)',
  ], async (t) => {
    const p = await t.person({ label: 'Pia' });
    t.step('a network error at boot keeps the login');
    p.expectHttpError('/me');
    await p.page.route('**/me', (route) => route.abort('internetdisconnected'));
    await p.page.reload();
    const failed = `${form} .error-state`;
    await seen(p.page, failed, { text: 'Could not reach Drift' });
    assert(await p.page.evaluate(() => localStorage.getItem('drift.token')), 'a network error dropped the saved login');
    t.step('Try again while still offline says so again');
    const resume = `${failed} button`;
    await p.page.evaluate(() => { document.querySelector('form.make-card .error-state p').textContent = ''; });
    await p.page.click(resume);
    await seen(p.page, failed, { text: 'Could not reach Drift' });
    t.step('Try again once the network is back resumes the saved login');
    await p.page.unroute('**/me');
    await p.page.click(resume);
    await waitLive(p.page);
    assert(await meName(p.page) === p.name, 'resumed as someone else');
    t.step('kicked: the card stays, so the way back reads Continue as');
    await deliverFrame(p.page, { type: 'notice', code: 'kicked', text: 'a moderator removed you from the chat' });
    await expectNote(p.page, 'a moderator removed you from the chat');
    await seen(p.page, submit, { text: `Continue as ${p.name}` });
    t.step('a refused login is dropped and says why');
    await p.page.evaluate(() => localStorage.setItem('drift.token', 'not-a-real-token'));
    await p.page.reload();
    await expectNote(p.page, 'invalid or expired token');
    assert(await p.page.evaluate(() => localStorage.getItem('drift.token')) === null, 'a refused login was kept');
  }),

  test('entry: hashtags are taken without the #, and a tag the server would refuse stays out', ['ENTRY-34'], async (t) => {
    const p = await t.person({ label: 'Hal', kind: 'visitor', phone: true });
    await p.page.goto('/');
    const tagBox = `${form} input.tag-input`;
    const hint = `${form} .tag-hint`;
    t.step('a card sent half filled in: its messages must leave the tag hint alone (finding F23)');
    await p.page.click(submit);
    await seen(p.page, `${form} [data-error="age"]`);
    await fillCard(p.page, { name: p.name });
    t.step('a hashtag goes in without the #');
    await p.page.fill(tagBox, '#drift_forever');
    await p.page.press(tagBox, 'Enter');
    await seen(p.page, `${form} .tag-chip`, { text: 'drift_forever' });
    assert(!(await p.page.locator(`${form} .tag-chip`, { hasText: '#' }).count()), 'a chip kept the #');
    t.step('a tag the server would refuse stays in the box, with the hint');
    await p.page.fill(tagBox, 'bad!tag');
    await p.page.press(tagBox, 'Enter');
    await seen(p.page, hint, { text: 'Tags use letters, numbers, spaces, _ and -.' });
    assert(await p.page.inputValue(tagBox) === 'bad!tag', 'the refused tag was cleared, not left to fix');
    t.step('fixed: the tag goes in and the hint goes');
    await p.page.fill(tagBox, 'night_owl');
    await p.page.press(tagBox, 'Enter');
    await seen(p.page, `${form} .tag-chip`, { text: 'night_owl' });
    await unseen(p.page, hint);
    await p.page.click(submit);
    await seen(p.page, '#stage');
  }),

  test('session: a kick while a sheet is open closes the sheet with the session', ['SESSION-22'], async (t) => {
    const p = await t.person({ label: 'Oust' });
    await openMe(p.page);
    await deliverFrame(p.page, { type: 'notice', code: 'kicked', text: 'a moderator removed you from the chat' });
    await seen(p.page, 'form.make-card');
    assert(!(await p.page.locator('dialog[open]').count()), 'a sheet stayed open over the front page after the session ended');
  }),

  test('screen: "open in another tab" stays when the address hash changes', ['SCREEN-18'], async (t) => {
    const p = await t.person({ label: 'Els' });
    const tab2 = await p.newTab();
    await tab2.goto('/');
    await waitLive(tab2);
    await seen(p.page, '.enter-main .hero p', { text: 'Drift is open in another tab.' });
    await p.page.evaluate(() => { location.hash = '#anything'; });
    await p.page.waitForTimeout(300);
    await seen(p.page, '.enter-main .hero p', { text: 'Drift is open in another tab.' });
    assert(!(await p.page.locator('#stage').count()), 'the room was drawn in a tab with no connection');
  }),

  test('card: a second press on Save while the first is on its way sends nothing more', ['CARD-17'], async (t) => {
    const p = await t.person({ label: 'Dub' });
    let saves = 0;
    await p.page.route('**/me', async (route) => {
      if (route.request().method() !== 'PATCH') return route.continue();
      saves++;
      await new Promise((done) => setTimeout(done, 400));
      return route.continue();
    });
    await openMe(p.page, 'My card');
    await p.page.locator('dialog[open] form.dlg').evaluate((form) => { form.requestSubmit(); form.requestSubmit(); });
    await seen(p.page, '#toasts .toast', { text: 'Saved' });
    assert(saves === 1, `My card was saved ${saves} times for one press`);
  }),

  test('entry: tags by comma, Backspace, the x on a chip, and the ideas; "I am" clears its error', ['ENTRY-45', 'ENTRY-46', 'ENTRY-47', 'ENTRY-48', 'ENTRY-49'], async (t) => {
    const p = await t.person({ label: 'Tag', kind: 'visitor' });
    await p.page.goto('/');
    const tagBox = `${form} input.tag-input`;
    const chips = () => p.page.locator(`${form} .tag-chip`).allInnerTexts();
    t.step('a comma adds the tag, and is not kept');
    await p.page.fill(tagBox, 'films');
    await p.page.press(tagBox, ',');
    await seen(p.page, `${form} .tag-chip`, { text: 'films' });
    assert((await p.page.inputValue(tagBox)) === '', `the box kept "${await p.page.inputValue(tagBox)}" after a comma`);
    t.step('Backspace in the empty box takes the last tag away');
    await p.page.press(tagBox, 'Backspace');
    await until(async () => (await chips()).length === 0, 'the chip gone after Backspace');
    t.step('an idea becomes a chip and leaves the ideas');
    const idea = p.page.locator(`${form} .tag-ideas .chip`).first();
    const word = (await idea.innerText()).replace(/^\+\s*/, '');
    await idea.click();
    await seen(p.page, `${form} .tag-chip`, { text: word });
    assert(!(await p.page.locator(`${form} .tag-ideas .chip`, { hasText: new RegExp(`^\\+ ${word}$`) }).count()), 'a picked idea is still offered');
    t.step('at three tags the box and the ideas are off; the x on a chip frees them');
    for (const tag of ['one', 'two']) { await p.page.fill(tagBox, tag); await p.page.press(tagBox, 'Enter'); }
    await until(async () => (await chips()).length === 3, 'three chips');
    assert(await p.page.locator(tagBox).isDisabled(), 'the tag box takes a fourth tag');
    assert(await p.page.locator(`${form} .tag-ideas .chip`).first().isDisabled(), 'an idea can be added as a fourth tag');
    await p.page.locator(`${form} .tag-chip button[aria-label="Remove one"]`).click();
    await until(async () => (await chips()).length === 2, 'two chips after the x');
    assert(!(await p.page.locator(tagBox).isDisabled()), 'the tag box stayed off after a chip was removed');
    t.step('an "I am" chip clears the gender error');
    await p.page.click(submit);
    await seen(p.page, `${form} [data-error="gender"]`);
    await p.page.locator(`${form} .chips .chip`, { hasText: /^Woman$/ }).click();
    await unseen(p.page, `${form} [data-error="gender"]`);
  }),
  // The suite's own browser is headless Chrome driven by Playwright, so
  // it is exactly what the check refuses: a server with the check on (the
  // suite's own has it off) must turn this browser away.
  test('entry: a browser driven by a program cannot make a card', ['ENTRY-52'], async (t) => {
    await t.server({ BLOCK_AUTOMATED: 'true' });
    const p = await t.person({ label: 'Robo', kind: 'visitor' });
    p.expectHttpError('/auth/guest');
    await p.page.goto('/');
    t.step('the page itself sees the signs');
    assert(await p.page.evaluate(() => navigator.webdriver === true), 'this browser does not say it is driven; the test proves nothing');
    t.step('the card is filled in like a person would, and the server refuses it');
    await fillCard(p.page, { name: p.name });
    await p.page.click(submit);
    await seen(p.page, `${errorText}, #toasts .toast.bad`, { text: /human check failed/i, timeout: 15000 });
    assert(!(await p.page.evaluate(() => localStorage.getItem('drift.token'))), 'a driven browser got a login');
  }),
];
