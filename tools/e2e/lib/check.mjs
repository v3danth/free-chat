// Waiting and asserting on the page. Every wait has a timeout and says
// what it waited for, so a failure reads as the state the page never
// reached.

import { setTimeout as sleep } from 'node:timers/promises';

const WAIT_MS = 8000;

export class CheckError extends Error {}

export function assert(ok, message) {
  if (!ok) throw new CheckError(message);
}

// seen waits until selector (with text, if given) is visible, and returns
// its locator.
export async function seen(page, selector, { text, timeout = WAIT_MS } = {}) {
  const loc = page.locator(selector, text == null ? {} : { hasText: text }).first();
  try {
    await loc.waitFor({ state: 'visible', timeout });
  } catch {
    throw new CheckError(`never saw ${selector}${text == null ? '' : ` with "${text}"`} (${timeout} ms)`);
  }
  return loc;
}

// unseen waits until no visible element matches.
export async function unseen(page, selector, { text, timeout = WAIT_MS } = {}) {
  const loc = page.locator(selector, text == null ? {} : { hasText: text });
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    if (!(await loc.evaluateAll((els) => els.some((el) => el.checkVisibility())))) return;
    await sleep(100);
  }
  throw new CheckError(`${selector}${text == null ? '' : ` with "${text}"`} still showing after ${timeout} ms`);
}

// until polls fn until it returns something truthy, and returns that.
export async function until(fn, what, timeout = WAIT_MS) {
  const deadline = Date.now() + timeout;
  let last;
  while (Date.now() < deadline) {
    last = await fn();
    if (last) return last;
    await sleep(100);
  }
  throw new CheckError(`never got ${what} (${timeout} ms; last ${JSON.stringify(last)})`);
}

// still checks that fn stays falsy for ms: a move that must be refused.
export async function never(fn, what, ms = 1500) {
  const deadline = Date.now() + ms;
  while (Date.now() < deadline) {
    if (await fn()) throw new CheckError(`${what} happened, but it should not`);
    await sleep(100);
  }
}

// When it times out, the failure says which toasts and sheet errors were on
// screen instead, so an intermittent failure explains itself.
export async function toastSeen(page, text, timeout) {
  try {
    return await seen(page, '#toasts .toast', { text, timeout });
  } catch (ex) {
    const shown = await page.evaluate(() => ({
      toasts: [...document.querySelectorAll('#toasts .toast')].map((t) => t.textContent),
      sheetError: document.querySelector('dialog[open] .error-text')?.textContent || '',
    })).catch(() => null);
    throw new CheckError(`${ex.message}; on screen: ${JSON.stringify(shown)}`);
  }
}

// clearToasts removes the toasts on screen, so the next check sees only new ones.
export const clearToasts = (page) => page.evaluate(() => document.querySelectorAll('#toasts .toast').forEach((el) => el.remove()));

// TEXT_CONTRAST is the least contrast text needs against what is drawn
// behind it (WCAG 2, level AA).
const TEXT_CONTRAST = 4.5;

// contrastRatio is the WCAG 2 contrast of two opaque colours, each
// [r, g, b] from 0 to 255: 1 for the same colour, 21 for black on white.
export function contrastRatio(one, other) {
  const luminance = (rgb) => {
    const [r, g, b] = rgb.map((v) => {
      const c = v / 255;
      return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  const [light, dark] = [luminance(one), luminance(other)].sort((x, y) => y - x);
  return (light + 0.05) / (dark + 0.05);
}

// readable checks that every text in the element at selector is drawn at
// 4.5:1 or more against what is drawn behind it (WCAG AA). The colours in
// the CSS are not enough: the ended chat row was drawn at 55% opacity,
// which took its grey line from 6.5:1 to 2.5:1 (finding F89).
export async function readable(page, selector) {
  const texts = await until(() => page.evaluate(drawnTexts, selector), `the text of ${selector}`);
  const faint = texts
    .map((x) => ({ ...x, ratio: contrastRatio(x.fg, x.bg) }))
    .filter((x) => x.underFilter || x.ratio < TEXT_CONTRAST);
  assert(!faint.length, `${selector} draws text too faint to read (WCAG AA needs ${TEXT_CONTRAST}:1): ${faint.map(faintLine).join('; ')}`);
}

const rgbToCSS = (colour) => `rgb(${colour.map(Math.round).join(', ')})`;

// faintLine is what a failed readable says about one text.
const faintLine = (x) => (x.underFilter
  ? `"${x.text}" is under a CSS filter, which this check cannot measure`
  : `"${x.text}" is ${rgbToCSS(x.fg)} on ${rgbToCSS(x.bg)}, ${x.ratio.toFixed(2)}:1`);

// drawnTexts runs in the page. For each text shown in the element at
// selector it works out, from computed styles, the colour the text is
// drawn in and the colour drawn beside it. Going up from the text's
// element to the page, each element's background goes under what is
// already there, and its opacity fades the lot into what lies below; a
// white canvas is under everything, as in a browser. A colour is
// [r, g, b, a] with r, g and b already multiplied by a, so each step is a
// sum. Only the text's own ancestors are read, and filters are not worked
// out: a text under one is marked, so the check can refuse it. It finds
// and reads the element in one step, since a redraw can replace it in
// between (finding F77), and is null until the element shows text.
function drawnTexts(selector) {
  const root = document.querySelector(selector);
  if (!root) return null;
  const rgba = (css) => {
    const m = /^rgba?\(([\d.]+), ([\d.]+), ([\d.]+)(?:, ([\d.]+))?\)$/.exec(css);
    if (!m) throw new Error(`cannot read the colour "${css}"`);
    const alpha = m[4] === undefined ? 1 : Number(m[4]);
    return [Number(m[1]) * alpha, Number(m[2]) * alpha, Number(m[3]) * alpha, alpha];
  };
  const over = (top, under) => top.map((v, i) => v + (1 - top[3]) * under[i]);
  const canvas = [255, 255, 255, 1];
  const texts = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const el = walker.currentNode.parentElement;
    const text = walker.currentNode.data.trim();
    if (!text || !el.checkVisibility()) continue;
    let fg = rgba(getComputedStyle(el).color);
    let bg = [0, 0, 0, 0];
    let underFilter = false;
    for (let node = el; node; node = node.parentElement) {
      const style = getComputedStyle(node);
      const background = rgba(style.backgroundColor);
      const opacity = Number(style.opacity);
      fg = over(fg, background).map((v) => v * opacity);
      bg = over(bg, background).map((v) => v * opacity);
      underFilter ||= style.filter !== 'none';
    }
    texts.push({ text, fg: over(fg, canvas).slice(0, 3), bg: over(bg, canvas).slice(0, 3), underFilter });
  }
  return texts.length ? texts : null;
}
