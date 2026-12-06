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
