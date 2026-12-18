// Replying to one message, in a private chat and in the Lounge
// (web/room/reply.js): the bar over the box, the quote on both pages, red
// for an answer to my own message, the jump, and a message that is gone.

import { assert, seen, unseen } from '../lib/check.mjs';
import { deliverFrame, knock, openDoor, said, sayInRoom, waitPhase } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const bubble = (page, text) => page.locator('.msg', { hasText: text });
const line = (page, text) => page.locator('#feed .line', { hasText: text });
const bar = '.reply-slot .reply-bar';

// Each test runs at laptop size and at phone size: the Reply button and the
// bar above the box must be on the screen and usable at both.
const privateReply = (size, phone) => test(`reply ${size}: a private message is answered, cancelled, quoted and found again`, ['REPLY-1', 'REPLY-2', 'REPLY-3', 'REPLY-4', 'REPLY-5', 'REPLY-6', 'REPLY-10'], async (t) => {
  const a = await t.person({ label: 'Rae', phone });
  const b = await t.person({ label: 'Sol' });
  t.step('a knock has no Reply (REPLY-10)');
  await knock(a.page, b.user.id, 'knock knock');
  await waitPhase(a.page, b.user.id, 'outgoing');
  assert(!(await a.page.locator('.convo [aria-label="Reply"]').count()), 'a knock offers Reply');
  await a.page.locator('.convo-head button[aria-label="Back"]').click();
  await a.page.keyboard.press('Escape');

  const c = await t.person({ label: 'Tam' });
  await openDoor(a, c, a.user, c.user); // c has the chat open; a wrote "hello from ..."
  t.step('Reply puts the message over the box (REPLY-1)');
  await bubble(a.page, `hi ${a.user.name}`).locator('[aria-label="Reply"]').click();
  await seen(a.page, bar, { text: `Replying to ${c.user.name}` });
  await seen(a.page, bar, { text: `hi ${a.user.name}` });
  assert(await a.page.evaluate(() => document.activeElement?.id === 'dm-input'), 'the cursor is not in the box after Reply');

  t.step('the X and Escape cancel, and the words stay (REPLY-2)');
  await a.page.fill('#dm-input', 'half a thought');
  await a.page.locator(`${bar} [aria-label="Cancel reply"]`).click();
  await unseen(a.page, bar);
  assert(await a.page.inputValue('#dm-input') === 'half a thought', 'cancelling the reply cleared the words');
  await bubble(a.page, `hi ${a.user.name}`).locator('[aria-label="Reply"]').click();
  await seen(a.page, bar);
  await a.page.press('#dm-input', 'Escape');
  await unseen(a.page, bar);
  await seen(a.page, `.convo[data-peer="${c.user.id}"]`); // Escape dropped the reply, not the chat

  t.step('a sent reply shows the quote on both pages (REPLY-3, REPLY-4)');
  await bubble(a.page, `hi ${a.user.name}`).locator('[aria-label="Reply"]').click();
  await a.page.fill('#dm-input', 'good to meet you');
  await a.page.press('#dm-input', 'Enter');
  await unseen(a.page, bar);
  const mineQuote = bubble(a.page, 'good to meet you').locator('.quote');
  await seen(a.page, '.msg.mine .quote', { text: `hi ${a.user.name}` });
  assert(!(await mineQuote.evaluate((el) => el.classList.contains('me'))), 'a quote of their message is red on my page');
  assert((await mineQuote.locator('b').textContent()) === c.user.name, 'the quote does not name who said it');
  const theirs = bubble(c.page, 'good to meet you').locator('.quote');
  await seen(c.page, '.msg .quote.me', { text: `hi ${a.user.name}` });
  assert((await theirs.locator('b').textContent()) === 'You', 'a quote of my own message does not say You');

  t.step('a tap on the quote lights the message (REPLY-5)');
  await mineQuote.click();
  await seen(a.page, '.msg.jumped', { text: `hi ${a.user.name}` });

  t.step('a message this page does not hold shows as gone (REPLY-6)');
  await deliverFrame(a.page, { type: 'dm', id: 2 ** 50, from: c.user.id, to: a.user.id, content: 'about that old thing', ts: Date.now() / 1000, reply_to: 12345 });
  await seen(a.page, '.msg .quote.gone', { text: 'A message that is no longer here' });
  assert(await a.page.locator('.msg .quote.gone').evaluate((el) => el.tagName !== 'BUTTON'), 'a gone quote can be tapped');
});

const loungeReply = (size, phone) => test(`reply ${size}: a Lounge line is answered, and an answer to mine is marked`, ['REPLY-7', 'REPLY-8'], async (t) => {
  const a = await t.person({ label: 'Uli', phone });
  const b = await t.person({ label: 'Vee' });
  const asked = said(`worst date you ever had on a ${size}`);
  await sayInRoom(a.page, asked);
  await seen(b.page, '#feed .line .text', { text: asked });
  t.step('Reply beside the line, then send (REPLY-7)');
  await line(b.page, asked).hover();
  await line(b.page, asked).locator('[aria-label="Reply"]').click();
  await seen(b.page, bar, { text: `Replying to ${a.user.name}` });
  const answer = said(`he ordered for me on a ${size}`);
  await b.page.fill('#room-input', answer);
  await b.page.press('#room-input', 'Enter');
  await unseen(b.page, bar);
  await seen(b.page, '#feed .line .quote', { text: asked });
  t.step('the one answered sees it marked like a mention (REPLY-8)');
  await seen(a.page, '#feed .line.at-me .quote.me', { text: asked });
  assert((await line(a.page, answer).locator('.quote b').textContent()) === 'You', 'an answer to my line does not say You');
  assert(!(await line(b.page, answer).evaluate((el) => el.classList.contains('at-me'))), 'my own reply is marked as a mention of me');
  t.step('the quote leads back to the line');
  await line(b.page, answer).locator('.quote').click();
  await seen(b.page, '#feed .line.jumped > .body > .text', { text: asked });
});

export default [
  privateReply('laptop', false), privateReply('phone', true),
  loungeReply('laptop', false), loungeReply('phone', true),
];
