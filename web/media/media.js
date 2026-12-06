// Drift: sharing in a close private chat. One word button, Share, opens
// Photo and Voice note (docs/design/tonight/README.md: plain words, no
// icon-only buttons). A photo goes through the send sheet with the blur
// and Open once switches. Showing images in chat is shots.js.

import { IMAGE_TYPES, uploadPhoto } from '../core/api.js';
import { BlurUnavailable, blurInBrowser, warmBlur } from './blur.js';
import { fetchImage, paintBlob } from './private-image.js';
import { state } from '../core/state.js';
import { closeButton, closeIconButton, labelledSwitch, sheet } from '../ui/controls.js';
import { h, toast } from '../core/dom.js';
import { SEND_PREFS_KEY } from '../core/keys.js';
import { blockSaving, wipe } from './private-image.js';
import { readJSON, writeJSON } from '../core/store.js';
import { t } from '../core/words.js';
import { canRecord, recordVoice } from './voice.js';
import { countTap } from '../core/events.js';

const PREVIEW_MAX_SIDE = 1280;
// UPLOAD_MAX_SIDE is the most the server keeps (internal/media fullMax):
// a phone shrinks a photo to it before sending, so a 3-5 MB camera photo
// uploads as a few hundred KB.
const UPLOAD_MAX_SIDE = 1280;

// shareButton is the word button beside a close chat's message box.
// onSend gets an uploaded image ({ id, url }) or a voice note to post, and
// the send options ({ once }).
export function shareButton(onSend, title) {
  return h('button', { class: 'btn sm share-btn', type: 'button', onclick: () => openShare(onSend, title) }, t('share'));
}

// openShare is the Share sheet: Photo, Voice note (where the browser can
// record), Cancel.
function openShare(onSend, title) {
  countTap('share_open');
  const fileId = 'share-photo';
  const item = (label, run) => h('button', { class: 'sheet-item', type: 'button', onclick: () => { d.close(); run(); } }, label);
  const d = sheet(h('div', { class: 'sheet-list' },
    h('div', { class: 'sheet-head' }, h('b', {}, title)),
    h('label', { class: 'sheet-item', for: fileId }, t('sharePhoto')),
    photoInput(fileId, (file) => { d.close(); openSendSheet(file, title, onSend); }),
    canRecord() ? item(t('shareVoice'), () => recordVoice(onSend, title))
      // Browsers give the microphone only to secure pages (HTTPS, or
      // localhost): say so rather than hide the choice.
      : h('button', { class: 'sheet-item muted', type: 'button', disabled: true }, t('shareVoice'), h('small', {}, window.isSecureContext ? t('voiceUnsupported') : t('voiceNeedsHttps'))),
    item(t('cancel'), () => {})));
}

// blurredCopy blurs in the browser (blur.js). There is no server
// fallback: a browser that cannot run the detector is told so, and the
// switch turns off, so nothing unblurred is sent by mistake.
async function blurredCopy(upload, whole) {
  try {
    return await blurInBrowser(upload, whole);
  } catch (ex) {
    throw ex instanceof BlurUnavailable ? new Error(t('blurUnavailable')) : ex;
  }
}

// openSendSheet shows a picked photo at once, drawn from the file, while
// it shrinks and uploads behind ("Uploading..."), so nobody stares at
// nothing for the 1-3 seconds an upload takes on a phone. Send waits for
// the upload. The blur switch makes a blurred copy (in the browser, or by
// the server's face service), stored next to the original, which only the
// sender and staff can open; the preview shows exactly what will be sent.
// Blur fails closed: if it cannot run, the switch turns off and says so.
// Open once is on by default: the sender chooses to let a photo stay.
function openSendSheet(file, title, deliver) {
  const prefs = { blur: false, once: true, ...readJSON(SEND_PREFS_KEY) };
  const gif = file.type === 'image/gif';
  let upload = null; // the original on the server, once uploaded
  let current = null; // what Send sends: the original or a blurred copy
  let seq = 0; // a newer blur request wins over a slower older one
  const canvas = h('canvas', { class: 'send-preview', role: 'img', 'aria-label': t('sendPhotoBtn') });
  blockSaving(canvas);
  const status = h('p', { class: 'send-status', role: 'status' });
  const wholeBtn = h('button', { class: 'btn sm', type: 'button', hidden: true, onclick: () => blur(true) }, t('blurWhole'));
  const sendBtn = h('button', { class: 'btn primary', type: 'button', disabled: true, onclick: () => { d.close(); deliver(current, { once: onceBox.checked }); } }, t('sendPhotoBtn'));
  const savePrefs = () => writeJSON(SEND_PREFS_KEY, { blur: blurBox.checked, once: onceBox.checked });
  const blurBox = h('input', {
    type: 'checkbox', role: 'switch', class: 'switch', checked: prefs.blur && !gif, disabled: true,
    onchange: () => { savePrefs(); if (blurBox.checked) blur(false); else show(upload, ''); },
  });
  const onceHelp = h('p', { class: 'fine' });
  const sayOnce = () => { onceHelp.textContent = onceBox.checked ? t('onceHelp') : t('keepHelp'); };
  const onceBox = h('input', {
    type: 'checkbox', role: 'switch', class: 'switch', checked: prefs.once !== false,
    onchange: () => { savePrefs(); sayOnce(); },
  });
  sayOnce();

  // blobs keeps each version shown (the picked file, each blurred copy),
  // so turning blur off or on again redraws at once, with no download.
  const blobs = new Map();
  const blobOf = async (v) => {
    if (!blobs.has(v.url)) blobs.set(v.url, v.blob ?? await fetchImage(v.url, state.token));
    return blobs.get(v.url);
  };
  const working = (words) => {
    status.textContent = words;
    status.classList.add('working');
  };
  const show = (v, words, offerWhole = false) => {
    current = v;
    status.textContent = words;
    status.classList.remove('working');
    wholeBtn.hidden = !offerWhole;
    sendBtn.disabled = false;
    blobOf(v).then((b) => paintBlob(canvas, b, PREVIEW_MAX_SIDE)).catch((ex) => { status.textContent = ex.message; });
  };
  const blur = async (whole) => {
    const mine = ++seq;
    sendBtn.disabled = true;
    wholeBtn.hidden = true;
    working(t('findingFaces'));
    try {
      const v = await blurredCopy(upload, whole);
      if (mine !== seq || !blurBox.checked) return;
      const words = whole ? t('wholeBlurred') : v.faces === 1 ? t('faceBlurred') : v.faces ? t('facesBlurred', { n: v.faces }) : t('noFaces');
      // Detection can miss small or turned faces, so blurring everything
      // stays one tap away whenever only faces were blurred.
      show(v, words, !whole);
    } catch (ex) {
      if (mine !== seq) return;
      blurBox.checked = false;
      show(upload, ex.message);
    }
  };

  const d = sheet(h('div', { class: 'send-sheet' },
    h('div', { class: 'sheet-head' }, h('b', {}, title), closeIconButton()),
    canvas,
    h('div', { class: 'send-status-row' }, status, wholeBtn),
    labelledSwitch(t('blurFaces'), gif ? 'GIFs can\'t be blurred' : '', blurBox),
    labelledSwitch(t('openOnce'), '', onceBox),
    onceHelp,
    h('div', { class: 'actions' }, closeButton('btn ghost', t('cancel')), sendBtn)));
  d.addEventListener('close', () => { wipe(canvas); blobs.clear(); });

  paintBlob(canvas, file, PREVIEW_MAX_SIDE).catch(() => {}); // at once, from the phone
  if (!gif) warmBlur(); // the detector loads while it uploads
  working(t('uploading'));
  shrinkPhoto(file).then(uploadPhoto).then((m) => {
    if (!d.open) return; // closed while uploading
    upload = m;
    blobs.set(m.url, file);
    blurBox.disabled = Boolean(m.animated);
    if (blurBox.checked && !m.animated) blur(false);
    else show(m, '');
  }).catch((ex) => {
    // As before the sheet opened early: a refused upload closes it and
    // says why, so nothing half-done can be sent.
    d.close();
    toast(ex.message, true);
  });
}

// shrinkPhoto is file at most UPLOAD_MAX_SIDE on its long side, re-encoded
// (which also drops the camera's location data before upload), or file
// itself when it is already small, a GIF (kept animated), or the browser
// cannot do it. Decoding and encoding run off the main thread.
async function shrinkPhoto(file) {
  if (file.type === 'image/gif' || typeof OffscreenCanvas === 'undefined') return file;
  let bitmap;
  try {
    bitmap = await createImageBitmap(file);
  } catch {
    return file; // let the server say what is wrong with it
  }
  try {
    const scale = Math.min(1, UPLOAD_MAX_SIDE / Math.max(bitmap.width, bitmap.height));
    if (scale === 1 && file.size < 1_000_000) return file;
    const canvas = new OffscreenCanvas(Math.round(bitmap.width * scale), Math.round(bitmap.height * scale));
    canvas.getContext('2d').drawImage(bitmap, 0, 0, canvas.width, canvas.height);
    // PNG keeps transparency; everything else becomes JPEG.
    const type = file.type === 'image/png' ? 'image/png' : 'image/jpeg';
    const blob = await canvas.convertToBlob({ type, quality: 0.92 });
    return blob.size < file.size ? new File([blob], type === 'image/png' ? 'photo.png' : 'photo.jpg', { type }) : file;
  } finally {
    bitmap.close();
  }
}

// photoInput is a hidden file input that hands over the chosen file.
function photoInput(id, onFile) {
  return h('input', {
    type: 'file', accept: IMAGE_TYPES, class: 'sr', id,
    onchange: (e) => {
      const file = e.target.files[0];
      e.target.value = '';
      if (!file) return;
      countTap('photo_pick');
      onFile(file);
    },
  });
}

// filePicker is a hidden file input that uploads what is chosen.
export function filePicker(id, onUploaded, onError = (msg) => toast(msg, true)) {
  return h('input', {
    type: 'file', accept: IMAGE_TYPES, class: 'sr', id,
    onchange: async (e) => {
      const file = e.target.files[0];
      e.target.value = '';
      if (!file) return;
      countTap('photo_pick');
      try { onUploaded(await uploadPhoto(file)); } catch (ex) { onError(ex.message); }
    },
  });
}
