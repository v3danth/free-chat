// Accessibility checks for the browser tests: axe-core run in the page
// (docs/design/accessibility.md), and what the page has said to a screen
// reader (web/core/announce.js).

import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';

const AXE_SOURCE = readFileSync(createRequire(import.meta.url).resolve('axe-core/axe.min.js'), 'utf8');

// The rules Drift is held to: WCAG 2.2 A and AA, and axe's best practice
// (landmarks, one main, a top heading).
const AXE_TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'];

// axeFailures runs axe-core on the page as it stands and returns each
// failed rule as one line: the rule, how bad, and the first places. The
// page's script policy forbids inline scripts, so the checker is run as an
// evaluated string, which the policy does not cover.
export async function axeFailures(page) {
  // A banner fading in is checked at rest, not halfway through its fade.
  await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== 'running' || a.effect?.getTiming().iterations === Infinity));
  if (!(await page.evaluate(() => !!window.axe))) await page.evaluate(AXE_SOURCE);
  const result = await page.evaluate((tags) => window.axe.run(document, { runOnly: { type: 'tag', values: tags } }), AXE_TAGS);
  return result.violations.map((v) => `${v.id} (${v.impact}): ${v.help} at ${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(', ')}`);
}

// heard is everything the page's live regions have said, oldest first.
export const heard = (page) => page.evaluate(() => [...document.querySelectorAll('.say p')].map((p) => p.textContent));
