// Drift: photo blur off the main thread (web/media/blur.js). It loads the
// face detector and destroys faces in a worker, so the page keeps
// responding while it runs. A classic worker, not a module one: MediaPipe
// loads its WebAssembly glue with importScripts, which module workers do
// not have. The code itself comes in with import(), which classic workers
// support.

let core = null;

self.onmessage = async ({ data }) => {
  const { id, bitmap, whole, warm } = data;
  try {
    core ??= await import('/media/blur-core.js');
    if (warm) {
      await core.loadDetector();
      self.postMessage({ id, error: null });
      return;
    }
    const { blob, faces } = await core.blurBitmap(bitmap, whole);
    self.postMessage({ id, error: null, blob, faces });
  } catch (ex) {
    self.postMessage({ id, error: String(ex?.message ?? ex), unavailable: ex?.name === 'BlurUnavailable' || !core });
  } finally {
    bitmap?.close();
  }
};
