// index.html preloads every module app.js loads at startup, so the
// browser asks for them all at once instead of finding each one only after
// the module that imports it arrives (a round trip per level). Twelve had
// gone missing. Bundled, the server swaps these lines for its own; this
// keeps the unbundled page (development, or a host without BUNDLE_WEB) fast.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join, normalize } from 'node:path';

const WEB = new URL('../../../web/', import.meta.url).pathname;

function startupModules() {
  const seen = new Set();
  const stack = ['/app.js'];
  while (stack.length) {
    const file = stack.pop();
    if (seen.has(file)) continue;
    seen.add(file);
    const src = readFileSync(join(WEB, file), 'utf8');
    for (const m of src.matchAll(/^import [^'"]*['"]([^'"]+)['"]/gm)) stack.push(normalize(join(dirname(file), m[1])));
  }
  seen.delete('/app.js');
  return seen;
}

test('index.html preloads exactly the modules app.js loads at startup', () => {
  const preloads = new Set([...readFileSync(join(WEB, 'index.html'), 'utf8').matchAll(/modulepreload" href="([^"]+)"/g)].map((m) => m[1]));
  const wanted = startupModules();
  assert.deepEqual([...wanted].filter((m) => !preloads.has(m)).sort(), [], 'modules loaded at startup without a preload');
  assert.deepEqual([...preloads].filter((m) => !wanted.has(m)).sort(), [], 'preloads of modules nothing loads at startup');
});
