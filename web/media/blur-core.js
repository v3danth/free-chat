// Drift: finding and destroying faces in a photo, shared by the blur
// worker (web/blur-worker.js, off the main thread) and by blur.js when a
// worker cannot run. Plain functions on an ImageBitmap and OffscreenCanvas,
// so it works in both places.
//
// The detection windows, merging and face boxes follow face-glitch-mob's
// browser detector (frontend/gl/faces.js), where they were tuned.

// MEDIAPIPE must match MEDIAPIPE_VERSION in the Makefile.
const MEDIAPIPE = '/vendor/mediapipe/1.3.0';

// BlurUnavailable means the detector could not load here (not downloaded on
// the server, an old browser, offline). Blurring runs only in the browser,
// so the caller turns the blur switch off and says why.
export class BlurUnavailable extends Error {
  // The name survives a trip from the worker, where the class does not.
  name = 'BlurUnavailable';
}

let detectorPromise = null;

export function loadDetector() {
  detectorPromise ??= (async () => {
    const vision = await import(`${MEDIAPIPE}/vision_bundle.mjs`);
    const files = await vision.FilesetResolver.forVisionTasks(`${MEDIAPIPE}/wasm`);
    return vision.FaceDetector.createFromOptions(files, {
      baseOptions: { modelAssetPath: `${MEDIAPIPE}/face.tflite`, delegate: 'CPU' },
      runningMode: 'IMAGE',
      // Real faces score above 0.9; lamps and other clutter peak near 0.6.
      minDetectionConfidence: 0.75,
    });
  })().catch((ex) => {
    detectorPromise = null; // a later photo may try again
    throw new BlurUnavailable(ex.message);
  });
  return detectorPromise;
}

// detectionWindows are square crops to run the detector on: the whole
// photo, then overlapping windows of half and a quarter of the short side.
// The model sees a 128 px input, so a small face needs a smaller crop.
export function detectionWindows(width, height, minWindow = 256) {
  const windows = [{ x: 0, y: 0, w: width, h: height }];
  const short = Math.min(width, height);
  for (const side of [Math.floor(short / 2), Math.floor(short / 4)]) {
    if (side < minWindow) break;
    const stride = Math.floor(side / 2);
    for (let y = 0; y < height; y += stride) {
      for (let x = 0; x < width; x += stride) {
        const wx = Math.min(x, width - side);
        const wy = Math.min(y, height - side);
        if (!windows.some((w) => w.x === wx && w.y === wy && w.w === side)) windows.push({ x: wx, y: wy, w: side, h: side });
        if (x + side >= width) break;
      }
      if (y + side >= height) break;
    }
  }
  return windows;
}

function iou(a, b) {
  const inter = Math.max(Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x), 0) *
    Math.max(Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y), 0);
  return inter / (a.w * a.h + b.w * b.h - inter);
}

// mergeDetections keeps the best box when windows find the same face, and
// drops a box mostly inside a stronger one.
export function mergeDetections(found, overlap = 0.3) {
  const kept = [];
  for (const d of [...found].sort((a, b) => b.score - a.score)) {
    const covered = kept.some((k) => {
      const inter = iou(k, d) * (k.w * k.h + d.w * d.h) / (1 + iou(k, d));
      return iou(k, d) > overlap || inter > 0.6 * d.w * d.h;
    });
    if (!covered) kept.push(d);
  }
  return kept;
}

// faceBox widens a detection to a square that also covers hair, ears and
// chin, kept inside the photo.
export function faceBox(box, width, height) {
  const size = Math.max(Math.min(Math.round(Math.max(box.w, box.h) * 1.4), width, height), 1);
  const cx = box.x + box.w / 2;
  const cy = box.y + box.h / 2 - 0.08 * box.h;
  return {
    x: Math.round(Math.min(Math.max(cx - size / 2, 0), width - size)),
    y: Math.round(Math.min(Math.max(cy - size / 2, 0), height - size)),
    w: size, h: size,
  };
}

async function findFaces(bitmap) {
  const detector = await loadDetector();
  const crop = new OffscreenCanvas(1, 1);
  const ctx = crop.getContext('2d');
  const found = [];
  for (const win of detectionWindows(bitmap.width, bitmap.height)) {
    const scale = Math.min(640 / win.w, 1); // a fixed cost per window
    crop.width = Math.round(win.w * scale);
    crop.height = Math.round(win.h * scale);
    ctx.drawImage(bitmap, win.x, win.y, win.w, win.h, 0, 0, crop.width, crop.height);
    for (const d of detector.detect(crop).detections) {
      const b = d.boundingBox;
      found.push({
        x: win.x + b.originX / scale, y: win.y + b.originY / scale,
        w: b.width / scale, h: b.height / scale, score: d.categories[0]?.score ?? 0,
      });
    }
  }
  return mergeDetections(found).map((b) => faceBox(b, bitmap.width, bitmap.height));
}

// BLOCKS is how many blocks a face becomes across, and WHOLE_BLOCKS the
// whole photo. Shrinking a region to a few pixels and stretching it back
// destroys its detail for good. The whole photo keeps more (40 across, was
// 24 plus a strong blur on top, which read as mush): the scene and its
// colours stay, nobody in it can be told apart.
const BLOCKS = 6;
const WHOLE_BLOCKS = 40;

// smoothCanvas is a canvas whose drawImage stretches smoothly.
function smoothCanvas(w, h) {
  const c = new OffscreenCanvas(Math.max(1, w), Math.max(1, h));
  const ctx = c.getContext('2d');
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = 'high';
  return { c, ctx };
}

// softened is region r of source shrunk to blocks across and stretched back
// in two smooth steps, so the blocks melt into soft blobs. It uses no
// ctx.filter: WebKit (every iPhone browser) ignores canvas filters, so the
// same photo came out as hard blocks on a phone and as mush on a laptop.
function softened(source, r, blocks) {
  const across = Math.max(1, Math.round(blocks));
  const down = Math.max(1, Math.round(across * r.h / r.w));
  const tiny = smoothCanvas(across, down);
  tiny.ctx.drawImage(source, r.x, r.y, r.w, r.h, 0, 0, across, down);
  const mid = smoothCanvas(across * 4, down * 4);
  mid.ctx.drawImage(tiny.c, 0, 0, mid.c.width, mid.c.height);
  return mid.c;
}

// destroy replaces region r of ctx's canvas with its softened copy.
function destroy(ctx, r, blocks) {
  const soft = softened(ctx.canvas, r, blocks);
  ctx.save();
  ctx.beginPath();
  ctx.rect(r.x, r.y, r.w, r.h);
  ctx.clip();
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = 'high';
  ctx.drawImage(soft, r.x, r.y, r.w, r.h);
  ctx.restore();
}

// paintBlur destroys where strokes were drawn: each stroke is a list of
// points in the image's pixels, painted with a round brush of width brush.
// The blocks are about half a brush wide, so a stroke over a face hides it
// like the face blur does. It changes ctx's canvas in place.
export function paintBlur(ctx, strokes, brush) {
  const { width, height } = ctx.canvas;
  const soft = softened(ctx.canvas, { x: 0, y: 0, w: width, h: height }, width / Math.max(4, brush / 2));
  ctx.save();
  ctx.beginPath();
  for (const stroke of strokes) {
    if (!stroke.length) continue;
    for (const [i, [x, y]] of stroke.entries()) {
      // A round brush: a circle at each point, and the gaps between them.
      if (i > 0) {
        const [px, py] = stroke[i - 1];
        const steps = Math.ceil(Math.hypot(x - px, y - py) / (brush / 4));
        for (let k = 1; k < steps; k++) {
          const cx = px + (x - px) * k / steps, cy = py + (y - py) * k / steps;
          ctx.moveTo(cx + brush / 2, cy);
          ctx.arc(cx, cy, brush / 2, 0, Math.PI * 2);
        }
      }
      ctx.moveTo(x + brush / 2, y);
      ctx.arc(x, y, brush / 2, 0, Math.PI * 2);
    }
  }
  ctx.clip();
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = 'high';
  ctx.drawImage(soft, 0, 0, width, height);
  ctx.restore();
}

// blurBitmap is bitmap with its faces destroyed (or all of it, whole), as
// a JPEG, and how many faces it found.
export async function blurBitmap(bitmap, whole) {
  if (typeof OffscreenCanvas === 'undefined') throw new BlurUnavailable('no OffscreenCanvas');
  if (!whole) await loadDetector(); // fail early, before any work
  const canvas = new OffscreenCanvas(bitmap.width, bitmap.height);
  const ctx = canvas.getContext('2d');
  ctx.drawImage(bitmap, 0, 0);
  let faces = 0;
  if (whole) {
    destroy(ctx, { x: 0, y: 0, w: bitmap.width, h: bitmap.height }, WHOLE_BLOCKS);
  } else {
    const boxes = await findFaces(bitmap);
    for (const b of boxes) destroy(ctx, b, BLOCKS);
    faces = boxes.length;
  }
  const blob = await canvas.convertToBlob({ type: 'image/jpeg', quality: 0.9 });
  return { blob, faces };
}
