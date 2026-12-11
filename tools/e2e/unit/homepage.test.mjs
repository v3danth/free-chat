// web/index.html holds the enter screen as plain HTML, so a search engine
// or a link preview that runs no script still reads the page. The app then
// draws the same screen over it (enterPage in web/session/enter.js). The
// two must say the same thing: a page that shows crawlers other words than
// it shows people is cloaking. Pure, so it runs without a server:
// node --test tools/e2e/unit

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFileSync } from 'node:fs';
import { HERO_POINTS, HOME_LINKS, t } from '../../../web/core/words.js';

// source reads a repo file as text.
const source = (path) => readFileSync(new URL(`../../../${path}`, import.meta.url), 'utf8');

const page = source('web/index.html');
const app = page.slice(page.indexOf('<div id="app">'), page.indexOf('<div id="toasts"'));

// texts lists the text inside every <tag> in the app's first HTML.
const texts = (tag) => [...app.matchAll(new RegExp(`<${tag}(?: [^>]*)?>([^<]*)</${tag}>`, 'g'))].map((m) => m[1]);

test('the first HTML has the words the enter screen draws', () => {
  assert.deepEqual(texts('h1'), [t('heroTonight')]);
  assert.deepEqual(texts('li'), HERO_POINTS);
  assert.deepEqual(texts('h2'), [t('seoTitle')]);
  assert.deepEqual(texts('p'), [t('heroTonightP'), t('seoP')]);
  assert.match(app, new RegExp(`<nav class="seo-links" aria-label="${t('seoLinks')}">`));
});

test('the first HTML has the footer links the enter screen draws', () => {
  const links = [...app.matchAll(/<a href="([^"]+)">([^<]*)<\/a>/g)].map((m) => [m[1], m[2]]);
  assert.deepEqual(links, HOME_LINKS);
});

test('the home page names no other site in its words', () => {
  assert.doesNotMatch(t('seoP'), /omegle|y99/i);
  assert.doesNotMatch(page.replaceAll('/omegle-alternative">Omegle alternative<', ''), /omegle|y99/i);
});

// The app draws over the first HTML without a jump only while both use
// the same tags and class names, in the same order. enter.js needs a
// browser to run, so its outline is read from its source.
test('the first HTML has the tags and classes the enter screen draws', () => {
  const enter = source('web/session/enter.js');
  const drawn = enter.slice(enter.indexOf('function enterPage('), enter.indexOf('\n}\n', enter.indexOf('function enterPage(')));
  const drawnOutline = [...drawn.matchAll(/h\('(\w+)', \{ class: '([^']+)'/g)].map((m) => [m[1], m[2]]);
  const htmlOutline = [...app.matchAll(/<(\w+) class="([^"]+)"/g)].map((m) => [m[1], m[2]]).filter(([, cls]) => cls !== 'brand');
  assert.ok(drawnOutline.length >= 7, 'enterPage was not found in enter.js');
  assert.deepEqual(htmlOutline, drawnOutline);
});

test('the first HTML has the brand the top bar draws', () => {
  assert.ok(source('web/ui/topbar.js').includes("h('span', { class: 'brand' }, 'Drift', h('b', {}, '.'))"), 'brand() changed: change index.html with it');
  assert.ok(app.includes('<header class="topbar"><span class="brand">Drift<b>.</b></span></header>'));
});

test('every class in the first HTML has a style', () => {
  const css = source('web/style.css') + source('web/v2.css');
  for (const [, cls] of app.matchAll(/class="([^"]+)"/g)) {
    assert.match(css, new RegExp(`\\.${cls}[\\s,{:.>]`), `no style for .${cls}`);
  }
});

// The home page is the flirting pitch, so its own words say who it is for.
test('the home page says in its words that it is for adults', () => {
  assert.match(t('seoP'), /adults 18 and over/);
});

// The public pages link to each other from every footer; the home page
// must not leave one out or call it by another name (internal/site).
test('the home page links to every landing page by its own name', () => {
  const landing = [...source('internal/site/pages.go').matchAll(/Path: "([^"]+)", Nav: "([^"]+)"/g)].map((m) => [m[1], m[2]]);
  assert.ok(landing.length >= 6, 'the landing pages were not found in pages.go');
  assert.deepEqual(HOME_LINKS.slice(0, landing.length), landing);
  const faces = source('internal/site/page.tmpl').match(/<a href="\/faces">([^<]+)<\/a>/)[1];
  assert.deepEqual(HOME_LINKS[landing.length], ['/faces', faces]);
});
