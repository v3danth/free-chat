// Ad blockers hide elements by class name: their social and annoyance
// lists hide "share" buttons, ads, sponsors, popups. A laptop with one
// showed close chats with no Share button, because it was class share-btn.
// No class name in web/ may look like something those lists hide.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

const WEB = new URL('../../../web/', import.meta.url).pathname;
const BLOCKED = /^(share|social|ad|ads|advert|advertisement|sponsor|sponsored|promo|popup|newsletter|subscribe)([-_].*)?$|[-_](share|social|ad|ads|advert|sponsor|popup)([-_]|$)/;

function files(dir) {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    if (name === 'vendor' || name === 'flags' || name === 'icons') return [];
    if (statSync(full).isDirectory()) return files(full);
    return /\.(js|css|html)$/.test(name) ? [full] : [];
  });
}

function classNames(text) {
  const names = new Set();
  for (const m of text.matchAll(/class(?:Name)?:\s*[`'"]([^`'"]*)[`'"]/g)) m[1].split(/\s+/).forEach((n) => names.add(n));
  for (const m of text.matchAll(/class="([^"]*)"/g)) m[1].split(/\s+/).forEach((n) => names.add(n));
  for (const m of text.matchAll(/(?:^|[\s,>+~(])\.([a-z][a-z0-9_-]*)/gm)) names.add(m[1]);
  return [...names].filter((n) => /^[a-z]/.test(n));
}

test('no class name looks like something an ad blocker hides', () => {
  const found = [];
  for (const file of files(WEB)) {
    for (const name of classNames(readFileSync(file, 'utf8'))) {
      if (BLOCKED.test(name)) found.push(`${file.slice(WEB.length)}: .${name}`);
    }
  }
  assert.deepEqual(found, []);
});

test('the pattern catches what it must', () => {
  for (const name of ['share-btn', 'share', 'social-links', 'ad', 'ad-slot', 'top-ad', 'sponsored', 'popup']) assert.match(name, BLOCKED, name);
  for (const name of ['attach-btn', 'add', 'address', 'admin', 'shadow', 'door-banner', 'avatar']) assert.doesNotMatch(name, BLOCKED, name);
});
