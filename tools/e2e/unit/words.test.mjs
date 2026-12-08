// The delete words (web/core/words.js). Once DELETED_ACCOUNT_DAYS is set,
// the server erases a deleted account that many days after the delete,
// so the delete sheet and the note after it must say by when signing in
// still brings it back; at 0 it waits for good, and they name no limit.
// The browser tests run with the setting on, so the words at 0 are
// checked here. Pure, so it runs without a server: node --test tools/e2e/unit

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { deleteHelpText, deletedText } from '../../../web/core/words.js';

test('at 0 the delete sheet names no limit', () => {
  const help = deleteHelpText('asha', 0);
  assert.match(help, /To bring the account back, sign in with your email and password\. If you forget your password/);
  assert.doesNotMatch(help, /within|erased/);
  assert.match(help, /Type your name, asha, to delete your account\.$/);
});

test('with the setting on, the delete sheet names the days', () => {
  assert.match(deleteHelpText('asha', 28),
    /sign in with your email and password within 28 days\. After that it is erased for good\. If you forget your password/);
  assert.match(deleteHelpText('asha', 1), /within 1 day\. After that/);
});

test('the note after a delete names the days only when they are set', () => {
  assert.equal(deletedText(0), 'Your account is switched off. Sign in with your email and password to bring it back.');
  assert.equal(deletedText(28),
    'Your account is switched off. Sign in with your email and password within 28 days to bring it back. After that it is erased for good.');
});
