// GIFs in the Lounge (web/room/roomgifs.js). The suite's server has no
// GIF library, so the picker's requests are answered here and a GIF line
// is delivered as the server would send it. That the server lets in only
// a mild library GIF, and paces them, is tested in Go
// (TestARoomTakesOnlyARoomGIF, TestRoomGIFsArePaced).

import { assert, seen, unseen, until } from '../lib/check.mjs';
import { deliverFrame, exactToastSeen, openMe, showSide, uploadAs } from '../lib/drift.mjs';
import { animatedGif } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const picker = 'dialog[open] .gif-picker';

const roomGifs = (size, phone) => test(`room gifs ${size}: the room box asks for milder GIFs; a GIF line plays, or waits for a tap`, ['ROOM-29', 'ROOM-30', 'ROOM-31', 'ROOM-32'], async (t) => {
  const a = await t.person({ label: 'Wes', phone });
  const preview = `data:image/gif;base64,${animatedGif().buffer.toString('base64')}`;
  const searches = [];
  const imports = [];
  await a.page.route('**/gifs?*', (route) => {
    searches.push(new URL(route.request().url()).searchParams.get('room'));
    return route.fulfill({ json: { provider: 'giphy', next: '', results: [{ id: 'g1', title: 'oh no', preview_url: preview, width: 200, height: 150 }] } });
  });
  // The copy is the person's own GIF here, not one the library rated,
  // so the real server refuses it for a room: the refusal is the test.
  let up;
  await a.page.route('**/gifs/import', async (route) => {
    imports.push(route.request().postDataJSON());
    up = await uploadAs(t.base, a, animatedGif());
    return route.fulfill({ status: 201, json: up });
  });

  t.step('GIF beside the room box opens the search for rooms (ROOM-29)');
  await showSide(a.page, 'Lounge');
  await a.page.click('.composer [data-key="attach-gif"]');
  await seen(a.page, `${picker} .gif-picker-foot`, { text: 'For the room. Milder GIFs only.' });
  await until(async () => (await a.page.locator(`${picker} button.gif-tile`).count()) === 1, 'a tile');
  assert(searches[0] === '1', `the room's search did not ask for room GIFs: room=${searches[0]}`);

  t.step('a GIF that is not a mild library GIF is refused by the server (ROOM-30)');
  await a.page.locator(`${picker} button.gif-tile`).click();
  await unseen(a.page, picker);
  assert(imports[0]?.room === true && imports[0].id === 'g1', `the copy did not ask for a room GIF: ${JSON.stringify(imports[0])}`);
  await exactToastSeen(a.page, 'Rooms take words and GIFs from the GIF search; send photos in a private chat.');

  t.step('a GIF line from someone else plays small, with Reply and Report (ROOM-31)');
  const gifLine = (id, senderId, name) => ({
    type: 'chat', id, room_id: 1, sender_id: senderId, name, content: '', ts: Math.floor(Date.now() / 1000),
    image: { media_id: up.id, url: up.url, thumb_url: up.thumb_url, animated: true, library: true },
  });
  await deliverFrame(a.page, gifLine(2 ** 51, 987654, 'kenji'));
  const line = a.page.locator('#feed .line', { hasText: 'kenji' });
  await seen(a.page, '#feed .line .shot-btn.gif:not(.veiled)');
  for (const label of ['Reply', 'Report']) assert(await line.locator(`[aria-label="${label}"]`).count(), `the GIF line has no ${label}`);
  const box = await line.locator('canvas.shot').boundingBox();
  assert(box.width <= 180 && box.height <= 120, `the GIF is ${box.width} by ${box.height}, over 180 by 120`);

  t.step('with "Play GIFs in rooms" off, the next GIF waits blurred for a tap (ROOM-32)');
  await openMe(a.page, 'My card');
  await a.page.locator('dialog[open] label', { hasText: 'Play GIFs in rooms' }).locator('input.switch').uncheck();
  await a.page.keyboard.press('Escape');
  await deliverFrame(a.page, gifLine(2 ** 51 + 4096, 987655, 'amara'));
  const waiting = a.page.locator('#feed .line', { hasText: 'amara' }).locator('.shot-btn');
  await until(async () => waiting.evaluate((el) => el.classList.contains('veiled')), 'the GIF to arrive blurred');
  await waiting.click();
  await until(async () => waiting.evaluate((el) => !el.classList.contains('veiled')), 'the tap to show it');
});

export default [roomGifs('laptop', false), roomGifs('phone', true)];
