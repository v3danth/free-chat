// Drift: GIFs in the Lounge and rooms (docs/design/tonight/lounge-gifs.html).
// A room takes words and one kind of file: a GIF from the GIF search that
// the library rates mild. The server checks the rating and the pace (one
// every 30 seconds); this page only asks for the milder search and shows
// what comes back.

import { h } from '../core/dom.js';
import { ROOM_GIFS_KEY } from '../core/keys.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { readJSON, writeJSON } from '../core/store.js';
import { t } from '../core/words.js';
import { openGifPicker } from '../media/gifs.js';
import { ROOM_REPLY, replyField, withReply } from './reply.js';

// plays is read from the device once: the feed asks for every GIF line.
let plays = readJSON(ROOM_GIFS_KEY) !== false;

// playsRoomGifs says whether a GIF in a room plays as it arrives. Turned
// off, it comes blurred and still, like any picture in a room, until
// tapped.
export const playsRoomGifs = () => plays;

export function setPlaysRoomGifs(on) {
  plays = on;
  writeJSON(ROOM_GIFS_KEY, on);
}

// sendRoomGif posts a copied GIF to the room on screen, as an answer when
// a reply is being written: a GIF is often the whole answer.
const sendRoomGif = (gif) => withReply(ROOM_REPLY,
  (_, replyTo) => send({ type: 'chat', room_id: state.roomId, media_id: gif.id, ...replyField(replyTo) }))('');

// roomGifButton sits before the room's message box. It is not drawn when
// the server has no GIF library.
export function roomGifButton() {
  if (state.gifsOff) return null;
  return h('button', {
    class: 'icon-btn attach-btn attach-gif', type: 'button', 'data-key': 'attach-gif', 'aria-label': t('roomGif'), title: t('roomGif'),
    onclick: () => openGifPicker(sendRoomGif, t('roomGifFor'), { forRoom: true }),
  }, t('shareGif'));
}
