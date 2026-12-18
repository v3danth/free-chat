// Drift: sending a photo of mine again (docs/design/tonight/resend-photo.html),
// without picking it from the phone a second time. Two ways:
//   - "Send to someone else" beside a photo of mine in a chat sends that
//     same file to other close chats. The server keeps it once and checks
//     it is mine on every send, so nothing is uploaded.
//   - Photo offers my gallery first: the photos I sent, kept in this
//     browser (gallery.js).
// Only my own photos: a photo someone sent me has no way in here, so
// nothing private can be passed on.

import { h, icon, toast } from '../core/dom.js';
import { SEND_PREFS_KEY } from '../core/keys.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { readJSON } from '../core/store.js';
import { onceHelpText, t } from '../core/words.js';
import { uploadPhoto } from '../core/api.js';
import { closeButton, closeIconButton, labelledSwitch, sheet, toastError } from '../ui/controls.js';
import { avatar } from '../ui/person.js';
import { galleryPhotos, keepInGallery, removeFromGallery } from './gallery.js';
import { blockSaving, fetchImage, paintBlob, wipe } from './private-image.js';

// RESEND_MOST is how many people one photo goes to at a time: enough for
// "show them too", too few to hand one picture round a whole list.
const RESEND_MOST = 5;
const STRIP_MAX_SIDE = 160;

// canSendAgain says whether a file in a message is a photo: a voice note
// is not sent again, and a GIF from the GIF search is one tap to find.
export const canSendAgain = (image) => Boolean(image) && !image.voice && !image.library;

// rememberSent keeps a photo I just sent in my gallery on this device
// (gallery.js). photo is the upload ({ id, url }); blob is its bytes as
// sent when the send sheet still held them, else they are fetched from my
// own copy on the server. A photo sent from the gallery is there already.
export function rememberSent(photo, { blob, fromGallery = false } = {}) {
  if (fromGallery || !photo?.url || photo.voice || photo.library) return;
  const ownerId = state.me.id;
  Promise.resolve(blob ?? fetchImage(photo.url, state.token))
    .then((bytes) => keepInGallery(ownerId, bytes, photo.animated))
    .catch(() => { /* the photo was sent; only the gallery misses it */ });
}

export const hasSentPhotos = () => galleryPhotos().length !== 0;

// onceSwitch is the Open once switch as the send sheet has it, starting
// where the person last left it there. It is asked again on every send:
// what the first person may keep says nothing about the next.
function onceSwitch(moving) {
  const help = h('p', { class: 'fine' });
  const box = h('input', { type: 'checkbox', role: 'switch', class: 'switch', checked: readJSON(SEND_PREFS_KEY)?.once !== false });
  const say = () => { help.textContent = onceHelpText(box.checked, moving); };
  box.addEventListener('change', say);
  say();
  return { box, rows: [labelledSwitch(t('openOnce'), '', box), help] };
}

// chatsFor gives the open chats a photo may go to (both chose to get
// closer), and waiting the open ones where it may not yet, shown greyed
// so nobody wonders where a person went.
function chatsFor(exceptPeerId) {
  const open = [...state.convos.values()].filter((c) => c.phase === 'open' && c.peer.id !== exceptPeerId);
  return { close: open.filter((c) => c.ladder === 'close'), waiting: open.filter((c) => c.ladder !== 'close') };
}

// openSendAgain asks who else gets image, the photo of a message of mine,
// then sends it to each as a message of its own. fromPeerId is the chat
// it is in already.
export function openSendAgain(image, fromPeerId) {
  const { close, waiting } = chatsFor(fromPeerId);
  const once = onceSwitch(Boolean(image.animated));
  const boxes = close.map((c) => h('input', { type: 'checkbox', value: c.peer.id, 'aria-label': c.peer.name }));
  const picked = () => boxes.filter((b) => b.checked);
  const sendBtn = h('button', { class: 'btn primary', type: 'button', disabled: true }, t('sendPhotoBtn'));
  const update = () => {
    const n = picked().length;
    sendBtn.disabled = n === 0;
    sendBtn.textContent = n === 1 ? t('sendTo', { name: state.convos.get(Number(picked()[0].value)).peer.name }) : n ? t('sendToMany', { n }) : t('sendPhotoBtn');
    for (const b of boxes) b.disabled = !b.checked && n >= RESEND_MOST;
  };
  const row = (c, box) => h('label', { class: `pick-row${box ? '' : ' off'}` },
    avatar(c.peer, 32), h('span', { class: 'pick-who' }, h('b', {}, c.peer.name), box ? null : h('small', {}, t('resendNotClose'))), box);
  const list = h('div', { class: 'pick-list', onchange: update }, close.map((c, i) => row(c, boxes[i])), waiting.map((c) => row(c, null)));
  const d = sheet(h('div', { class: 'dlg resend-sheet' },
    h('div', { class: 'sheet-head' }, h('b', {}, t('resendTitle')), closeIconButton()),
    close.length || waiting.length ? list : null,
    close.length ? null : h('p', { class: 'fine' }, t('resendNobody')),
    close.length ? once.rows : null,
    h('div', { class: 'actions' }, closeButton('btn ghost', t('cancel')), sendBtn)));
  sendBtn.onclick = () => {
    const to = picked().map((b) => Number(b.value));
    d.close();
    for (const peerId of to) send({ type: 'dm', to: peerId, media_id: image.media_id, view_once: once.box.checked });
    toast(to.length === 1 ? t('resendDone', { name: state.convos.get(to[0]).peer.name }) : t('resendDoneMany', { n: to.length }), false, 'resend');
  };
}

// sendAgainButton sits beside a photo of mine in a chat.
export function sendAgainButton(image, fromPeerId, cls) {
  return h('button', { class: `icon-btn bare ${cls}`, type: 'button', 'aria-label': t('resend'), title: t('resend'), onclick: () => openSendAgain(image, fromPeerId) }, icon('forward', 16));
}

// openPhotoChoice comes before the phone's photo picker once I have sent
// a photo: my gallery is offered first. A pick is uploaded again from the
// device, so it works even after the server dropped its old copy (photos
// are deleted there a few days after they were last sent). onAgain gets
// the upload and the send options, as a chat's onSend does; onNew opens
// the picker.
export function openPhotoChoice(title, onAgain, onNew) {
  let chosen = galleryPhotos()[0];
  const once = onceSwitch(chosen.animated);
  const sendBtn = h('button', { class: 'btn primary', type: 'button' }, t('resendThis'));
  const removeBtn = h('button', { class: 'btn ghost', type: 'button' }, t('resendRemove'));
  const strip = h('div', { class: 'strip' });
  const choose = (photo) => {
    chosen = photo;
    for (const tile of strip.children) tile.setAttribute('aria-pressed', String(Number(tile.dataset.key) === photo.key));
  };
  const tileOf = (photo, i) => {
    const canvas = h('canvas', { class: 'strip-shot', role: 'img', 'aria-label': t('resendTile', { n: i + 1 }) });
    blockSaving(canvas);
    paintBlob(canvas, photo.blob, STRIP_MAX_SIDE, true).catch(() => canvas.classList.add('broken'));
    return h('button', { class: 'strip-tile', type: 'button', 'data-key': photo.key, 'aria-pressed': String(photo === chosen), onclick: () => choose(photo) }, canvas);
  };
  strip.append(...galleryPhotos().map(tileOf));
  const d = sheet(h('div', { class: 'dlg resend-sheet' },
    h('div', { class: 'sheet-head' }, h('b', {}, title), closeIconButton()),
    h('b', { class: 'panel-label' }, t('resendStrip')),
    strip,
    h('p', { class: 'fine' }, t('resendStripHelp')),
    once.rows,
    h('div', { class: 'actions stack' }, sendBtn,
      h('button', { class: 'btn', type: 'button', onclick: () => { d.close(); onNew(); } }, t('resendNew')),
      removeBtn)));
  sendBtn.onclick = async () => {
    sendBtn.disabled = true;
    sendBtn.textContent = t('uploading');
    try {
      const upload = await uploadPhoto(chosen.blob);
      d.close();
      onAgain(upload, { once: once.box.checked, fromGallery: true });
    } catch (ex) {
      sendBtn.disabled = false;
      sendBtn.textContent = t('resendThis');
      toastError(ex);
    }
  };
  removeBtn.onclick = () => {
    removeFromGallery(chosen.key);
    const tile = strip.querySelector('[aria-pressed="true"]');
    wipe(tile.firstChild);
    tile.remove();
    if (!hasSentPhotos()) { d.close(); onNew(); return; }
    choose(galleryPhotos()[0]);
  };
  d.addEventListener('close', () => { for (const tile of strip.children) wipe(tile.firstChild); });
}
