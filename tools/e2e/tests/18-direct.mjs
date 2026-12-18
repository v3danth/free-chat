// Direct chats: while the server is over its limit, a close chat goes
// browser to browser over a WebRTC data channel (web/room/link.js,
// internal/chat/direct.go). The limit is SUITE_DIRECT_OVER, and bots are
// the crowd that passes it.

import { assert, never, seen, unseen, until } from '../lib/check.mjs';
import { getCloser, openDoor, writeInChat } from '../lib/drift.mjs';
import { SUITE_DIRECT_OVER } from '../lib/server.mjs';
import { test } from '../lib/suite.mjs';

const framesOf = (p, type) => p.page.evaluate((kind) => window.__e2e.frames[kind] || 0, type);
const openChannels = (p) => p.page.evaluate(() => window.__e2e.channels.filter((c) => c.readyState === 'open').length);
const channelMessages = (p) => p.page.evaluate(() => window.__e2e.channelMessages);
const bubble = (peer, text) => [`.convo[data-peer="${peer.id}"] .bubble`, { text }];
const seenLine = (peer) => `.convo[data-peer="${peer.id}"] .seen-line`;

// say sends text from one person and waits until both pages show it.
async function say(from, to, text) {
  await writeInChat(from.page, text);
  await seen(from.page, ...bubble(to.user, text));
  await seen(to.page, ...bubble(from.user, text));
}

export default [
  test('direct: a close chat leaves a full server and comes back', ['DIRECT-1', 'DIRECT-2', 'DIRECT-3', 'DIRECT-4', 'DIRECT-5', 'REPORT-19'], async (t) => {
    const a = await t.person({ label: 'Ana' });
    const b = await t.person({ label: 'Ben' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);

    t.step('the server has room: messages go through it');
    const serverBefore = await framesOf(b, 'dm');
    await say(a, b, 'before the crowd');
    assert(await framesOf(b, 'dm') === serverBefore + 1, 'the server carried the message');
    assert(await openChannels(a) === 0, 'no link while the server has room');

    t.step('a crowd arrives: the chat links');
    const crowd = [];
    for (let i = 0; i <= SUITE_DIRECT_OVER; i++) crowd.push(await t.bot('crowd'));
    await until(async () => (await framesOf(a, 'direct')) === 1 && (await framesOf(b, 'direct')) === 1, 'both pages hear the server is full');
    await until(async () => (await openChannels(a)) === 1 && (await openChannels(b)) === 1, 'the link opens on both pages');

    t.step('a message goes over the link, and the server sends none');
    const [dmA, dmB, overB] = [await framesOf(a, 'dm'), await framesOf(b, 'dm'), await channelMessages(b)];
    await say(a, b, 'over the link');
    await say(b, a, 'and back');
    assert(await framesOf(a, 'dm') === dmA && await framesOf(b, 'dm') === dmB, 'the server sent no dm for a direct message');
    assert(await channelMessages(b) > overB, 'the message came over the channel');

    t.step('Seen comes over the link too');
    await seen(b.page, seenLine(a.user));

    t.step('the flag on a message that came over the link reports the person: the server has no copy of the line');
    const theirs = b.page.locator(`.convo[data-peer="${a.user.id}"] .msg:not(.mine)`, { hasText: 'over the link' });
    const sent = b.page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/reports'));
    await theirs.hover();
    await theirs.locator('.msg-act[aria-label="Report"]').click();
    await b.page.locator('dialog[open] .chip[data-v="spam"]').click();
    await b.page.locator('dialog[open] button[type=submit]').click();
    const report = (await sent).postDataJSON();
    assert(report.target_type === 'user' && report.target_id === a.user.id, `the report from a direct chat: ${JSON.stringify(report)}`);
    await unseen(b.page, 'dialog[open]');

    t.step('the link closes: the next message goes through the server');
    await a.page.evaluate(() => window.__e2e.channels.forEach((c) => c.close()));
    await until(async () => (await openChannels(a)) === 0 && (await openChannels(b)) === 0, 'the link is closed on both pages');
    await say(a, b, 'after the link');
    assert(await framesOf(b, 'dm') === dmB + 1, 'the server carried the message again');

    t.step('the crowd leaves: every page hears the server has room');
    for (const bot of crowd) bot.close();
    await until(async () => (await framesOf(a, 'direct')) === 2 && (await framesOf(b, 'direct')) === 2, 'both pages hear the server has room');
    await say(b, a, 'room again');
    assert(await openChannels(a) === 0, 'no link once the server has room');
  }),

  test('direct: a chat that is not close stays on the server', ['DIRECT-6'], async (t) => {
    const a = await t.person({ label: 'Cy' });
    const b = await t.person({ label: 'Di' });
    await openDoor(a, b, a.user, b.user);
    for (let i = 0; i <= SUITE_DIRECT_OVER; i++) await t.bot('crowd');
    await until(async () => (await framesOf(a, 'direct')) === 1, 'the page hears the server is full');
    await never(async () => (await a.page.evaluate(() => window.__e2e.channels.length)) > 0, 'a link between people who are not close');
    const before = await framesOf(b, 'dm');
    await say(a, b, 'still through the server');
    assert(await framesOf(b, 'dm') === before + 1, 'the server carried the message');
  }),
];
