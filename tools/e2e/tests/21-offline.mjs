// The offline page: opening Drift with no signal shows Drift's own page,
// kept on the phone by sw.js, and Drift opens again once the signal is
// back. Run in all three engines, since each has its own service worker.

import { assert, seen, until } from '../lib/check.mjs';
import { test } from '../lib/suite.mjs';

// KEPT is every file sw.js may keep: nothing else may ever be stored.
const KEPT = ['/offline.html', '/offline.js', '/style.css', '/v2.css',
  '/fonts/bricolage-grotesque-latin.woff2', '/fonts/instrument-sans-latin.woff2'];

// controlledByWorker waits until sw.js has installed and runs this page.
const controlledByWorker = (page) => until(() => page.evaluate(() => Boolean(navigator.serviceWorker?.controller)), 'sw.js to run the page', 20000);

const keptFiles = (page) => page.evaluate(async () => {
  const names = [];
  for (const key of await caches.keys()) {
    const cache = await caches.open(key);
    for (const req of await cache.keys()) names.push(new URL(req.url).pathname);
  }
  return names.sort();
});

const NAMES = {
  chromium: 'chromium opened with no signal shows Drift\'s page, then Drift once back',
  webkit: 'webkit opened with no signal shows Drift\'s page, then Drift once back',
  firefox: 'firefox keeps only the offline page, and the page works',
};
const COVERS = { chromium: ['OFFLINE-1', 'OFFLINE-2', 'OFFLINE-3', 'OFFLINE-4'], webkit: ['OFFLINE-1', 'OFFLINE-2', 'OFFLINE-3', 'OFFLINE-4'], firefox: ['OFFLINE-1', 'OFFLINE-3'] };

export default ['chromium', 'firefox', 'webkit'].map((engine) => test(`offline: ${NAMES[engine]}`, COVERS[engine], async (t) => {
  const a = await t.person({ label: 'Off', engine, serviceWorkers: 'allow' });
  await controlledByWorker(a.page);
  t.step('only the offline page and its files are kept on the device');
  const kept = await keptFiles(a.page);
  assert(kept.every((f) => KEPT.includes(f)), `sw.js kept something else: ${kept}`);
  assert(KEPT.every((f) => kept.includes(f)), `sw.js did not keep all of the offline page: ${kept}`);

  if (engine === 'firefox') {
    // Playwright cannot cut a Firefox worker off: setOffline does not reach
    // it, and a route stops the page before the worker sees it. So Firefox
    // checks the page itself; Chromium and WebKit walk the whole way.
    t.step('firefox: the offline page says so, and Try again finds no server');
    a.expectHttpError('/robots.txt');
    await a.page.goto('/offline.html');
    await a.page.route('**/robots.txt', (route) => route.abort('internetdisconnected'));
    await seen(a.page, '.topbar .brand b', { text: '.' });
    await a.page.locator('#try').click();
    await seen(a.page, '#status', { text: 'Still no internet.' });
    return;
  }
  t.step('no signal: opening Drift shows the offline page, with the brand and Try again');
  // With no signal the socket and the reachability check fail, as they should.
  // So does a face: WebKit leaves the open socket alive for a moment after
  // the cut, a line from a test running beside this one still arrives, and
  // its face cannot load. Made to happen on purpose, it failed every time.
  for (const part of ['/ws', '/robots.txt', '/avatar/']) a.expectHttpError(part);
  await a.page.context().setOffline(true);
  await a.page.goto('/');
  await seen(a.page, '.offline h1', { text: 'You are offline' });
  await seen(a.page, '.topbar .brand b', { text: '.' });
  await a.page.locator('#try').click();
  await seen(a.page, '#status', { text: 'Still no internet.' });

  t.step('the signal comes back: Drift opens by itself');
  await a.page.context().setOffline(false);
  await until(async () => (await a.page.locator('.offline').count()) === 0, 'Drift to open again', 20000);
  await seen(a.page, '.topbar .brand');
}, { timeout: 90000 }));
