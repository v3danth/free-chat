// Drift: sharing in a close private chat. One word button, Share, opens
// Photo and Voice note (docs/design/tonight/README.md: plain words, no
// icon-only buttons). A photo goes through the send sheet with the blur
// and Open once switches. Showing images in chat is shots.js.

import { IMAGE_TYPES, uploadPhoto } from '../core/api.js';
import { BlurUnavailable, blurByHand, blurInBrowser, warmBlur } from './blur.js';
import { fetchImage, paintBlob } from './private-image.js';
import { state } from '../core/state.js';
import {
  clearFormError, closeButton, closeIconButton, labelledSwitch, sheet, showFormFailure, toastError,
} from '../ui/controls.js';
import { h, icon } from '../core/dom.js';
import { SEND_PREFS_KEY } from '../core/keys.js';
import { blockSaving, wipe } from './private-image.js';
import { readJSON, writeJSON } from '../core/store.js';
import { onceHelpText, t } from '../core/words.js';
import { canRecord, recordVoice } from './voice.js';
import { openGifPicker } from './gifs.js';
import { hasSentPhotos, openPhotoChoice } from './resend.js';
import { countTap } from '../core/events.js';

const PREVIEW_MAX_SIDE = 1280;
// UPLOAD_MAX_SIDE is the most the server keeps (internal/media fullMax):
// a phone shrinks a photo to it before sending, so a 3-5 MB camera photo
// uploads as a few hundred KB.
const UPLOAD_MAX_SIDE = 1280;

// attachButtons are Photo, Voice note and GIF beside a close chat's
// message box, one tap each (the Share button and its sheet made every
// photo two taps). On a laptop all three always show. A phone has no room
// for them beside a line being typed, so they fold behind one plus button
// there: a tap on it shows them, and a tap in the message box folds them
// again (foldAttach). onSend gets an uploaded image ({ id, url }) or a
// voice note to post, and the send options ({ once, blob }): blob is the
// photo's bytes as sent, when the page still holds them.
// Their class is attach-btn, never share-btn: ad blockers' social lists
// hide "share" buttons by class, and a laptop with one showed close chats
// with no way to send a photo (tools/e2e/unit/blockers.test.mjs).
export function attachButtons(onSend, title) {
  const fileId = 'share-photo';
  const file = photoInput(fileId, (picked) => openSendSheet(picked, title, onSend));
  // Browsers give the microphone only to secure pages (HTTPS, or
  // localhost): the button says so rather than hide the choice.
  const noVoice = canRecord() ? '' : window.isSecureContext ? t('voiceUnsupported') : t('voiceNeedsHttps');
  const button = (key, label, attrs, ...inside) => h('button', {
    class: 'icon-btn attach-btn', type: 'button', 'data-key': `attach-${key}`, 'aria-label': label, title: label, ...attrs,
  }, ...inside);
  const more = button('more', t('share'), { class: 'icon-btn attach-btn attach-more', 'aria-expanded': 'false', onclick: () => setAttachOpen(wrap, wrap.dataset.open !== 'true') }, icon('plus'));
  const wrap = h('span', { class: 'attach', 'data-open': 'false' },
    more,
    h('span', { class: 'attach-set' },
      // Once a photo was sent, the photos I sent come before the phone's
      // picker (resend.js).
      button('photo', t('sharePhoto'), { onclick: () => (hasSentPhotos() ? openPhotoChoice(title, onSend, () => file.click()) : file.click()) }, icon('photo')),
      file,
      button('voice', t('shareVoice'), { disabled: Boolean(noVoice), title: noVoice || t('shareVoice'), onclick: () => recordVoice(onSend, title) }, icon('mic')),
      state.gifsOff ? null : button('gif', t('shareGif'), { class: 'icon-btn attach-btn attach-gif', onclick: () => openGifPicker(onSend, title) }, t('shareGif'))));
  return wrap;
}

function setAttachOpen(wrap, open) {
  if (open) countTap('share_open');
  wrap.dataset.open = String(open);
  wrap.querySelector('.attach-more').setAttribute('aria-expanded', String(open));
}

// foldAttach folds a phone's three buttons behind the plus again, when
// the person goes to type. wrap may be null: a chat that is not close has
// no buttons.
export function foldAttach(wrap) {
  if (wrap?.dataset.open === 'true') setAttachOpen(wrap, false);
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
// the upload. The blur switch makes a blurred copy in the browser, stored
// next to the original, which only the sender and staff can open; the
// preview shows exactly what will be sent.
// Blur fails closed: if it cannot run, the switch turns off and says so.
// Open once is on by default: the sender chooses to let a photo stay.
// status says what the sheet is doing; a refusal goes in the red box
// above the buttons, as in every form (showFormError).
function openSendSheet(file, title, deliver) {
  const prefs = { blur: false, once: true, ...readJSON(SEND_PREFS_KEY) };
  const gif = file.type === 'image/gif';
  // moving: a moving GIF carries no name. A GIF of one frame, or one too
  // big to keep moving, arrives as a still photo, so the upload decides.
  let moving = gif;
  let upload = null; // the original on the server, once uploaded
  let current = null; // what Send sends: the original or a blurred copy
  let seq = 0; // a newer blur request wins over a slower older one
  let blurring = false; // a face blur is on its way
  let painting = false; // Blur by hand is open
  // Send is decided here only. It was set in four places, and a face blur
  // that finished while Blur by hand was open turned Send back on, so a
  // press sent the photo without the painted blur (finding F185).
  const updateSend = () => { sendBtn.disabled = !current || blurring || painting; };
  const canvas = h('canvas', { class: 'send-preview', role: 'img', 'aria-label': t('sendPhotoBtn') });
  blockSaving(canvas);
  const status = h('p', { class: 'send-status', role: 'status' });
  const wholeBtn = h('button', { class: 'btn sm', type: 'button', hidden: true, onclick: () => blur(true) }, t('blurWhole'));
  const pen = penTool(canvas, () => current, (v, words) => show(v, words, false), (on) => { painting = on; updateSend(); }, () => upload,
    (ex) => showFormFailure(ex));
  const sendBtn = h('button', { class: 'btn primary', type: 'button', disabled: true, onclick: () => { d.close(); deliver(current, { once: onceBox.checked, blob: blobs.get(current.url) }); } }, t('sendPhotoBtn'));
  const savePrefs = () => writeJSON(SEND_PREFS_KEY, { blur: blurBox.checked, once: onceBox.checked });
  const blurBox = h('input', {
    type: 'checkbox', role: 'switch', class: 'switch', checked: prefs.blur && !gif, disabled: true,
    onchange: () => { savePrefs(); if (blurBox.checked) blur(false); else show(upload, ''); },
  });
  // The upload decides, as for moving: a GIF that arrives still can be
  // blurred, so only a moving one says it cannot (review note 74).
  const blurHelp = h('small', {}, gif ? t('gifNoBlur') : '');
  const onceHelp = h('p', { class: 'fine' });
  const sayOnce = () => { onceHelp.textContent = onceHelpText(onceBox.checked, moving); };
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
  // show puts v on the sheet as what Send sends. Anything refused before
  // it is old news, so the red box empties.
  const show = (v, words, offerWhole = false) => {
    current = v;
    status.textContent = words;
    status.classList.remove('working');
    clearFormError();
    wholeBtn.hidden = !offerWhole;
    blurring = false;
    updateSend();
    blobOf(v).then((b) => paintBlob(canvas, b, PREVIEW_MAX_SIDE)).catch((ex) => showFormFailure(ex));
  };
  const blur = async (whole) => {
    const mine = ++seq;
    blurring = true;
    updateSend();
    wholeBtn.hidden = true;
    clearFormError();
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
      show(upload, '');
      showFormFailure(ex);
    }
  };

  const d = sheet(h('div', { class: 'send-sheet' },
    h('div', { class: 'sheet-head' }, h('b', {}, title), closeIconButton()),
    canvas,
    h('div', { class: 'send-status-row' }, status, wholeBtn, pen.button),
    pen.bar,
    labelledSwitch(t('blurFaces'), blurHelp, blurBox),
    labelledSwitch(t('openOnce'), '', onceBox),
    onceHelp,
    h('div', { class: 'actions' }, closeButton('btn ghost', t('cancel')), sendBtn)));
  d.addEventListener('close', () => { wipe(canvas); blobs.clear(); });

  paintBlob(canvas, file, PREVIEW_MAX_SIDE).catch(() => {}); // at once, from the phone
  if (!gif) warmBlur(); // the detector loads while it uploads
  working(t('uploading'));
  // The shrunk copy is what the server got, so it is what the gallery
  // keeps (resend.js): the camera's own file can be ten times the size.
  let shrunk = file;
  shrinkPhoto(file).then((small) => { shrunk = small; return uploadPhoto(small); }).then((m) => {
    if (!d.open) return; // closed while uploading
    upload = m;
    blobs.set(m.url, shrunk);
    moving = Boolean(m.animated);
    sayOnce();
    blurBox.disabled = moving;
    blurHelp.textContent = moving ? t('gifNoBlur') : '';
    pen.button.hidden = moving;
    if (blurBox.checked && !moving) blur(false);
    else show(m, '');
  }).catch((ex) => {
    // As before the sheet opened early: a refused upload closes it and
    // says why, so nothing half-done can be sent.
    d.close();
    toastError(ex);
  });
}

// penTool is "Blur by hand": paint over anything on the photo, then Done
// blurs exactly there (on top of any face blur) and stores the copy. While
// painting, strokes show as a light overlay drawn straight on the canvas;
// the real blur runs once, on Done, never per move. Pointer events cover
// touch, pen and mouse; touch-action: none (style.css) stops the page
// scrolling under the finger. The canvas is measured once per stroke, not
// per move, so painting causes no layout. onFail gets the error when the
// copy cannot be made or stored, for the sheet to say why.
function penTool(canvas, getCurrent, onDone, onBusy, getUpload, onFail) {
  let strokes = [];
  let stroke = null;
  let box = null; // the canvas on screen, measured when a stroke starts
  let listening = null;
  const brush = () => Math.max(12, Math.round(canvas.width * 0.06));
  const toImage = (e) => [(e.clientX - box.left) * canvas.width / box.width, (e.clientY - box.top) * canvas.height / box.height];
  const dot = ([x, y]) => {
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = 'rgba(255, 255, 255, 0.35)';
    ctx.beginPath();
    ctx.arc(x, y, brush() / 2, 0, Math.PI * 2);
    ctx.fill();
  };
  const redraw = async () => paintBlob(canvas, await blobOfVersion(getCurrent()), PREVIEW_MAX_SIDE);
  const stop = () => {
    listening?.abort();
    listening = null;
    canvas.classList.remove('drawing');
    bar.hidden = true;
    button.hidden = false;
    onBusy(false);
  };
  const start = () => {
    strokes = [];
    canvas.classList.add('drawing');
    bar.hidden = false;
    button.hidden = true;
    onBusy(true);
    listening = new AbortController();
    const { signal } = listening;
    canvas.addEventListener('pointerdown', (e) => {
      box = canvas.getBoundingClientRect();
      canvas.setPointerCapture(e.pointerId);
      stroke = [toImage(e)];
      strokes.push(stroke);
      dot(stroke[0]);
    }, { signal });
    canvas.addEventListener('pointermove', (e) => {
      if (!stroke) return;
      const p = toImage(e);
      stroke.push(p);
      dot(p);
    }, { signal });
    for (const end of ['pointerup', 'pointercancel']) canvas.addEventListener(end, () => { stroke = null; }, { signal });
  };
  const undoStroke = async () => {
    strokes.pop();
    await redraw();
    for (const s of strokes) s.forEach(dot);
  };
  const done = async () => {
    const painted = strokes.filter((s) => s.length);
    if (!painted.length) { stop(); return; }
    doneBtn.disabled = true;
    try {
      const base = await blobOfVersion(getCurrent());
      const v = await blurByHand(getUpload(), base, painted, brush());
      stop();
      onDone(v, t('penDone'));
    } catch (ex) {
      stop();
      onFail(ex);
      await redraw();
    } finally {
      doneBtn.disabled = false;
    }
  };
  const cancel = async () => { stop(); await redraw(); };
  const button = h('button', { class: 'btn sm', type: 'button', hidden: true, 'data-key': 'pen', onclick: start }, t('penStart'));
  const doneBtn = h('button', { class: 'btn sm primary', type: 'button', onclick: done }, t('done'));
  const bar = h('div', { class: 'pen-bar', hidden: true },
    h('span', { class: 'fine' }, t('penHelp')),
    h('button', { class: 'btn sm ghost', type: 'button', onclick: undoStroke }, t('penUndo')),
    h('button', { class: 'btn sm ghost', type: 'button', onclick: cancel }, t('penDiscard')),
    doneBtn);
  return { button, bar };
}

// blobOfVersion is a version's image: a blurred copy carries its blob; the
// original is fetched as the server keeps it, the size its copy must be.
const blobOfVersion = async (v) => v.blob ?? fetchImage(v.url, state.token);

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
    // Opened by its button; never a tab stop of its own, unseen and unnamed.
    type: 'file', accept: IMAGE_TYPES, class: 'sr', id, tabindex: '-1', 'aria-hidden': 'true',
    onchange: (e) => {
      const file = e.target.files[0];
      e.target.value = '';
      if (!file) return;
      countTap('photo_pick');
      onFile(file);
    },
  });
}

// filePicker is a hidden file input that uploads what is chosen. onError
// gets the error of a refused upload.
export function filePicker(id, onUploaded, onError = toastError) {
  return h('input', {
    // Opened by its button; never a tab stop of its own, unseen and unnamed.
    type: 'file', accept: IMAGE_TYPES, class: 'sr', id, tabindex: '-1', 'aria-hidden': 'true',
    onchange: async (e) => {
      const file = e.target.files[0];
      e.target.value = '';
      if (!file) return;
      countTap('photo_pick');
      try { onUploaded(await uploadPhoto(file)); } catch (ex) { onError(ex); }
    },
  });
}
