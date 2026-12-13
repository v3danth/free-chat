// Pages anyone can open: the landing pages, terms and privacy, robots.txt,
// sitemap.xml, and the faces page. Any console error fails the test.

import { assert, seen, until } from '../lib/check.mjs';
import { test } from '../lib/suite.mjs';

const PAGES = [
  ['PUBLIC-2', '/chat-with-strangers'], ['PUBLIC-3', '/anonymous-chat'], ['PUBLIC-4', '/talk-to-strangers'],
  ['PUBLIC-5', '/random-chat'], ['PUBLIC-6', '/terms'], ['PUBLIC-7', '/privacy'],
];

export default [
  test('public: landing, terms and privacy pages load cleanly', PAGES.map(([id]) => id), async (t) => {
    const p = await t.person({ label: 'Rex', kind: 'visitor' });
    for (const [, path] of PAGES) {
      t.step(path);
      const res = await p.page.goto(path);
      assert(res.status() === 200, `${path} answered ${res.status()}`);
      await seen(p.page, 'h1');
      assert((await p.page.title()).length > 10, `${path} has no real title`);
      const canonical = await p.page.locator('link[rel=canonical]').getAttribute('href');
      assert(canonical?.endsWith(path), `${path} canonical is ${canonical}`);
      assert(await p.page.locator('meta[name=description]').count() === 1, `${path} has no description`);
    }
  }),

  test('public: robots.txt and sitemap.xml', ['PUBLIC-8', 'PUBLIC-9'], async (t) => {
    const p = await t.person({ label: 'Sid', kind: 'visitor' });
    const robots = await (await p.page.request.get('/robots.txt')).text();
    for (const rule of ['Disallow: /admin', 'Disallow: /media/', 'Disallow: /ws', 'Disallow: /auth/']) assert(robots.includes(rule), `robots.txt lacks ${rule}`);
    // A sitemap needs full URLs, so the server makes one only when
    // PUBLIC_URL is set; robots.txt then names it.
    const res = await p.page.request.get('/sitemap.xml');
    if (res.status() === 404) {
      assert(!robots.includes('Sitemap:'), 'robots.txt names a sitemap the server does not serve');
      return;
    }
    const sitemap = await res.text();
    assert(robots.includes('Sitemap:'), 'robots.txt does not name the sitemap');
    for (const path of [...PAGES.map(([, x]) => x), '/faces']) assert(sitemap.includes(`${path}</loc>`), `sitemap.xml lacks ${path}`);
  }),

  test('public: the faces page', ['PUBLIC-10', 'PUBLIC-11', 'PUBLIC-12', 'PUBLIC-13', 'PUBLIC-14'], async (t) => {
    const p = await t.person({ label: 'Tia', kind: 'visitor' });
    await p.page.goto('/faces');
    const face = () => p.page.locator('#big-face').getAttribute('src');
    await until(async () => (await face())?.includes('night_owl'), 'the default face');
    await p.page.fill('#name', 'moon_walker');
    await until(async () => (await face())?.includes('moon_walker'), 'the face for a typed name');
    const before = await face();
    await p.page.locator('#gender .chip[data-v="male"]').click();
    await until(async () => (await face()) !== before && (await face()).includes('/male/'), 'the face for another gender');
    const wall = () => p.page.locator('#wall .tile span').allInnerTexts();
    const first = await wall();
    await p.page.click('#shuffle');
    await until(async () => (await wall()).join() !== first.join(), 'new names on the wall');
    await p.page.click('#enter-as');
    await seen(p.page, 'form.make-card');
    assert(await p.page.inputValue('form.make-card input[name=name]') === 'moon_walker', 'Use this name did not fill the name');
  }),

  test('public: the faces page: a face on the wall, Copy link, Save image, Start chatting', ['PUBLIC-15', 'PUBLIC-16', 'PUBLIC-17', 'PUBLIC-18'], async (t) => {
    const p = await t.person({ label: 'Wal', kind: 'visitor' });
    await p.page.goto('/faces');
    t.step('a face on the wall becomes the name and the big face');
    const tile = p.page.locator('#wall .tile').nth(3);
    const name = await tile.locator('span').innerText();
    await tile.click();
    await until(async () => (await p.page.inputValue('#name')) === name, 'the name box takes the tile\'s name');
    await until(async () => (await p.page.locator('#big-face').getAttribute('src'))?.includes(name), 'the big face for that name');
    t.step('Copy link copies this page\'s address and says so');
    await p.page.click('#copy');
    await seen(p.page, 'body', { text: 'Link copied.' });
    const copied = await p.page.evaluate(() => navigator.clipboard.readText());
    assert(copied === p.page.url(), `Copy link copied ${copied}, not ${p.page.url()}`);
    t.step('Save image downloads a picture');
    const [download] = await Promise.all([p.page.waitForEvent('download'), p.page.click('#save')]);
    assert(/\.(png|svg|webp|jpe?g)$/.test(download.suggestedFilename()), `Save image gave ${download.suggestedFilename()}`);
    t.step('Start chatting leads to the front page; the name from the wall is not carried over');
    await p.page.locator('.topbar a', { hasText: 'Start chatting' }).click();
    await seen(p.page, 'form.make-card');
    assert((await p.page.inputValue('form.make-card input[name=name]')) !== name, 'Start chatting carried the name over');
  }),

  test('public: every link under the front page opens its page, and Back returns to the front page', ['ENTRY-50'], async (t) => {
    const p = await t.person({ label: 'Lin', kind: 'visitor' });
    await p.page.goto('/');
    const links = await (await seen(p.page, 'footer.seo-foot nav.seo-links')).locator('a').evaluateAll((els) => els.map((el) => [el.getAttribute('href'), el.textContent]));
    assert(links.length >= 9, `the front page has ${links.length} links under it`);
    for (const [href, label] of links) {
      t.step(label);
      await p.page.locator('footer.seo-foot nav.seo-links a', { hasText: label }).first().click();
      await p.page.waitForURL(`**${href}`);
      await seen(p.page, 'h1');
      assert(!(await p.page.locator('footer.seo-foot').count()), `${href} is still the front page`);
      await p.page.goBack();
      await seen(p.page, 'footer.seo-foot nav.seo-links');
      assert(new URL(p.page.url()).pathname === '/', `Back from ${href} went to ${p.page.url()}`);
    }
  }),
];
