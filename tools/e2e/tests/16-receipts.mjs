// Read receipts: one "Seen" line in close chats, never on a knock or an
// open chat that is not close, and a switch on My card that turns them
// off both ways (web/room/receipts.js, internal/chat/receipts.go).

import { assert, never, seen, toastSeen, until } from '../lib/check.mjs';
import { dialogOpen, getCloser, openDoor, openMe, writeInChat } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const seenLine = (p, peer) => `.convo[data-peer="${peer.id}"] .seen-line`;
// tickOf is the label of the tick beside my message with text: "Sent" for
// one tick, "Read" for two.
const tickOf = (page, text) => page.locator('.msg.mine', { hasText: text }).locator('.tick').getAttribute('aria-label');

export default [
  test('receipts: Seen only in close chats, and the switch stops it both ways', ['RECEIPT-1', 'RECEIPT-2', 'RECEIPT-3'], async (t) => {
    const a = await t.person({ label: 'Lu' });
    const b = await t.person({ label: 'Mo' });
    await openDoor(a, b, a.user, b.user); // b has the chat open
    t.step('open, not close: no Seen');
    await writeInChat(a.page, 'are you there');
    await seen(b.page, '.msg', { text: 'are you there' });
    await never(async () => (await a.page.locator(seenLine(a, b.user)).count()) > 0, 'a Seen before getting closer');
    assert(await tickOf(a.page, 'are you there') === 'Sent', 'a message read before getting closer has more than one tick');

    t.step('close: Seen under my message once they read it');
    await getCloser(a, b, a.user, b.user);
    await writeInChat(a.page, 'now we are close');
    // Getting closer already showed Seen under the earlier message; it
    // moves down once Mo's page reports the new one.
    await until(async () => (await a.page.locator(seenLine(a, b.user)).evaluate((el) => el.previousElementSibling?.textContent).catch(() => '')).includes('now we are close'), 'Seen under the newest read message');
    // One time under the message, not two (F161): Seen takes the place
    // of the row's own time.
    const stampShown = await a.page.locator(seenLine(a, b.user)).evaluate((el) => getComputedStyle(el.previousElementSibling.querySelector('.stamp')).display);
    assert(stampShown === 'none', `the sent time still shows above Seen (display ${stampShown})`);
    for (const text of ['are you there', 'now we are close']) assert(await tickOf(a.page, text) === 'Read', `"${text}" was read but has one tick`);

    t.step('the switch off: neither side sees Seen');
    await openMe(b.page, 'My card');
    await dialogOpen(b.page, 'My card');
    await b.page.locator('dialog[open] .switch-row', { hasText: 'Read receipts' }).locator('input').uncheck();
    await toastSeen(b.page, 'Saved');
    await b.page.keyboard.press('Escape');
    await writeInChat(a.page, 'one more');
    await seen(b.page, '.msg', { text: 'one more' });
    await never(async () => {
      const text = await a.page.locator(seenLine(a, b.user)).evaluate((el) => el.previousElementSibling?.textContent).catch(() => '');
      return text.includes('one more');
    }, 'a Seen for a message read with receipts off');
    assert(await tickOf(a.page, 'one more') === 'Sent', 'two ticks for a message read with receipts off');
    await writeInChat(b.page, 'reply from Mo');
    await seen(a.page, '.msg', { text: 'reply from Mo' });
    await never(async () => (await b.page.locator(seenLine(b, a.user)).count()) > 0, 'Mo sees Seen with receipts off');
  }),
];
