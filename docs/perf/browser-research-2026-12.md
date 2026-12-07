# Browser performance research: Chrome, Firefox, Safari (2026-12-06)

What the browser makers' own docs say about caching, loading and runtime
speed, checked against Drift's code. Support versions come from MDN's
browser-compat-data. Where the two research passes could not open a page,
the point is marked unverified.

## Already done in Drift

| Advice | Drift | Source |
|---|---|---|
| Hashed files `max-age=31536000, immutable`; HTML `no-cache` with an ETag | yes (`internal/static`) | developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Caching |
| An explicit Cache-Control on every response, never `no-store` as a default | yes: app `no-cache`, pages `public`, API `no-store` only on signed-in answers | same |
| `Vary` only on `Accept-Encoding` | yes | same |
| Brotli and gzip, made once | yes | developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Encoding |
| modulepreload for start-up chunks | yes | web.dev |
| No `unload` listener (Firefox drops the page from the back/forward cache) | none in web/ | web.dev/articles/bfcache |
| Close the WebSocket on `pagehide` (persisted), reopen on `pageshow` | yes. Chrome 149+ and Safari no longer need it; Firefox still does | web.dev/articles/bfcache |
| Yield in long work, fall back where `scheduler.yield` is missing (Safari) | Tonight builds cards in slices with `requestIdleCallback` + timeout, `setTimeout` on Safari | web.dev/articles/optimize-long-tasks |
| `content-visibility: auto` with `contain-intrinsic-size: auto` | yes, on the card list | developer.mozilla.org/en-US/docs/Web/CSS/content-visibility |
| Voice notes in the format each browser records (Safari: audio/mp4) | yes, both accepted | MediaRecorder.isTypeSupported |

## Changed today

1. **Public pages: `stale-while-revalidate=86400`.** A returning visitor
   sees the page at once while it is fetched again behind. Chrome 75,
   Firefox 68.
2. **Public pages prerender the app on hover.** A `Speculation-Rules`
   header (not an inline script, so the content security policy stays
   strict) points to `/speculation-rules.json`: prerender `/` with
   eagerness `moderate`, which starts when the pointer rests on a link.
   The app's modules are then loaded before the click. The app waits for
   `prerenderingchange` before it boots, so a saved login never connects
   or shows its owner online on a hover. Chrome only; Firefox (prefetch in
   preview) and Safari ignore it. Test: `TestPagesPrerenderTheApp`.
3. **iPhone: `dvh` for sheets, the photo viewer and document pages.**
   `100vh` on iOS is the height with the toolbar hidden, so the bottom of
   a tall sheet could sit under it. `100dvh` is the visible height; `vh`
   stays as the fallback for older browsers.

## Cross-browser INP check (tools/uibench/inp.mjs)

`node tools/uibench/inp.mjs [--online 5000] [--rounds 5]` drives real taps
and typing in Chromium, Firefox and WebKit (Playwright builds) against the
same fake server as the UI benchmark, and reads Event Timing: the API
behind INP, which all three engines have. The UI benchmark's LoAF numbers
are Chromium-only; this is the check for the other two.

Limits: no CPU throttling outside Chromium, so compare engines and runs,
not phones. Event Timing rounds to 8 ms. Playwright's Firefox records only
some synthetic taps as interactions (about 30 of 110), so its numbers are
partial.

**What it found:** with 5,000 people online, switching to the Tonight tab
took 280-296 ms in WebKit (Chromium: 24 ms). Event Timing split it: about
70 ms in the click handler, the rest painting. The handler rebuilt the whole
Tonight pane on every switch, sorting everyone again; and while the pane
was hidden, every join marked it for a rebuild, so in a busy room it was
always rebuilt.

**Fix:** a hidden Tonight pane is kept current the same way as a shown one
(its DOM changes cost nothing until it shows), and switching back shows it
without a rebuild when nothing is missing. Test PEOPLE-20.

| 5,000 online | INP before | INP after |
|---|---|---|
| WebKit | 280 ms (needs work) | 96 ms (good) |
| Chromium | 24 ms | 32 ms |
| Firefox (partial) | 72 ms | 128 ms |

WebKit's handler for the switch went from 63-85 ms to 2-3 ms. What is left
(about 90 ms, 168 ms in a busy room) is WebKit laying out the pane as it
appears after `display: none`. Chromium and Firefox moved only within the
8 ms rounding and run-to-run noise. Data:
`data/inp-cross-browser-2026-12-06.txt` (before) and `-after.txt`.

**Tried and rejected: `content-visibility: hidden` for hidden panes.**
The idea: keep a hidden tab's layout instead of `display: none`, panes
stacked in one grid cell. In WebKit, showing Tonight dropped from 88 ms to
32-40, but hiding it got as slow as the showing had been: switching to the
Lounge went from 24-48 ms to 240-296 ms, with the Lounge itself still on
`display: none`. WebKit pays when a big subtree enters
`content-visibility: hidden` about what it saves when it leaves, so the
switch only moved the cost. Applying it to both panes was worse (the
Lounge's feed took about 260 ms to show again). Chromium gained 16 ms.
Reverted; data in `data/inp-cross-browser-2026-12-06-content-visibility-rejected.txt`.
Lesson: measure both directions of a toggle, in WebKit, before trusting
`content-visibility: hidden` for tabs.

## Updates as a difference: Compression Dictionary Transport (done)

After a deploy, a returning visitor downloaded the whole bundle again. Now
each bundle file says it may be the dictionary for its next version
(`Use-As-Dictionary`); a browser that holds a version sends its SHA-256
(`Available-Dictionary`), and the server answers with zstd using that
file as the dictionary (`Content-Encoding: dcz`). Chrome 130 and Firefox
161 support it; other browsers get Brotli as before. The server keeps the
last 8 bundle files in `bundles/` beside the database, named by SHA-256,
so versions browsers hold survive restarts and deploys
(`internal/dictcomp`).

Measured:

| | Before (Brotli) | After (dcz) |
|---|---|---|
| Two real releases (927df21 -> db14c08), offline with zstd | 36.9 KB | 1.8 KB |
| Real Chromium, a small deploy, bytes over the wire (encodedBodySize) | 36.8 KB | 164 B |

Two bugs found by trying it in a real browser, both fixed and tested:
- esbuild renames a chunk whose bytes did not change when a file it
  imports is renamed. The browser then offers the same bytes as the
  dictionary; that is now a delta of about 66 bytes instead of a refusal.
- For a tiny file the delta can be bigger than the plain compressed copy
  (the dcz header alone is 40 bytes); the smaller one is sent.

Needs HTTPS in production (browsers use dictionaries only in secure
contexts; localhost counts). HAProxy passes the headers through.

## Photo blur off the main thread (2026-12-06)

On an iPhone 12 (iOS 27) turning on "Blur faces" froze the page for 2-3
seconds, and turning it off lagged too. The face detector (MediaPipe,
WebAssembly) loaded and ran several detection windows on the main thread,
then re-encoded the photo; turning blur off downloaded the original again.

Now the detector loads and runs in a worker (`web/blur-worker.js`, code
shared with the fallback in `web/media/blur-core.js`), starting to load as
soon as the send sheet opens. The sheet keeps every version it showed, so
switching blur off and on redraws from memory. The status line pulses
while the worker runs.

A classic worker, not a module worker: MediaPipe loads its glue with
`importScripts`, which module workers lack; the code comes in with
`import()`, which classic workers support in all three engines.

Measured on a laptop with a 3024 x 4032 photo, the longest gap between
frames while blurring:

| | First blur | Second blur |
|---|---|---|
| Main thread (before) | 83 ms | 33 ms |
| Worker (after) | 17 ms (one frame) | 17 ms |

A phone is several times slower, which fits the 2-3 s seen there. Test
UPLOAD-16 checks the worker runs.

## Canvas blur filters: WebKit ignores them (2026-12-06)

The whole-photo blur looked different on an iPhone and a laptop. A probe
in each engine: `ctx.filter = 'blur(4px)'` works on a page canvas and an
OffscreenCanvas in Chromium and Firefox, and does nothing in WebKit, which
every iPhone browser uses. Drift shrank a region to a few pixels and
relied on the filter to soften the blocks, so iPhones got hard blocks and
laptops got heavy mush.

Now the blur uses no filter: shrink, then stretch back in two smooth steps
(`web/media/blur-core.js`). Measured on the same test image, the hardest
jump between neighbouring pixels (hard block edges show as big jumps):

| | WebKit | Chromium | Firefox |
|---|---|---|---|
| Before (blocks + filter) | 210 | 67 | 65 |
| After (smooth stretch) | 17 | 14 | 17 |

The engines now differ from each other by about 10 on average (was 26 for
WebKit). The whole-photo blur is also gentler (40 blocks across, no blur on
top), and Blur by hand paints the same blur with a finger.

## Looked at and not done

- **A service worker.** With hashed files cached a year and a `no-cache`
  page, it would add offline support only, and a chat needs the network.
  It adds start-up work and update pitfalls (web.dev, service worker
  caching). Worth it only for an offline screen.
- **103 Early Hints.** It helps when the server takes time to build the
  page; Drift's page is built once and served from memory in microseconds.
  It also needs HTTP/2 through HAProxy end to end.
- **zstd** on its own: Brotli at build time is already smaller for static
  files. (It is used for dictionary deltas, below.)
- **`immutable` differences.** Firefox honours it; Chrome stopped
  revalidating on reload instead. Both avoid 304 storms, nothing to do.
- **LoAF everywhere.** Long Animation Frames exist only in Chrome. The UI
  benchmark's LoAF numbers are Chromium-only; Event Timing (INP) now works
  in all three (Safari 26.2), so a cross-browser INP check is possible.
- **`isInputPending`.** web.dev no longer recommends it. Drift does not
  use it.
- **localStorage on the main thread** (Firefox docs). Drift keeps a few
  small keys there; IndexedDB would matter only for large data.

## Support gaps to remember

- Safari: no `scheduler.yield`, no `scheduler.postTask`, no
  `requestIdleCallback` on iOS, no LoAF, `content-visibility` only from 18.
- Firefox: no LoAF, no NotRestoredReasons, no prerender.
- Firefox still blocks the back/forward cache on an open WebSocket.

## Sources

- developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Caching
- web.dev/articles/service-worker-caching-and-http-caching
- web.dev/articles/bfcache
- developer.mozilla.org/en-US/docs/Web/API/Speculation_Rules_API
- developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Status/103
- developer.chrome.com/blog/shared-dictionary-compression
- firefox-source-docs.mozilla.org/performance/bestpractices.html
- web.dev/articles/optimize-long-tasks
- developer.mozilla.org/en-US/docs/Web/API/PerformanceEventTiming
- developer.mozilla.org/en-US/docs/Web/CSS/content-visibility
- github.com/mdn/browser-compat-data (support versions)
