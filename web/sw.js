// The service worker exists for one thing: opening Drift with no signal
// shows Drift's own "You are offline" page, not the browser's error page.
// It keeps only that page and the files it needs. Chats, photos, names and
// the app itself are never stored on the phone (chats live only in memory),
// and every request still goes to the network first.

const CACHE = 'drift-offline-v1';
const OFFLINE_PAGE = '/offline.html';
// OFFLINE_FILES are everything the offline page loads.
const OFFLINE_FILES = [
  OFFLINE_PAGE,
  '/offline.js',
  '/style.css',
  '/v2.css',
  '/fonts/bricolage-grotesque-latin.woff2',
  '/fonts/instrument-sans-latin.woff2',
];
const KEPT = new Set(OFFLINE_FILES);

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(CACHE).then((cache) => cache.addAll(OFFLINE_FILES)).then(() => self.skipWaiting()));
});

// activate drops the copies of older versions and turns on navigation
// preload, so a page load does not wait for this worker to start.
self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    for (const name of await caches.keys()) if (name !== CACHE) await caches.delete(name);
    await self.registration.navigationPreload?.enable();
    await self.clients.claim();
  })());
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;
  if (request.mode === 'navigate') {
    event.respondWith(pageOrOffline(event));
    return;
  }
  const url = new URL(request.url);
  if (url.origin === self.location.origin && KEPT.has(url.pathname)) event.respondWith(freshOrKept(request));
  // Anything else is left to the browser, untouched.
});

// pageOrOffline is the page from the network, or the offline page when the
// network cannot be reached. A server answer, even an error, is passed on.
async function pageOrOffline(event) {
  try {
    return (await event.preloadResponse) || await fetch(event.request);
  } catch {
    return (await caches.match(OFFLINE_PAGE)) || Response.error();
  }
}

// freshOrKept is one of the offline page's files from the network, kept up
// to date in the cache on the way, or the kept copy with no network.
async function freshOrKept(request) {
  try {
    const response = await fetch(request);
    if (response.ok) {
      const copy = response.clone();
      caches.open(CACHE).then((cache) => cache.put(request, copy)).catch(() => {});
    }
    return response;
  } catch {
    return (await caches.match(request, { ignoreSearch: true })) || Response.error();
  }
}
