// Using Drift without sight, without a mouse, or with help from assistive
// technology (docs/design/accessibility.md): the accessibility checker on
// every main screen, what a screen reader is told, where focus goes, and
// the privacy guards that used to shut out such users.

import { axeFailures, heard } from '../lib/access.mjs';
import { assert, never, seen, unseen, until } from '../lib/check.mjs';
import {
  getCloser, openChatFromList, openDoor, openLeave, openMe, openProfile, said, sayInRoom, sendPlainPhoto, showSide, writeInChat,
} from '../lib/drift.mjs';
import { photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

// passesChecker runs axe-core on the screen as it is and fails with
// every broken rule.
async function passesChecker(t, page, screen) {
  t.step(`the checker on ${screen}`);
  const failures = await axeFailures(page);
  assert(!failures.length, `${screen} breaks ${failures.length} rules: ${failures.join(' | ')}`);
}

// hears waits until the page has said text to a screen reader.
async function hears(page, text) {
  try {
    await until(async () => (await heard(page)).some((s) => s.includes(text)), `"${text}"`);
  } catch {
    throw new Error(`the screen reader never heard "${text}"; it heard: ${JSON.stringify(await heard(page))}`);
  }
}

const screens = (size, phone) => test(`access ${size}: every main screen passes the accessibility checker`, ['ACCESS-1'], async (t) => {
  const v = await t.person({ label: 'Vis', kind: 'visitor', phone });
  await v.page.goto(t.base);
  await seen(v.page, '.enter form');
  await passesChecker(t, v.page, 'the front page');

  const a = await t.person({ label: 'Ama', phone });
  const b = await t.person({ label: 'Bo' });
  await sayInRoom(b.page, said('hello room'));
  await passesChecker(t, a.page, 'the Lounge');
  await showSide(a.page, 'Tonight');
  await passesChecker(t, a.page, 'Tonight');
  await openProfile(a.page, b.user.id);
  await passesChecker(t, a.page, 'a profile');
  await a.page.keyboard.press('Escape');
  await openDoor(a, b, a.user, b.user);
  await passesChecker(t, a.page, 'a private chat');
  await openLeave(a.page);
  await passesChecker(t, a.page, 'the Leave sheet');
  await a.page.keyboard.press('Escape');
  await showSide(a.page, 'Chats');
  await passesChecker(t, a.page, 'the Chats list');
  await openMe(a.page);
  await passesChecker(t, a.page, 'Me');
});

export default [
  screens('laptop', false),
  screens('phone', true),

  test('access: new messages are read out once, calmly, and each bubble says who wrote it', ['ACCESS-2', 'ACCESS-3', 'ACCESS-4'], async (t) => {
    const a = await t.person({ label: 'Ari' });
    const b = await t.person({ label: 'Bea' });
    const c = await t.person({ label: 'Cy' });
    await openDoor(a, b, a.user, b.user);

    t.step('a message in the chat on screen is read in full (ACCESS-2)');
    const words = said('can you hear me');
    await writeInChat(b.page, words);
    await hears(a.page, `${b.user.name}: ${words}`);
    const bubble = a.page.locator('.msg', { hasText: words });
    const spoken = await bubble.locator('.sr').first().textContent();
    assert(spoken.startsWith(`${b.user.name}, `), `the bubble does not say who wrote it: "${spoken}"`);
    const log = a.page.locator('#bubbles');
    assert(await log.getAttribute('role') === 'log' && (await log.getAttribute('aria-label')).includes(b.user.name), 'the chat is not a named log');

    t.step('a message from someone whose chat is not open is one short notice (ACCESS-4)');
    await openDoor(c, a, c.user, a.user);
    await openChatFromList(a.page, b.user.id);
    for (const n of [1, 2, 3]) await writeInChat(c.page, said(`ping ${n}`));
    await hears(a.page, `New message from ${c.user.name}`);
    await never(async () => (await heard(a.page)).filter((s) => s.includes(`New message from ${c.user.name}`)).length > 1,
      'a burst from one chat was announced more than once');
    assert(!(await heard(a.page)).some((s) => s.includes('ping')), 'the words of a chat that is not open were read out');

    t.step('a room line is read as who said what (ACCESS-3)');
    await showSide(a.page, 'Lounge');
    await a.page.evaluate(() => document.activeElement?.blur());
    const line = said('anyone up');
    await sayInRoom(c.page, line);
    await hears(a.page, `${c.user.name}: ${line}`);

    t.step('a burst of room lines is summed up (ACCESS-3)');
    // Three people at once, in the Lounge (room 1), as a busy room delivers
    // them; one person's burst is capped by the server.
    const bots = [await t.bot('Hal'), await t.bot('Ivy'), await t.bot('Jo')];
    for (const bot of bots) bot.send({ type: 'join', room_id: 1 });
    for (const [i, bot] of bots.entries()) for (const n of [1, 2]) bot.send({ type: 'chat', room_id: 1, content: said(`burst ${i}${n}`) });
    await hears(a.page, 'new messages in the room');
  }),

  test('access: sheets are named and give focus back; the @ list is a combobox', ['ACCESS-5', 'ACCESS-6'], async (t) => {
    const a = await t.person({ label: 'Dov' });
    const b = await t.person({ label: 'Eli' });
    await sayInRoom(b.page, said('hi'));

    t.step('a sheet has a name, and closing it puts focus back on its button (ACCESS-5)');
    await a.page.locator('.me-pill').focus();
    await a.page.keyboard.press('Enter');
    const sheet = await seen(a.page, 'dialog[open]');
    const labelled = await sheet.evaluate((d) => d.getAttribute('aria-label') || document.getElementById(d.getAttribute('aria-labelledby'))?.textContent);
    assert(labelled, 'the Me sheet has no name');
    await a.page.keyboard.press('Escape');
    await unseen(a.page, 'dialog[open]');
    await until(() => a.page.evaluate(() => document.activeElement?.classList.contains('me-pill')), 'focus did not come back to Me');

    t.step('typing @ opens a list the box points at; arrows move the pick; Escape closes only the list (ACCESS-6)');
    const line = a.page.locator('#feed .line', { hasText: 'hi' }).last();
    await line.hover();
    await line.locator('[aria-label="Reply"]').click();
    await seen(a.page, '.reply-slot .reply-bar');
    const box = a.page.locator('#room-input');
    await box.pressSequentially(`@${b.user.name.slice(0, 3)}`);
    await seen(a.page, '.mention-pop .mention-opt');
    assert(await box.getAttribute('role') === 'combobox' && await box.getAttribute('aria-expanded') === 'true', 'the box is not an open combobox');
    const active = await box.getAttribute('aria-activedescendant');
    assert(active && await a.page.locator(`#${active}[aria-selected="true"]`).count(), 'the box does not point at the picked row');
    await box.press('Escape');
    await unseen(a.page, '.mention-pop .mention-opt');
    assert(await box.getAttribute('aria-expanded') === 'false', 'the closed list is still marked open');
    await seen(a.page, '.reply-slot .reply-bar'); // the reply stayed
  }),

  test('access: the curtain lifts for the keyboard; a photo stays open when focus moves to another window', ['ACCESS-7', 'ACCESS-8'], async (t) => {
    const a = await t.person({ label: 'Fia' });
    const b = await t.person({ label: 'Gus' });
    await openDoor(a, b, a.user, b.user);

    t.step('the mouse leaving the window does not hide the chat (ACCESS-7)');
    await a.page.evaluate(() => document.documentElement.dispatchEvent(new MouseEvent('mouseleave')));
    await never(() => a.page.evaluate(() => document.body.hasAttribute('data-away')), 'the mouse leaving hid the chat');
    t.step('the window losing focus hides it; a key press shows it again');
    await a.page.evaluate(() => window.dispatchEvent(new Event('blur')));
    await seen(a.page, 'body[data-away]');
    await a.page.locator('#dm-input').press('a');
    await unseen(a.page, 'body[data-away]');

    t.step('a held photo stays open when another window takes focus (ACCESS-8)');
    await getCloser(a, b, a.user, b.user);
    await sendPlainPhoto(t.base, a, b.user.id, photoFile(71));
    await (await seen(b.page, '.bubbles .shot-btn.veiled')).click();
    await seen(b.page, 'dialog.lightbox[open] .viewer-stage');
    await b.page.evaluate(() => window.dispatchEvent(new Event('blur')));
    await never(async () => !(await b.page.locator('dialog.lightbox[open]').count()), 'losing focus closed the photo');
  }),

  test('access: the Accessibility settings in Me', ['ACCESS-9', 'ACCESS-10', 'ACCESS-11'], async (t) => {
    const a = await t.person({ label: 'Hap' });
    const b = await t.person({ label: 'Isa' });
    const panel = 'dialog[open] .dlg';
    const settings = async () => {
      await openMe(a.page, 'Accessibility');
      await seen(a.page, panel, { text: 'Read new room messages aloud' });
    };

    t.step('Off stops reading the room (ACCESS-9)');
    await settings();
    await a.page.locator(`${panel} [role="radio"]`, { hasText: 'Off' }).click();
    assert(await a.page.locator(`${panel} [role="radio"][aria-checked="true"]`).textContent() === 'Off', 'Off is not picked');
    await a.page.keyboard.press('Escape');
    await a.page.evaluate(() => document.activeElement?.blur());
    const quiet = said('nobody hears this');
    await sayInRoom(b.page, quiet);
    await seen(a.page, '#feed .line .text', { text: quiet });
    await never(async () => (await heard(a.page)).some((s) => s.includes(quiet)), 'the room was read with Off picked');

    t.step('Easier reading makes the text bigger and the page softer, and stays after a reload (ACCESS-10)');
    await settings();
    await a.page.locator(`${panel} .switch-row`, { hasText: 'Easier reading' }).locator('input').check();
    await seen(a.page, 'html.easy-read body');
    const look = () => a.page.evaluate(() => ({ size: getComputedStyle(document.documentElement).fontSize, bg: getComputedStyle(document.body).backgroundColor }));
    const easy = await look();
    assert(easy.size === '18px' && easy.bg === 'rgb(18, 18, 18)', `Easier reading did not change the page: ${JSON.stringify(easy)}`);
    await a.page.reload();
    await seen(a.page, '#feed');
    assert((await look()).size === '18px', 'Easier reading was lost on reload');

    t.step('Tap to show: one tap shows a held photo, the next hides it (ACCESS-11)');
    await settings();
    await a.page.locator(`${panel} .switch-row`, { hasText: 'Tap to show private photos' }).locator('input').check();
    await a.page.keyboard.press('Escape');
    await openDoor(b, a, b.user, a.user);
    await getCloser(b, a, b.user, a.user);
    await sendPlainPhoto(t.base, b, a.user.id, photoFile(72));
    await (await seen(a.page, '.bubbles .shot-btn.veiled')).click();
    const stage = await seen(a.page, 'dialog.lightbox[open] .viewer-stage', { text: 'Tap to show' });
    await stage.click();
    await seen(a.page, '.viewer-stage[data-shown][aria-pressed="true"]');
    await stage.click();
    await unseen(a.page, '.viewer-stage[data-shown]');
  }),

  test('access: skip link, errors that wait, phone profile buttons, high contrast', ['ACCESS-12', 'ACCESS-13', 'ACCESS-14', 'ACCESS-15'], async (t) => {
    const a = await t.person({ label: 'Jun' });
    const b = await t.person({ label: 'Kit' });
    const phone = await t.person({ label: 'Lia', phone: true, tab: 'Tonight' });

    t.step('the first Tab shows the skip link, which goes to the message box (ACCESS-12)');
    await a.page.evaluate(() => document.activeElement?.blur());
    await a.page.keyboard.press('Tab');
    await seen(a.page, '.skip-link:focus', { text: 'Skip to message box' });
    await a.page.keyboard.press('Enter');
    await until(() => a.page.evaluate(() => document.activeElement?.id === 'room-input'), 'the skip link did not reach the box');

    t.step('an error note stays, whole, until it is closed (ACCESS-13)');
    const long = 'A long reason for a refusal that does not fit on two lines of a note, so that a person who reads slowly or zooms in still sees all of it.';
    await a.page.evaluate(async (text) => (await import('/core/dom.js')).toast(text, true, 'e2e-error'), long);
    const note = await seen(a.page, '#toasts .toast.bad');
    await a.page.waitForTimeout(5000);
    await seen(a.page, '#toasts .toast.bad', { text: 'still sees all of it' });
    const cut = await note.locator('span').first().evaluate((el) => el.scrollHeight > el.clientHeight + 1);
    assert(!cut, 'the error is cut off');
    await note.locator('.toast-close').click();
    await unseen(a.page, '#toasts .toast.bad');

    t.step('a phone profile has Previous and Next as well as swipe (ACCESS-14)');
    await seen(phone.page, `.pcard[data-person="${b.user.id}"]`);
    await phone.page.click(`[data-key="card-${b.user.id}"]`);
    await seen(phone.page, 'dialog[open] [data-key="profile-next"]');
    await phone.page.keyboard.press('Escape');

    t.step('high contrast: a switch on and a switch off look different (ACCESS-15)');
    await a.page.emulateMedia({ forcedColors: 'active' });
    await openMe(a.page, 'Accessibility');
    const knobs = await a.page.locator('dialog[open] .switch').evaluateAll((els) => els.map((el) => `${el.checked}:${getComputedStyle(el, '::after').backgroundColor}`));
    const on = knobs.filter((k) => k.startsWith('true')).map((k) => k.split(':')[1]);
    const off = knobs.filter((k) => k.startsWith('false')).map((k) => k.split(':')[1]);
    assert(on.length && off.length && on[0] !== off[0], `in high contrast on and off look the same: ${knobs.join(', ')}`);
  }),
];
