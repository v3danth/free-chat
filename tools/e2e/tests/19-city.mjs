// My city: a person picks their own city on My card, only from the country
// they are in (web/ui/city.js, internal/cities). The suite's addresses are
// private, which no database can place, so this test starts a server of
// its own that puts them in Mumbai, India (DEV_PLACE).

import { assert, seen, toastSeen, until } from '../lib/check.mjs';
import { dialogOpen, openMe, showSide } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const myCity = (page) => page.locator('dialog[open] #my-city');
const cityNote = (page) => page.locator('dialog[open] .city-row small');
const choices = (page) => page.locator('dialog[open] .city-field .choice');
const socketsOf = (page) => page.evaluate(() => window.__e2e.sockets.length);

export default [
  test('city: pick a city in my country, refuse one abroad, and go back to the guess', ['CITY-1', 'CITY-2', 'CITY-3', 'CITY-4', 'CITY-5', 'CITY-6', 'CITY-7'], async (t) => {
    await t.server({ DEV_PLACE: 'IN/India/Mumbai' });
    const a = await t.person({ label: 'Ravi', tab: 'Tonight' });
    const b = await t.person({ label: 'Asha', tab: 'Tonight' });
    await seen(a.page, '.tonight-head', { text: 'Tonight in Mumbai' });

    t.step('the row names the guess and where it came from');
    await openMe(a.page, 'My card');
    await dialogOpen(a.page, 'My card');
    await until(async () => (await myCity(a.page).textContent()) === 'Mumbai', 'the guessed city on My card');
    assert((await cityNote(a.page).textContent()) === 'In India. Guessed from your network.', 'the row says it is a guess');

    t.step('Change searches my country only');
    await a.page.locator('dialog[open] [data-key="city-change"]').click();
    await a.page.fill('#city-search', 'pu');
    await until(async () => (await choices(a.page).first().textContent().catch(() => '')) === 'Pune', 'Pune first for "pu"');
    await a.page.fill('#city-search', 'London');
    await seen(a.page, 'dialog[open] .city-field [role="status"]', { text: 'No city in India is called that.' });
    assert((await choices(a.page).count()) === 0, 'a city abroad is not offered');

    t.step('the server refuses a city abroad whatever the page sends');
    for (const city of ['London', 'Dubai', 'pune']) {
      const res = await a.api('PATCH', '/me', { city });
      assert(res.status === 400, `PATCH /me city ${city} answered ${res.status}, want 400`);
    }

    t.step('a tap saves, reconnects, and Tonight moves to the new city');
    const before = await socketsOf(a.page);
    await a.page.fill('#city-search', 'pun');
    await choices(a.page).filter({ hasText: /^Pune$/ }).click();
    await toastSeen(a.page, 'Saved');
    await until(async () => (await myCity(a.page).textContent()) === 'Pune', 'the picked city on My card');
    assert((await cityNote(a.page).textContent()) === 'In India. You picked this.', 'the row says it is my pick');
    await until(async () => (await socketsOf(a.page)) === before + 1, 'one new socket after the save');
    await a.page.keyboard.press('Escape');
    await seen(a.page, '.tonight-head', { text: 'Tonight in Pune' });

    t.step('others see the picked city on my card');
    // Asha hears of the move with the next presence batch: Ravi leaves
    // her city's list for the country's below it.
    await seen(b.page, '.people', { text: 'Also up in India' });
    await b.page.locator(`.pcard[data-person="${a.user.id}"] .photo`).click();
    await seen(b.page, '#person-sheet .facts-line', { text: 'Pune' });
    await b.page.keyboard.press('Escape');

    t.step('Use the guess goes back to Mumbai');
    await showSide(a.page, 'Tonight');
    await openMe(a.page, 'My card');
    await dialogOpen(a.page, 'My card');
    await a.page.locator('dialog[open] [data-key="city-change"]').click();
    await a.page.locator('dialog[open] [data-key="city-guess"]').click();
    await until(async () => (await myCity(a.page).textContent()) === 'Mumbai', 'the guess back on My card');
    await a.page.keyboard.press('Escape');
    await seen(a.page, '.tonight-head', { text: 'Tonight in Mumbai' });
  }),

  test('city: with no country the row is not there', ['CITY-8'], async (t) => {
    const p = await t.person({ label: 'Noor', tab: 'Tonight' });
    await openMe(p.page, 'My card');
    await dialogOpen(p.page, 'My card');
    assert((await p.page.locator('dialog[open] .city-field').count()) === 0, 'a City row with no country to pick in');
    const res = await p.api('PATCH', '/me', { city: 'Pune' });
    assert(res.status === 400, `a city was taken from someone with no country: ${res.status}`);
  }),
];
