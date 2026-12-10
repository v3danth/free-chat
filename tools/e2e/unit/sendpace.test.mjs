// The per-minute message limit in the page (web/room/sendpace.js): it
// counts like the server's fixed window, warns when 3 or fewer are left,
// and says when sending works again (F134). Pure, so it runs without a
// server: node --test tools/e2e/unit

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { minuteLeft, sendAgainText, spendMinute } from '../../../web/room/sendpace.js';

const fresh = { limit: 12, seconds: 60, left: 12, resetAt: 0 };

test('the first message starts a window; the warning starts at 3 left', () => {
  let m = fresh;
  const warnings = [];
  for (let i = 0; i < 12; i++) {
    const r = spendMinute(m, 1000 + i);
    m = r.minute;
    warnings.push(r.warn);
  }
  assert.equal(m.resetAt, 1000 + 60 * 1000);
  assert.equal(minuteLeft(m, 2000), 0);
  assert.deepEqual(warnings.slice(0, 8), Array(8).fill(''));
  assert.deepEqual(warnings.slice(8), ['3 messages left this minute.', '2 messages left this minute.', '1 message left this minute.', '']);
});

test('the window ends: the whole limit is back', () => {
  const used = { ...fresh, left: 0, resetAt: 5000 };
  assert.equal(minuteLeft(used, 4999), 0);
  assert.equal(minuteLeft(used, 5000), 12);
  assert.equal(spendMinute(used, 6000).minute.left, 11);
});

test('the wait is said in whole seconds', () => {
  assert.equal(sendAgainText(41200), 'Slow down: you can send again in 42 seconds.');
  assert.equal(sendAgainText(800), 'Slow down: you can send again in a second.');
});

test('before hello there is no minute limit', () => {
  assert.equal(minuteLeft(null, 0), null);
});
