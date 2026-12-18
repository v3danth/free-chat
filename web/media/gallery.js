// Drift: my gallery, the photos I sent, kept in this browser (IndexedDB)
// so I can send one again without finding it on the phone
// (docs/design/tonight/resend-photo.html). Rules:
//   - only photos I sent myself, exactly as sent (a blurred photo is kept
//     blurred); never a photo someone sent me;
//   - kept on this device only, per account, newest GALLERY_KEEP;
//   - Leave removes every account's photos, as it removes their chats
//     (session.js), and a guest who can never come back loses theirs;
//   - a browser that refuses storage (private windows do) still has the
//     gallery until the tab closes: the list in memory is the truth the
//     page reads, the database only brings it back next time.

const DB_NAME = 'drift-gallery';
const STORE = 'photos';
// GALLERY_KEEP bounds what one account keeps here: at a few hundred KB a
// photo (media.js shrinks before upload) that is under about 10 MB.
export const GALLERY_KEEP = 24;

// photos is my gallery, newest first: { key, owner, blob, animated }. The
// key is the time it was kept, so it also gives the order.
let photos = [];
let lastKey = 0;

// newKey is the clock, pushed up when two photos share a millisecond. A
// counter would need the stored keys read first, and a photo sent before
// that read ends would overwrite an old one.
function newKey() {
  lastKey = Math.max(Date.now(), lastKey + 1);
  return lastKey;
}

// request turns an IndexedDB request into a promise.
const request = (req) => new Promise((resolve, reject) => {
  req.onsuccess = () => resolve(req.result);
  req.onerror = () => reject(req.error);
});

let opening = null;

// database opens the gallery once. It rejects where the browser has no
// IndexedDB or refuses it; every caller treats that as "memory only".
function database() {
  opening ??= new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => req.result.createObjectStore(STORE, { keyPath: 'key' }).createIndex('owner', 'owner');
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
    req.onblocked = () => reject(new Error('gallery blocked'));
  });
  return opening;
}

// inStore runs work on the photo store and resolves once it is written.
async function inStore(mode, work) {
  const tx = (await database()).transaction(STORE, mode);
  const result = await work(tx.objectStore(STORE));
  await new Promise((resolve, reject) => {
    tx.oncomplete = resolve;
    tx.onerror = () => reject(tx.error);
    tx.onabort = () => reject(tx.error);
  });
  return result;
}

// memoryOnly swallows a storage failure: the gallery then lasts as long
// as the tab, which is still better than no gallery.
const memoryOnly = () => undefined;

// loadedFor is the account whose photos are in memory.
let loadedFor = null;

// openGalleryOf reads ownerId's photos from the device, once for each
// account that uses this tab. It is called on every hello, so a
// reconnect must not empty the list for a moment.
export async function openGalleryOf(ownerId) {
  if (loadedFor === ownerId) return;
  loadedFor = ownerId;
  photos = [];
  try {
    const kept = await inStore('readonly', (store) => request(store.index('owner').getAll(ownerId)));
    kept.sort((a, b) => b.key - a.key);
    // Photos sent while the read was on its way stay on top.
    if (loadedFor === ownerId) photos = [...photos.filter((p) => !kept.includes(p)), ...kept].slice(0, GALLERY_KEEP);
  } catch { memoryOnly(); }
}

export const galleryPhotos = () => photos;

// keepInGallery adds a photo ownerId just sent, and drops the oldest past
// GALLERY_KEEP. blob is the picture as it was sent.
export function keepInGallery(ownerId, blob, animated) {
  const photo = { key: newKey(), owner: ownerId, blob, animated: Boolean(animated) };
  const dropped = photos.slice(GALLERY_KEEP - 1);
  photos = [photo, ...photos.slice(0, GALLERY_KEEP - 1)];
  inStore('readwrite', (store) => {
    store.put(photo);
    for (const old of dropped) store.delete(old.key);
  }).catch(memoryOnly);
}

// removeFromGallery takes one photo off this device.
export function removeFromGallery(key) {
  photos = photos.filter((p) => p.key !== key);
  inStore('readwrite', (store) => store.delete(key)).catch(memoryOnly);
}

// clearGallery removes every account's photos from this device (Leave).
export function clearGallery() {
  photos = [];
  inStore('readwrite', (store) => store.clear()).catch(memoryOnly);
}

// clearGalleryOf removes the photos of one account that can never sign in
// here again (profile.js, forgetEarlierGuest).
export function clearGalleryOf(ownerId) {
  inStore('readwrite', async (store) => {
    for (const key of await request(store.index('owner').getAllKeys(ownerId))) store.delete(key);
  }).catch(memoryOnly);
}
