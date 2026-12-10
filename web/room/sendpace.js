// Drift: the per-minute message limit, counted in the page like the
// server's fixed window (internal/ratelimit), so it can warn before the
// server refuses and say when sending works again (F134). Pure: no page
// state, so tools/e2e/unit tests it without a browser.

import { t } from '../core/words.js';

// WARN_AT is how few messages left this minute start a quiet warning.
const WARN_AT = 3;

// sendAgainText says when a sender who used up the minute may send again.
export const sendAgainText = (ms) => {
  const s = Math.ceil(ms / 1000);
  return s > 1 ? t('sendAgainIn', { s }) : t('sendAgainSoon');
};

// minuteLeft is how many messages minute m has left at now, or null
// before hello said the limit. The server's window starts with the first
// message after the last one ended.
export function minuteLeft(m, now) {
  if (!m) return null;
  return now >= m.resetAt ? m.limit : m.left;
}

// spendMinute is minute m after one more message at now, and the warning
// to show, if few are left.
export function spendMinute(m, now) {
  const next = now >= m.resetAt
    ? { ...m, left: m.limit - 1, resetAt: now + m.seconds * 1000 }
    : { ...m, left: Math.max(0, m.left - 1) };
  const { left } = next;
  const warn = left > 0 && left <= WARN_AT ? (left === 1 ? t('oneMessageLeft') : t('messagesLeft', { n: left })) : '';
  return { minute: next, warn };
}

