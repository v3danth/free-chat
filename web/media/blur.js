// Drift: photo blur in the browser. Faces are found with Google's MediaPipe
// face detector (WebAssembly, served by Drift itself from /vendor/, see
// `make mediapipe`) and destroyed on a canvas, then the copy is stored next
// to its original (POST /media/{id}/blurred). The photo is never sent to a
// face service, and the server does no image work for it. Blurring on the
// sender's device is safe: the blur protects the sender's own photo.
//
// The work runs in a worker (web/blur-worker.js): on the main thread the
// detector froze the page for 2-3 seconds on an iPhone 12, with the
// "Finding faces" line stuck. Where a worker cannot run, blur-core.js runs
// here instead, as before.

import { api } from '../core/api.js';
import { state } from '../core/state.js';
import { fetchImage } from './private-image.js';
import { BlurUnavailable, blurBitmap, loadDetector, paintBlur } from './blur-core.js';

export { BlurUnavailable };

let worker = null;
let nextId = 0;
const waiting = new Map(); // id -> { resolve, reject }

// blurWorker starts the worker once, or returns null where workers or
// OffscreenCanvas are missing (the main-thread path then runs).
function blurWorker() {
  if (worker || typeof Worker === 'undefined' || typeof OffscreenCanvas === 'undefined') return worker;
  try {
    worker = new Worker('/blur-worker.js');
  } catch {
    return null;
  }
  worker.onmessage = ({ data }) => {
    const w = waiting.get(data.id);
    if (!w) return;
    waiting.delete(data.id);
    if (data.error == null) w.resolve(data);
    else w.reject(data.unavailable ? new BlurUnavailable(data.error) : new Error(data.error));
  };
  worker.onerror = (e) => {
    // A worker that cannot start fails every wait, and blur falls back.
    for (const w of waiting.values()) w.reject(new BlurUnavailable(e.message || 'blur worker failed'));
    waiting.clear();
    worker = null;
  };
  return worker;
}

// ask sends one job to the worker and waits for its answer.
function ask(job, transfer = []) {
  const id = ++nextId;
  return new Promise((resolve, reject) => {
    waiting.set(id, { resolve, reject });
    worker.postMessage({ ...job, id }, transfer);
  });
}

// warmBlur loads the detector in the background when a photo is about to
// be sent, so the first blur does not wait for it. Errors are ignored here;
// a real blur reports them.
export function warmBlur() {
  if (blurWorker()) ask({ warm: true }).catch(() => {});
}

// blurInBrowser makes a blurred copy of upload (a photo the sender just
// uploaded) and stores it as that photo's copy. It answers like the
// server's blur: the copy's view plus how many faces it found, and the
// copy itself (blob), so the preview need not download it again. It
// throws BlurUnavailable when the detector cannot run here.
export async function blurInBrowser(upload, whole) {
  if (typeof OffscreenCanvas === 'undefined') throw new BlurUnavailable('no OffscreenCanvas');
  const bitmap = await createImageBitmap(await fetchImage(upload.url, state.token));
  let result;
  if (blurWorker()) {
    result = await ask({ bitmap, whole }, [bitmap]); // the worker closes it
  } else {
    if (!whole) await loadDetector();
    try {
      result = await blurBitmap(bitmap, whole);
    } finally {
      bitmap.close();
    }
  }
  return { ...(await storeBlurred(upload, result.blob)), faces: result.faces };
}

// storeBlurred stores blob as upload's blurred copy and answers with the
// copy's view plus the blob, so the preview need not download it again.
async function storeBlurred(upload, blob) {
  const form = new FormData();
  form.append('image', blob, 'blurred.jpg');
  const copy = await api('POST', `/media/${upload.id}/blurred`, form);
  return { ...copy, blob };
}

// blurByHand blurs where strokes were painted on base (the version on
// screen: the original or a copy whose faces are already blurred) and
// stores the result as upload's blurred copy. strokes are in base's pixels.
export async function blurByHand(upload, base, strokes, brush) {
  const bitmap = await createImageBitmap(base);
  try {
    const canvas = new OffscreenCanvas(bitmap.width, bitmap.height);
    const ctx = canvas.getContext('2d');
    ctx.drawImage(bitmap, 0, 0);
    paintBlur(ctx, strokes, brush);
    return storeBlurred(upload, await canvas.convertToBlob({ type: 'image/jpeg', quality: 0.9 }));
  } finally {
    bitmap.close();
  }
}
