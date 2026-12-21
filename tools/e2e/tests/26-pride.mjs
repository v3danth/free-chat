// Gender words, orientation and flag faces (docs/design/gender-and-pride.md):
// the card's Woman, Man and Other, the whole list behind Other and a word
// of one's own, orientation that stays private until shown, a face that
// wears a flag, and none of it where being LGBTQ is a crime.

import { assert, never, seen, until } from '../lib/check.mjs';
import { cardOf, openMe, openProfile, uniqueName, waitLive } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const form = 'form.make-card';
const submit = `${form} button[type=submit]`;
const list = 'dialog[open] .gender-sheet';
const myCard = 'dialog[open] form.dlg';

// enterWith fills the card's other fields and goes in.
async function enterWith(page, name) {
  await page.fill(`${form} input[name=name]`, name);
  await page.fill(`${form} input[name=age]`, '25');
  await page.setChecked(`${form} input[name=agree]`, true);
  await page.click(submit);
  await waitLive(page);
}

const meOnPage = (page) => page.evaluate(() => fetch('/me', { headers: { Authorization: `Bearer ${localStorage.getItem('drift.token')}` } }).then((r) => r.json()));

// faceOf is the face address a card on Tonight shows.
const faceOf = async (page, id) => (await cardOf(page, id)).evaluate((el) => el.querySelector('.photo')?.style.backgroundImage || '');

export default [
  test('pride: the card offers Woman, Man and Other; Other opens the whole list', ['PRIDE-1', 'PRIDE-2'], async (t) => {
    const p = await t.person({ label: 'Rae', kind: 'visitor' });
    const b = await t.person({ label: 'Sol' });
    await p.page.goto('/');

    t.step('three choices on the card (PRIDE-1)');
    const chips = await seen(p.page, `${form} [data-field=gender] .chips`);
    const words = await chips.locator('.chip').allTextContents();
    assert(words.join('|') === 'Woman|Man|Other', `the card shows ${words.join(', ')}`);

    t.step('Other opens the list; search narrows it; a pick shows on the card');
    await chips.locator('.chip', { hasText: 'Other' }).click();
    await seen(p.page, list, { text: 'Non-binary and more' });
    await p.page.fill(`${list} input[type=search]`, 'trans');
    const shown = await p.page.locator(`${list} .gender-row:visible`).allTextContents();
    assert(shown.join('|') === 'Trans woman|Transfeminine|Trans man|Transmasculine', `search showed ${shown.join(', ')}`);
    await p.page.locator(`${list} .gender-row`, { hasText: /^Trans woman$/ }).click();
    await seen(p.page, `${form} .chip[aria-pressed="true"]`, { text: 'Trans woman' });

    t.step('the word is saved, in the Women group, and others read it');
    const name = uniqueName('rae');
    await enterWith(p.page, name);
    const me = await meOnPage(p.page);
    assert(me.gender === 'female' && me.word === 'trans-woman', `saved ${me.gender} ${me.word}`);
    await until(async () => (await (await cardOf(b.page, me.id)).textContent()).includes('Trans woman, 25'), 'others read "Trans woman, 25"');

    t.step('a word of my own needs a group first (PRIDE-2)');
    const q = await t.person({ label: 'Uma', kind: 'visitor' });
    await q.page.goto('/');
    await q.page.locator(`${form} .chip`, { hasText: 'Other' }).click();
    await q.page.fill(`${list} .own-word input`, 'demi girl');
    await q.page.click(`${list} .own-word .btn`);
    await seen(q.page, `${list} .own-word .field-error`, { text: 'Pick who sees you' });
    await q.page.locator(`${list} .own-word .chip`, { hasText: 'Women' }).click();
    await q.page.click(`${list} .own-word .btn`);
    await seen(q.page, `${form} .chip[aria-pressed="true"]`, { text: 'demi girl' });
    await enterWith(q.page, uniqueName('uma'));
    const own = await meOnPage(q.page);
    assert(own.gender === 'female' && own.word === 'demi girl', `saved ${own.gender} ${own.word}`);
  }),

  test('pride: orientation stays private until shown; a flag goes on the face', ['PRIDE-3', 'PRIDE-4', 'PRIDE-5'], async (t) => {
    const a = await t.person({ label: 'Vic' });
    const b = await t.person({ label: 'Wen' });

    t.step('up to three words, private by default (PRIDE-3)');
    await openMe(a.page, 'My card');
    const field = a.page.locator(`${myCard} .field`, { hasText: 'Who I am into' });
    for (const word of ['Lesbian', 'Queer', 'Bisexual']) await field.locator('.chip', { hasText: new RegExp(`^${word}$`) }).click();
    await field.locator('.chip', { hasText: /^Asexual$/ }).click();
    await seen(a.page, `${myCard} .field small[aria-live]`, { text: 'Up to 3.' });
    await until(async () => (await a.api('GET', '/me')).data.orientation?.length === 3, 'three words saved');
    const profile = await openProfile(b.page, a.user.id);
    await never(async () => (await profile.textContent()).includes('Lesbian'), 'orientation shown while switched off', 1500);
    await b.page.keyboard.press('Escape');

    t.step('Show on my card puts it on the profile (PRIDE-4)');
    await a.page.locator(`${myCard} .switch-row`, { hasText: 'Show on my card' }).locator('input').check();
    await until(async () => (await a.api('GET', '/me')).data.show_orientation === true, 'the switch saved');
    // The card's update reaches Wen a moment after the save; an open
    // profile shows the card as it was when opened, so it is opened again.
    await until(async () => {
      const shown = await openProfile(b.page, a.user.id);
      const text = await shown.textContent();
      await b.page.keyboard.press('Escape');
      return text.includes('Lesbian, Queer, Bisexual');
    }, 'orientation on the profile');

    t.step('a flag goes on the face, for me and for others (PRIDE-5)');
    await a.page.locator(`${myCard} .flag-field .switch-row input`).check();
    await a.page.locator(`${myCard} .flag-field .chip`, { hasText: /^Trans$/ }).click();
    await until(async () => (await a.api('GET', '/me')).data.flag === 'trans', 'the flag saved');
    await until(async () => (await faceOf(b.page, a.user.id)).includes('/avatar/v3/flag-trans/'), 'the face wears the flag');
    const res = await b.page.request.get(`/avatar/v3/flag-trans/${encodeURIComponent(a.user.name.toLowerCase())}`);
    // A flag mask has an off-white outline (internal/avatar/flag.go) and
    // none of the gender colours.
    const svg = await res.text();
    assert(res.ok() && svg.includes('#F2EEE6') && !svg.includes('#FF8FC7'), 'the face is not a flag face');
  }),

  test('pride: nothing shows where being LGBTQ is a crime', ['PRIDE-6'], async (t) => {
    await t.server({ DEV_PLACE: 'NG/Nigeria/Lagos' });
    const a = await t.person({ label: 'Xan' });
    const b = await t.person({ label: 'Yul' });
    const saved = await a.api('PATCH', '/me', { word: 'trans-woman', orientation: ['lesbian'], show_orientation: true, flag: 'trans' });
    assert(saved.status === 200, `the save was refused: ${JSON.stringify(saved.data)}`);

    t.step('My card says why instead of offering the switches');
    await openMe(a.page, 'My card');
    await seen(a.page, `${myCard} .pride-risky`, { text: 'where being LGBTQ is a crime' });
    assert(!(await a.page.locator(`${myCard} .flag-field`).count()), 'the flag switch is offered');

    t.step('others see no word, orientation or flag');
    await never(async () => (await faceOf(b.page, a.user.id)).includes('flag-'), 'the face wears a flag', 1500);
    const profile = await openProfile(b.page, a.user.id);
    const text = await profile.textContent();
    assert(!text.includes('Lesbian') && !text.includes('Trans woman'), `the profile shows: ${text}`);
  }),
];
