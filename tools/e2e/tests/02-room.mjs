// The room: lines, the feed while reading back, @mentions, the limits on
// sending, a dropped socket, and a second tab.

import { assert, clearToasts, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  cardOf, deliverFrame, dialogOpen, dropSocket, fakeSocketDown, guestProof, helloCount, leaveDrift, meName, said, sayInRoom,
  openChatFromList, openDoor, sendRaw, showSide, signUpGuest, stayForNameHold, tryGuestSignUp, waitLive, writeInChat,
} from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const lineCount = (page) => page.locator('#feed .line').count();

// tag is a two-letter word for i: lines that differ only in a number count
// as the same line on the server (a reworded pitch), so a run of test
// lines differs in a word instead.
const tag = (i) => String.fromCharCode(97 + (i % 26)) + String.fromCharCode(97 + Math.floor(i / 26));

export default [
  test('room: too fast says when you can send again', ['COMPOSER-15'], async (t) => {
    const a = await t.person({ label: 'Ren' });
    await showSide(a.page, 'Lounge');
    t.step('a RATE_LIMITED refusal names the wait');
    await deliverFrame(a.page, { type: 'error', error: 'slow down, you are sending too fast', code: 'RATE_LIMITED', retry_in: 30 });
    await toastSeen(a.page, 'Slow down: you can send again in 30 seconds.');
    await clearToasts(a.page);
    t.step('a line typed meanwhile stays in the box, and the page says when');
    const before = await lineCount(a.page);
    await a.page.fill('#room-input', 'still here');
    await a.page.press('#room-input', 'Enter');
    await toastSeen(a.page, 'Slow down: you can send again in');
    assert(await a.page.inputValue('#room-input') === 'still here', 'the refused line left the box');
    await never(async () => (await lineCount(a.page)) > before, 'a line went out while the minute was used up', 1500);
  }),

  test('room: send a line, mention someone, both see it', [
    'COMPOSER-1', 'COMPOSER-2', 'FEED-1', 'MENTION-1', 'MENTION-2', 'MENTION-3', 'MENTION-4', 'MENTION-5', 'MENTION-6',
    'MENTION-7', 'MENTION-22', 'PEOPLE-7', 'PERSON-1', 'PERSON-7', 'SCREEN-7', 'ROOM-1', 'ROOM-12',
  ], async (t) => {
    const a = await t.person({ label: 'Ada' });
    const b = await t.person({ label: 'Bo' });
    t.step('an empty line sends nothing');
    const before = await lineCount(a.page);
    await a.page.press('#room-input', 'Enter');
    await never(async () => (await lineCount(a.page)) !== before, 'an empty line was sent');
    t.step('a line reaches both');
    await sayInRoom(a.page, said('hello room from ada'));
    await seen(b.page, '#feed .line .text', { text: said('hello room from ada') });
    t.step('@ suggests names');
    // Bo must be on Ada's list before @ can suggest him; under load his
    // arrival reaches Ada later than his line. A long prefix keeps others
    // still online from earlier tests out of the short list.
    await until(() => a.page.locator(`[data-person="${b.user.id}"]`).count(), 'Bo on Ada\'s list');
    const prefix = b.name.slice(0, 8);
    await a.page.fill('#room-input', '');
    await a.page.type('#room-input', `hey @${prefix}`);
    await seen(a.page, '.mention-pop .mention-opt', { text: b.name });
    await a.page.press('#room-input', 'ArrowDown');
    await seen(a.page, '.mention-pop .mention-opt[aria-selected="true"]');
    await a.page.press('#room-input', 'Escape');
    await unseen(a.page, '.mention-pop');
    await a.page.type('#room-input', 'zzqq');
    await unseen(a.page, '.mention-pop');
    await a.page.fill('#room-input', '');
    await a.page.type('#room-input', `@${prefix}`);
    await seen(a.page, '.mention-pop .mention-opt');
    // Focus leaves the box and comes straight back: the close that leaving
    // set up must not shut the list (F79 in docs/test-plan.md).
    await a.page.evaluate(() => {
      const box = document.querySelector('#room-input');
      box.blur();
      box.focus();
    });
    await never(async () => !(await a.page.locator('.mention-pop').isVisible()), 'the @ list closed with the box in focus', 500);
    await a.page.locator('.pane.main .pane-head').click();
    await unseen(a.page, '.mention-pop');
    await a.page.fill('#room-input', '');
    await a.page.type('#room-input', `hi @${prefix}`);
    await seen(a.page, '.mention-pop .mention-opt', { text: b.name });
    await a.page.press('#room-input', 'Enter');
    assert(await a.page.inputValue('#room-input') === `hi @${b.name} `, 'picking a name did not write it');
    await a.page.type('#room-input', 'how are you');
    await a.page.press('#room-input', 'Enter');
    t.step('the mention is marked for the one mentioned');
    await seen(b.page, '#feed .line.at-me .mention.me', { text: `@${b.name}` });
    t.step('the Lounge is the main room: words and the GIF search, no photo and no voice note');
    await seen(a.page, '#room-head', { text: 'Lounge' });
    for (const sel of ['.pane.main .attach-btn:not(.attach-gif)', '.pane.main input[type=file]', '.pane.main .voice-btn']) {
      assert(!(await a.page.locator(sel).count()), `the Lounge composer has ${sel}`);
    }
    t.step('a person sheet opens from their card and closes on Escape');
    await cardOf(b.page, a.user.id);
    await b.page.click(`[data-key="card-${a.user.id}"]`);
    await dialogOpen(b.page, a.name);
    await b.page.keyboard.press('Escape');
    await unseen(b.page, 'dialog[open]');
  }),

  test('room: reading back while lines arrive', ['FEED-2', 'FEED-3', 'FEED-4', 'FEED-5', 'FEED-11'], async (t) => {
    const a = await t.person({ label: 'Cy' });
    const b = await t.person({ label: 'Di' });
    // Four bots share the filler: one person sending 16 lines at test speed
    // would trip the burst limit (5 lines in 5 seconds).
    const bots = [];
    for (let k = 0; k < 4; k++) bots.push(await t.bot(`fill${k}`));
    for (const bot of bots) bot.send({ type: 'join', room_id: 1 });
    for (let i = 1; i <= 16; i++) {
      bots[i % 4].send({ type: 'chat', room_id: 1, content: said(`filler line ${tag(i)} from cy`) });
      await seen(b.page, '#feed .line .text', { text: said(`filler line ${tag(i)} from cy`) });
    }
    await seen(b.page, '#feed .line .text', { text: said(`filler line ${tag(16)} from cy`) });
    const scrollUp = () => b.page.evaluate(() => {
      const feed = document.querySelector('#feed');
      feed.scrollTop = 0;
      feed.dispatchEvent(new Event('scroll'));
    });
    const atEnd = () => b.page.evaluate(() => {
      const f = document.querySelector('#feed');
      return f.scrollHeight - f.scrollTop - f.clientHeight < 80;
    });
    await scrollUp();
    await sayInRoom(a.page, said('news while reading 1'));
    await seen(b.page, '#feed-jump', { text: '1 new message' });
    await sayInRoom(a.page, said('news while reading 2'));
    await seen(b.page, '#feed-jump', { text: '2 new messages' });
    assert(!(await atEnd()), 'the reader was pulled down while reading');
    await b.page.click('#feed-jump');
    await unseen(b.page, '#feed-jump');
    assert(await atEnd(), 'the jump button did not go to the end');
    t.step('scrolling down to the end by hand also clears the button (FEED-11)');
    await scrollUp();
    await sayInRoom(a.page, said('news while reading 3'));
    await seen(b.page, '#feed-jump', { text: '1 new message' });
    await b.page.evaluate(() => {
      const feed = document.querySelector('#feed');
      feed.scrollTop = feed.scrollHeight;
      feed.dispatchEvent(new Event('scroll'));
    });
    await unseen(b.page, '#feed-jump');
    await scrollUp();
    await sayInRoom(b.page, said('my own line while reading'));
    await until(atEnd, 'my own line scrolling to the end');
  }),

  test('room: the same line over and over mutes the sender', ['COMPOSER-5', 'COMPOSER-13', 'SESSION-3'], async (t) => {
    const a = await t.person({ label: 'Eve' });
    for (let i = 0; i < 3; i++) await sayInRoom(a.page, 'same thing again');
    t.step('the browser keeps a fourth copy back');
    await a.page.fill('#room-input', 'same thing again');
    await a.page.press('#room-input', 'Enter');
    await toastSeen(a.page, 'You already sent that');
    assert((await a.page.inputValue('#room-input')) === 'same thing again', 'the held-back line left the box');
    await clearToasts(a.page);
    t.step('a client without that check (a bot) is muted by the server');
    await sendRaw(a.page, { type: 'chat', room_id: 1, content: 'same thing again' });
    await toastSeen(a.page, 'you are muted for 10 minutes');
    await clearToasts(a.page);
    await a.page.fill('#room-input', 'something new');
    await a.page.press('#room-input', 'Enter');
    await toastSeen(a.page, 'you are muted for now');
  }),

  test('room: lines without words count by their exact text', ['COMPOSER-14'], async (t) => {
    const a = await t.person({ label: 'Ola' });
    t.step('different lines without words all go out');
    for (const line of ['\u{1F602}', '\u{1F525}', '\u{1F44D}', '!!!']) {
      await sayInRoom(a.page, line);
      assert((await a.page.inputValue('#room-input')) === '', `"${line}" stayed in the box`);
    }
    assert(!(await a.page.locator('#toasts .toast', { hasText: 'You already sent that' }).count()), 'a different line without words was held back');
    t.step('the same one a fourth time stays in the box; sent anyway, the server mutes');
    // A fresh person, so these lines stay under the pace of 5 lines in 5 seconds.
    const b = await t.person({ label: 'Pia' });
    const fire = '\u{1F525}\u{1F525}\u{1F525}';
    for (let i = 0; i < 3; i++) await sayInRoom(b.page, fire);
    // An invisible character does not make it new: the server drops it first.
    for (const again of [fire, `${fire}\u{200B}`]) {
      await b.page.fill('#room-input', again);
      await b.page.press('#room-input', 'Enter');
      await toastSeen(b.page, 'You already sent that');
      assert((await b.page.inputValue('#room-input')) === again, `the held-back line ${JSON.stringify(again)} left the box`);
      await clearToasts(b.page);
    }
    await sendRaw(b.page, { type: 'chat', room_id: 1, content: fire });
    await toastSeen(b.page, 'you are muted for 10 minutes');
  }),

  test('room: links are refused with a warning, the third mutes; numbers are hidden', [
    'COMPOSER-11', 'COMPOSER-12', 'FEED-9',
  ], async (t) => {
    const a = await t.person({ label: 'Lin' });
    const b = await t.person({ label: 'Max' });
    await a.page.fill('#room-input', said('call me on 98765 43210 please'));
    await a.page.press('#room-input', 'Enter');
    await seen(b.page, '#feed .line', { text: said('call me on [hidden] please') });
    t.step('the browser keeps a link back, with the words in the box');
    await a.page.fill('#room-input', 'see hotpics.com');
    await a.page.press('#room-input', 'Enter');
    await toastSeen(a.page, 'Links to other websites are not allowed');
    assert((await a.page.inputValue('#room-input')) === 'see hotpics.com', 'the held-back link left the box');
    await clearToasts(a.page);
    t.step('a client without that check: two warnings, then a mute');
    for (const link of ['see hotpics.com', 'hotpics dot com']) {
      await sendRaw(a.page, { type: 'chat', room_id: 1, content: link });
      await toastSeen(a.page, 'Send more and you will be muted');
      await clearToasts(a.page);
    }
    await sendRaw(a.page, { type: 'chat', room_id: 1, content: 'join t.me/hotgroup' });
    await toastSeen(a.page, 'links to other websites, so you are muted for 10 minutes');
    await never(async () => (await b.page.locator('#feed .line', { hasText: 'hotpics' }).count()) > 0, 'a link reached the room');
  }),

  test('device: the socket carries the device signals; the id stays across a reload', ['DESK-32', 'DESK-53', 'DESK-54', 'DESK-56', 'DESK-57', 'DESK-58'], async (t) => {
    const a = await t.person({ label: 'Dev' });
    const params = () => a.page.evaluate(() => Object.fromEntries(new URL(window.__e2e.sockets.at(-1).url).searchParams));
    const first = await params();
    assert(/^[0-9a-f-]{36}$/.test(first.device), `device id: ${first.device}`);
    assert(/^[0-9a-f]{64}$/.test(first.print), `print: ${first.print}`);
    assert(/^[0-9a-f]{64}(\.[0-9a-f]{64}){3}$/.test(first.parts), `the print's parts and the render print (DESK-56, DESK-58): ${first.parts}`);
    await a.page.reload();
    await waitLive(a.page);
    const again = await params();
    assert(again.device === first.device && again.print === first.print && again.parts === first.parts, 'the signals changed across a reload');
    t.step('page zoom does not change the print (DESK-53)');
    await a.page.addInitScript(() => Object.defineProperty(window, 'devicePixelRatio', { get: () => 1.75 }));
    await a.page.reload();
    await waitLive(a.page);
    const zoomed = await params();
    assert(zoomed.print === first.print && zoomed.parts === first.parts, 'a zoomed page sent another print');
    t.step('a taller taskbar changes the screen part only, never the print (DESK-57)');
    await a.page.addInitScript(() => Object.defineProperty(screen, 'availHeight', { get: () => screen.height - 123 }));
    await a.page.reload();
    await waitLive(a.page);
    const docked = await params();
    const [screenPart, ...otherParts] = docked.parts.split('.');
    assert(docked.print === first.print, 'the taskbar changed the print');
    assert(screenPart !== first.parts.split('.')[0] && otherParts.join('.') === first.parts.split('.').slice(1).join('.'),
      `the taskbar did not change the screen part alone: ${docked.parts} after ${first.parts}`);
    t.step('another way of drawing changes the render print only (DESK-58)');
    await a.page.addInitScript(() => {
      const draw = HTMLCanvasElement.prototype.toDataURL;
      HTMLCanvasElement.prototype.toDataURL = function toDataURL(...args) { return `${draw.apply(this, args)}x`; };
    });
    await a.page.reload();
    await waitLive(a.page);
    const drawn = await params();
    const before = docked.parts.split('.');
    const after = drawn.parts.split('.');
    assert(drawn.print === first.print && after.slice(0, 3).join('.') === before.slice(0, 3).join('.') && after[3] !== before[3],
      `the drawing did not change the render print alone: ${drawn.parts} after ${docked.parts}`);
    t.step('a slow render print still reaches the first socket of a page load: it waits for it (F129)');
    await a.page.addInitScript(() => {
      const render = OfflineAudioContext.prototype.startRendering;
      OfflineAudioContext.prototype.startRendering = function startRendering() {
        return new Promise((resolve) => { setTimeout(resolve, 700); }).then(() => render.call(this));
      };
    });
    await a.page.reload();
    await waitLive(a.page);
    const slow = await params();
    assert(slow.parts.split('.').length === 4, `the first socket went without the render print: ${slow.parts}`);
    t.step('the id comes back when one or two of its three places are cleared (DESK-54)');
    const clears = {
      'local storage': () => localStorage.removeItem('drift.device'),
      'local storage and the cookie': () => {
        localStorage.removeItem('drift.device');
        document.cookie = 'drift.device=; Max-Age=0; Path=/';
      },
    };
    for (const [what, clear] of Object.entries(clears)) {
      await a.page.evaluate(clear);
      await a.page.reload();
      await waitLive(a.page);
      await until(async () => (await a.page.evaluate(() => localStorage.getItem('drift.device'))) === first.device, `the same id after clearing ${what}`);
    }
  }),

  test('room: sending too fast is refused', ['COMPOSER-4'], async (t) => {
    const a = await t.person({ label: 'Fay' });
    for (let i = 0; i < 31; i++) {
      await a.page.fill('#room-input', `quick line ${tag(i)}`);
      await a.page.press('#room-input', 'Enter');
    }
    await toastSeen(a.page, 'slow down, you are sending too fast');
  }),

  test('room: a dropped socket reconnects and the room comes back', [
    'CONN-6', 'CONN-8', 'CONN-13', 'CONN-12', 'SESSION-9', 'FEED-6',
  ], async (t) => {
    const a = await t.person({ label: 'Gus' });
    const b = await t.person({ label: 'Hal' });
    await sayInRoom(b.page, said('before the drop'));
    await seen(a.page, '#feed .line .text', { text: said('before the drop') });
    const hellos = await helloCount(a.page);
    t.step('a send while the socket is down is refused out loud');
    await fakeSocketDown(a.page);
    await a.page.fill('#room-input', 'typed while down');
    await a.page.press('#room-input', 'Enter');
    await seen(a.page, '#toasts .toast.bad', { text: 'Reconnecting...' });
    t.step('the server drops the socket');
    await dropSocket(a.page);
    await toastSeen(a.page, 'Reconnecting...');
    await waitLive(a.page, hellos);
    await seen(a.page, '#feed .line .text', { text: said('before the drop') });
    await sayInRoom(a.page, said('after the drop'));
    await seen(b.page, '#feed .line .text', { text: said('after the drop') });
    t.step('a blip never shows the offline bar');
    assert(!(await a.page.locator('#offline').count()), 'a single drop showed the offline bar');
  }),

  test('room: a tab back in view checks its socket; a dead one reconnects', ['CONN-18', 'CONN-19'], async (t) => {
    const a = await t.person({ label: 'Ivo' });
    // setHidden fakes the tab going out of view and back, as a phone does
    // when the screen locks.
    const setHidden = (hidden) => a.page.evaluate((h) => {
      Object.defineProperty(document, 'hidden', { configurable: true, get: () => h });
      document.dispatchEvent(new Event('visibilitychange'));
    }, hidden);
    const hellos = await helloCount(a.page);
    t.step('a live socket answers: no reconnect');
    await setHidden(true);
    await setHidden(false);
    await never(async () => (await helloCount(a.page)) !== hellos, 'a live socket reconnected', 6500);
    t.step('a socket that died without closing (frames go nowhere) is closed and replaced');
    await setHidden(true);
    await a.page.evaluate(() => {
      const ws = window.__e2e.sockets.at(-1);
      ws.send = () => {}; // nothing reaches the server, as on a dead network path
    });
    await setHidden(false);
    await waitLive(a.page, hellos);
    await sayInRoom(a.page, said('back after the screen lock'));
  }),

  test('people: Tonight is kept while on the Lounge: no rebuild, joins already there', ['PEOPLE-20'], async (t) => {
    const a = await t.person({ label: 'Jem' });
    await showSide(a.page, 'Tonight');
    await seen(a.page, '.tonight');
    await showSide(a.page, 'Lounge');
    t.step('a join while on the Lounge reaches the hidden pane');
    const b = await t.person({ label: 'Kip' });
    await until(() => a.page.locator(`#side [data-person="${b.user.id}"]`).count(), 'the newcomer on the hidden pane');
    await a.page.evaluate(() => { document.querySelector('#side .tonight').dataset.e2eMark = 'same'; });
    t.step('switching back shows that pane, not a rebuilt one');
    await showSide(a.page, 'Tonight');
    await seen(a.page, `[data-person="${b.user.id}"]`);
    const same = await a.page.evaluate(() => document.querySelector('#side .tonight')?.dataset.e2eMark === 'same');
    assert(same, 'switching back to Tonight rebuilt the pane');
  }),

  test('room: the server stays down: the offline bar, Try now, and back', [
    'CONN-13', 'CONN-14', 'CONN-15', 'CONN-16',
  ], async (t) => {
    const a = await t.person({ label: 'Lou' });
    a.expectHttpError('/me');
    a.expectHttpError('/ws');
    a.expectHttpError('/auth/logout');
    a.expectHttpError('/auth/challenge'); // the enter screen after Leave, still offline
    a.expectHttpError('/avatar/');
    const bar = '#offline';
    const socketCount = () => a.page.evaluate(() => window.__e2e.sockets.length);
    t.step('the first reconnect fails too: the bar shows');
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    await toastSeen(a.page, 'Reconnecting...');
    await seen(a.page, bar, { text: 'Offline. Trying to reconnect...' });
    t.step('Try now tries at once, without waiting for the next try');
    const before = await socketCount();
    await a.page.locator(`${bar} button`, { hasText: 'Try now' }).click();
    await until(async () => (await socketCount()) > before, 'a new socket right after Try now', 300);
    await seen(a.page, `${bar} button:not([disabled])`, { text: 'Try now' });
    t.step('back online: Try now reconnects and the bar goes');
    const hellos = await helloCount(a.page);
    await a.ctx.setOffline(false);
    await a.page.locator(`${bar} button`, { hasText: 'Try now' }).click();
    await waitLive(a.page, hellos);
    await unseen(a.page, bar);
    t.step('Leave while offline ends the session and the bar');
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    await seen(a.page, bar);
    await leaveDrift(a.page);
    await seen(a.page, 'form.make-card .error-text', { text: 'You left the room.' });
    await unseen(a.page, bar);
  }),

  test('room: Leave right after a drop stops the retries', ['CONN-9'], async (t) => {
    const a = await t.person({ label: 'Mo' });
    a.expectHttpError('/ws');
    for (const path of ['/me', '/auth/logout', '/auth/challenge', '/avatar/']) a.expectHttpError(path);
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    await leaveDrift(a.page);
    await seen(a.page, 'form.make-card .error-text', { text: 'You left the room.' });
    const sockets = await a.page.evaluate(() => window.__e2e.sockets.length);
    await never(async () => (await a.page.evaluate(() => window.__e2e.sockets.length)) > sockets, 'a retry after Leave', 1500);
    await never(() => a.page.locator('#offline').count(), 'the offline bar after Leave', 300);
  }),

  test('room: a message typed while the socket is down is kept', ['COMPOSER-3'], async (t) => {
    const a = await t.person({ label: 'Ivy' });
    await fakeSocketDown(a.page);
    await a.page.fill('#room-input', 'please do not lose me');
    await a.page.press('#room-input', 'Enter');
    await toastSeen(a.page, 'Reconnecting...');
    assert(await a.page.inputValue('#room-input') === 'please do not lose me', 'the unsent message was cleared');
  }),

  test('room: a reconnect keeps the half-typed line', ['COMPOSER-10'], async (t) => {
    const a = await t.person({ label: 'Jo' });
    const hellos = await helloCount(a.page);
    await a.page.fill('#room-input', 'half typed');
    await dropSocket(a.page);
    await waitLive(a.page, hellos);
    assert(await a.page.inputValue('#room-input') === 'half typed', 'the reconnect wiped the half-typed line');
  }),

  test('room: the login is refused on reconnect (name taken while offline)', [
    'CONN-14', 'CONN-16', 'SCREEN-8', 'SESSION-4',
  ], async (t) => {
    const a = await t.person({ label: 'Kit' });
    a.expectHttpError('/me');
    a.expectHttpError('/ws');
    // Tonight is kept current while hidden: a newcomer's face may be asked
    // for while this page is offline on purpose.
    a.expectHttpError('/avatar/');
    await stayForNameHold(a.page);
    t.step('offline: the reconnect fails while connecting');
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    await toastSeen(a.page, 'Reconnecting...');
    t.step('someone takes the guest name once its wait is over');
    // The name waits REJOIN_GRACE (4 seconds in this suite) for its owner
    // first, so the tries before that are refused. Each try comes from
    // its own address: one address may make only a few cards (F130).
    let tries = 0;
    await until(async () => (await signUpGuest(t.base, `10.250.1.${++tries}`, { name: a.name }).catch(() => null)), 'the name to be free', 15000);
    await a.ctx.setOffline(false);
    await seen(a.page, 'form.make-card .error-text', { text: 'someone took your name while you were away, pick another', timeout: 20000 });
  }, { timeout: 60000 }),

  test('room: a name waits for its owner while they are away', ['SESSION-12'], async (t) => {
    const a = await t.person({ label: 'Kai' });
    a.expectHttpError('/ws');
    a.expectHttpError('/me');
    a.expectHttpError('/avatar/');
    const watcher = await t.bot('kaiw');
    // Solved first: the name waits only 4 seconds in this suite, and the
    // refusal must come inside them.
    const ip = '10.250.2.7';
    const proof = await guestProof(t.base, ip);
    await stayForNameHold(a.page);
    t.step('offline: the socket drops and stays down');
    const hellos = await helloCount(a.page);
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    // Once the room hears they left, the name is held, not online.
    await watcher.waitFrame('presence', (f) => f.event === 'leave' && f.user_id === a.user.id);
    t.step('someone asks for the name while they are away');
    const taken = await tryGuestSignUp(t.base, ip, { name: a.name.toUpperCase() }, proof);
    assert(taken.status === 409 && taken.data?.error === 'someone here is using that name',
      `a name was handed out while its owner was away: ${taken.status} ${JSON.stringify(taken.data)}`);
    assert((await a.api('GET', '/me')).status === 200, 'the session ended while they were away');
    t.step('back online: the same session and name');
    await a.ctx.setOffline(false);
    await until(async () => (await helloCount(a.page)) > hellos, 'the hello after the drop', 20000);
    assert(await meName(a.page) === a.name, 'came back as someone else');
  }, { timeout: 60000 }),

  test('room: Leave frees the name at once', ['SESSION-13'], async (t) => {
    const a = await t.person({ label: 'Lev' });
    // Solved first, so the sign-up comes well inside the 4 second wait a
    // dropped connection gets: a name held after Leave would be refused.
    const ip = '10.250.3.7';
    const proof = await guestProof(t.base, ip);
    await stayForNameHold(a.page);
    const loggedOut = a.page.waitForResponse((r) => r.url().endsWith('/auth/logout'));
    await leaveDrift(a.page);
    await seen(a.page, 'form.make-card .error-text', { text: 'You left the room.' });
    assert((await loggedOut).status() === 204, 'the logout was refused');
    t.step('someone new takes the name at once');
    const again = await tryGuestSignUp(t.base, ip, { name: a.name }, proof);
    assert(again.status === 201, `the name was held after Leave: ${again.status} ${JSON.stringify(again.data)}`);
  }),

  test('room: a second tab takes over, Use here takes it back, Leave ends both', [
    'SESSION-5', 'SESSION-6', 'SESSION-7', 'SCREEN-9', 'SCREEN-14', 'SCREEN-15', 'CONN-10', 'CONN-11',
  ], async (t) => {
    const a = await t.person({ label: 'Lu' });
    const tab2 = await a.newTab();
    await tab2.goto('/');
    await waitLive(tab2);
    await seen(a.page, '.enter-main .hero p', { text: 'Drift is open in another tab.' });
    t.step('Use here');
    const hellos = await helloCount(a.page);
    await a.page.locator('button', { hasText: 'Use here' }).click();
    await waitLive(a.page, hellos);
    await seen(tab2, '.enter-main .hero p', { text: 'Drift is open in another tab.' });
    await sayInRoom(a.page, said('back in the first tab'));
    t.step('Leave in the live tab ends the other one too');
    await leaveDrift(a.page);
    await seen(a.page, 'form.make-card .error-text', { text: 'You left the room.' });
    await seen(tab2, 'form.make-card .error-text', { text: 'You left the room.' });
  }),

  test('room: Tonight fills and empties; a person who left', [
    'PEOPLE-1', 'PEOPLE-3', 'PEOPLE-4', 'PEOPLE-6', 'PEOPLE-18', 'PERSON-2', 'PERSON-6',
  ], async (t) => {
    const a = await t.person({ label: 'Mel', tab: 'Tonight' });
    const others = () => a.page.locator('#side .pcard').count();
    await until(async () => (await others()) === 0, 'an empty room', 15000);
    await seen(a.page, '.people.tonight .empty', { text: 'Nobody else is up right now.' });
    await seen(a.page, '#here-count', { text: '1 here now' });
    t.step('someone joins while Tonight is hidden');
    await showSide(a.page, 'Chats');
    const b = await t.person({ label: 'Nat' });
    await sayInRoom(b.page, said('nat was here'));
    await showSide(a.page, 'Tonight');
    await seen(a.page, `[data-key="card-${b.user.id}"]`);
    await seen(a.page, '#here-count', { text: '2 here now' });
    t.step('Knock from their card sheet');
    await a.page.click(`[data-key="card-${b.user.id}"]`);
    await a.page.locator('dialog[open] .btn.primary', { hasText: 'Knock' }).click();
    await seen(a.page, `.convo[data-peer="${b.user.id}"][data-phase="none"]`);
    await showSide(a.page, 'Tonight');
    t.step('they leave: the card goes, Tonight is empty, their name says they left');
    await b.page.close();
    await unseen(a.page, `[data-key="card-${b.user.id}"]`);
    await seen(a.page, '.people.tonight .empty');
    await showSide(a.page, 'Lounge');
    const line = a.page.locator('#feed .line', { hasText: said('nat was here') });
    await line.locator('.meta button.who-name').click();
    await toastSeen(a.page, `${b.name} left.`);
  }),

  test('room: a second look before a flagged line goes out', [
    'COMPOSER-6 (fake frame)', 'COMPOSER-7 (fake frame)', 'COMPOSER-8 (fake frame)', 'COMPOSER-9 (fake frame)',
  ], async (t) => {
    const a = await t.person({ label: 'Oak' });
    const reconsider = { type: 'error', code: 'RECONSIDER', error: 'this might land badly. Send it anyway?' };
    await sayInRoom(a.page, said('a flagged line'));
    await deliverFrame(a.page, reconsider);
    await dialogOpen(a.page, 'Send this as it is?');
    await seen(a.page, 'dialog[open] .knock-quote', { text: said('a flagged line') });
    await a.page.locator('dialog[open] button', { hasText: 'Edit' }).click();
    await unseen(a.page, 'dialog[open]');
    assert(await a.page.inputValue('#room-input') === said('a flagged line'), 'Edit did not put the words back');
    await a.page.press('#room-input', 'Enter');
    await deliverFrame(a.page, reconsider);
    const before = await a.page.locator('#feed .line .text', { hasText: said('a flagged line') }).count();
    await a.page.locator('dialog[open] button', { hasText: 'Send anyway' }).click();
    await until(async () => (await a.page.locator('#feed .line .text', { hasText: said('a flagged line') }).count()) > before, 'the line sent anyway');
    t.step('a blocked word is refused out loud');
    await deliverFrame(a.page, { type: 'error', code: 'INVALID', error: 'your message contains words that are not allowed' });
    await toastSeen(a.page, 'your message contains words that are not allowed');
  }),

  test('people: newest first; women only; "Nobody right now" leaves Tonight', [
    'PEOPLE-2', 'PEOPLE-5', 'PEOPLE-10', 'PEOPLE-13', 'REACH-7', 'PERSON-9',
  ], async (t) => {
    const a = await t.person({ label: 'Una', card: { gender: 'male' }, tab: 'Tonight' });
    const w1 = await t.person({ label: 'Wil', card: { gender: 'female' }, tab: 'Tonight' });
    const w2 = await t.person({ label: 'Wyn', card: { gender: 'female' } });
    const pcard = (p) => `.pcard[data-person="${p.user.id}"]`;
    await seen(a.page, pcard(w2));
    t.step('the newest is first');
    const order = async () => (await a.page.locator('.pcard').evaluateAll((els) => els.map((el) => el.dataset.person)))
      .filter((id) => id === String(w1.user.id) || id === String(w2.user.id));
    await until(async () => (await order()).join() === [w2.user.id, w1.user.id].join(), 'the newest card first');
    t.step('only women: off for a man with the reason, on for a woman');
    await w2.api('PATCH', '/me', { knocks_from: 'women' });
    await seen(a.page, `${pcard(w2)} .card-note`, { text: 'Takes knocks from women' });
    await seen(w1.page, pcard(w2));
    assert(!(await w1.page.locator(`${pcard(w2)} .card-note`).count()), 'a woman is told she may not knock');
    await a.page.click(`[data-key="card-${w2.user.id}"]`);
    await seen(a.page, 'dialog[open] button[disabled]', { text: 'Takes knocks from women' });
    await a.page.keyboard.press('Escape');
    t.step('the server refuses a man\'s knock anyway');
    await sendRaw(a.page, { type: 'dm', to: w2.user.id, content: 'hello there' });
    await toastSeen(a.page, 'they only take knocks from women');
    t.step('"Nobody right now" takes her off Tonight');
    await w1.api('PATCH', '/me', { knocks_from: 'nobody' });
    await unseen(a.page, pcard(w1));
    await w1.api('PATCH', '/me', { knocks_from: 'anyone' });
    await seen(a.page, pcard(w1));
  }),
  test('room: a note stays on screen when the window is pulled narrow', ['ROOM-27'], async (t) => {
    const a = await t.person({ label: 'Nia' });
    await showSide(a.page, 'Lounge');
    await deliverFrame(a.page, { type: 'error', error: 'slow down, you are sending too fast', code: 'RATE_LIMITED', retry_in: 30 });
    const note = await toastSeen(a.page, 'Slow down: you can send again in 30 seconds.');
    for (const size of [{ width: 320, height: 568 }, { width: 1280, height: 900 }]) {
      await a.page.setViewportSize(size);
      await until(async () => {
        const box = await note.boundingBox();
        return box && box.x >= 0 && box.x + box.width <= size.width && box.width >= 120;
      }, `the note inside a ${size.width} wide window, wide enough to read`);
    }
  }),

  test('tabs: the tab buttons stay in place while people come and go, so a press is never lost', ['PHONE-19'], async (t) => {
    const a = await t.person({ label: 'Tab' });
    await a.page.evaluate(() => { for (const tab of document.querySelectorAll('.main-tabs .tab')) tab.dataset.kept = 'yes'; });
    const bot = await t.bot('tabber');
    await cardOf(a.page, bot.user.id);
    bot.send({ type: 'dm', to: a.user.id, content: 'a knock, for the Chats badge' });
    await seen(a.page, '.main-tabs .tab:visible .badge');
    bot.close();
    await unseen(a.page, `.pcard[data-person="${bot.user.id}"]`);
    const kept = await a.page.locator('.main-tabs .tab[data-kept="yes"]').count();
    const all = await a.page.locator('.main-tabs .tab').count();
    assert(kept === all && all > 0, `${all - kept} of ${all} tab buttons were replaced while someone joined, knocked and left`);
    await seen(a.page, '.main-tabs .tab[aria-selected="true"]:visible', { text: 'Tonight' });
  }),

  test('room: what arrived while the tab was hidden clears on return; a page the browser saved reconnects at once', ['PHONE-18', 'SESSION-23 (simulated)'], async (t) => {
    const a = await t.person({ label: 'Hid' });
    const b = await t.person({ label: 'Awa' });
    const setHidden = (hidden) => a.page.evaluate((h) => {
      Object.defineProperty(document, 'hidden', { configurable: true, get: () => h });
      Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => (h ? 'hidden' : 'visible') });
      document.dispatchEvent(new Event('visibilitychange'));
    }, hidden);
    const counted = async () => (await a.page.title()).startsWith('(1) ');
    await openDoor(a, b, a.user, b.user);

    t.step('a mention while the Lounge tab is hidden: counted, then cleared on return');
    await showSide(a.page, 'Lounge');
    await setHidden(true);
    await sayInRoom(b.page, said(`are you there @${a.name}`));
    await seen(a.page, '.main-tabs .tab .badge', { text: '@1' });
    await until(counted, 'the count in the title');
    await setHidden(false);
    await unseen(a.page, '.main-tabs .tab .badge', { text: '@1' });
    await until(async () => !(await counted()), 'the title to lose its count');

    t.step('a message while the chat is on screen but the tab is hidden: counted, then cleared on return');
    await openChatFromList(a.page, b.user.id);
    await openChatFromList(b.page, a.user.id);
    await setHidden(true);
    await writeInChat(b.page, said('while you were away'));
    await until(counted, 'the count in the title');
    await setHidden(false);
    await until(async () => !(await counted()), 'the title to lose its count');
    await unseen(a.page, '.main-tabs .tab .badge');

    t.step('the browser saves the page on the way out: the socket closes, and opens at once on the way back');
    const hellos = await helloCount(a.page);
    await a.page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pagehide', { persisted: true })));
    await until(() => a.page.evaluate(() => window.__e2e.sockets.at(-1).readyState >= 2), 'the socket to close');
    await a.page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));
    await until(async () => (await helloCount(a.page)) > hellos, 'a new connection');
    await seen(a.page, `.convo[data-peer="${b.user.id}"] .bubble`, { text: said('while you were away') });
    await writeInChat(b.page, said('after the way back'));
    await seen(a.page, `.convo[data-peer="${b.user.id}"] .bubble`, { text: said('after the way back') });
  }),

  test('taps: cards on Tonight and the rows and buttons of Chats stay in place while others come, knock, write and go', ['PHONE-20'], async (t) => {
    const a = await t.person({ label: 'Tap' });
    const b = await t.person({ label: 'Row' });
    const stay = await t.bot('stays');
    await openDoor(a, b, a.user, b.user);
    // mark tags what is on screen; replaced counts the tagged nodes gone.
    const mark = (selector) => a.page.evaluate((sel) => {
      window.__marked = [...document.querySelectorAll(sel)];
      return window.__marked.length;
    }, selector);
    const replaced = () => a.page.evaluate(() => window.__marked.filter((el) => !el.isConnected).map((el) => el.className || el.id || el.tagName));
    const stir = async () => {
      const bot = await t.bot('stirs');
      bot.send({ type: 'dm', to: a.user.id, content: 'a knock while you look' });
      await until(async () => (await a.page.locator('.main-tabs .tab:visible .badge').count()) > 0, 'the knock to arrive');
      await writeInChat(b.page, said('a line while you look'));
      await a.page.waitForTimeout(300);
      bot.close();
      await a.page.waitForTimeout(1500);
    };

    t.step('Tonight: the cards of people who stay are not built again');
    await cardOf(a.page, stay.user.id);
    assert(await mark(`.pcard[data-person="${stay.user.id}"], .pcard[data-person="${b.user.id}"]`) === 2, 'two cards to watch');
    await openChatFromList(b.page, a.user.id);
    await stir();
    assert((await replaced()).length === 0, `cards built again on Tonight: ${(await replaced()).join(', ')}`);

    t.step('Chats: the open chat\'s row, its header buttons and its message box are not built again');
    await openChatFromList(a.page, b.user.id);
    const watched = await mark(`.convo-item[data-peer="${b.user.id}"], .convo[data-peer="${b.user.id}"] .convo-head button, #dm-input, .convo .composer button`);
    assert(watched >= 3, `only ${watched} things to watch in Chats`);
    await stir();
    assert((await replaced()).length === 0, `built again in Chats: ${(await replaced()).join(', ')}`);
  }),
];
