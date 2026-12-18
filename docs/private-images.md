# Drift: Private Images

Nov 15, 2026 · @Vedant · Status: built, with changes (see below)

**Read this first.** This page began as the plan of Nov 15. The code
differs from the plan in three big ways:

- **No vault.** Originals are kept plain on disk, not encrypted
  (decision 1). A blurred copy is its own media row that points at its
  original.
- **Blur runs in the browser.** The plan's Python sidecar was built, then
  replaced by blur in the browser, and removed on 2026-12-06.
- **View once is only in private chats.** Rooms have been text only since
  2026-12-06 (`docs/tonight-server.md` section 4).

These parts say what the code does today: the Summary and Threat model
tables, Copy, Data changes, Decisions, As built, and Blur in the browser.
The other sections are the plan, kept as history. Their sidecar and vault
parts are not the code today.

## Summary

Goals:

- Make images in Drift hard to keep and easy to trace.
- Add view-once photos (photos the other person can open only one time).
- Let a sender blur faces before the other person gets the photo.

The server keeps the original next to the blurred copy, for the sender and
staff. It deletes both once the retention time (how long we keep data) has
passed since the photo was uploaded or last sent.

What we can promise, and what we cannot:

| Goal | Possible on the web? | What we build |
|---|---|---|
| No "Save image", no link to share | Yes | Images exist only behind a signed-in request; no public URL, nothing cached |
| No screenshots | **No.** The operating system takes them, and a second phone can take a photo of the screen. Netflix-style blacking out needs DRM video (Widevine, FairPlay), a paid licence service, and still fails in desktop Chrome | Make capture awkward: a view-once photo (the default) opens one time, with a tap, for 10 seconds; a kept photo (sent with Open once off) shows only while held down; both close on a screenshot shortcut or when the window loses focus; private chats hide when the window is out of focus or the mouse leaves it (as Snapchat for Web does); put the viewer's name into every copy of a still photo (a moving GIF is not marked), so a leaked copy names the person who leaked it |
| Screenshot alerts | **Partly.** Browsers see the start of Cmd+Shift / Win+Shift shortcuts, PrintScreen (after it happens, on Windows) and printing. They do not see phone screenshots, other tools or cameras | The sender is told the viewer "may have taken a screenshot"; the UI never says screenshots are detected or blocked |
| View once | Yes, if the server enforces it | The first open claims the image in one atomic write (a write that fully happens or does not happen at all); any later open gets `410 Gone` |
| Blurred faces that cannot be recovered | Yes, if the pixels are destroyed, not just blurred | The browser destroys each face before the copy is uploaded: a padded face is shrunk to 6 blocks across and stretched back, so no features are left to unblur (see Blur in the browser) |

## Problem

1. **Every image has a public link that never expires.**
   `/media/full/<key>.jpg` is served without sign-in, with
   `Cache-Control: public, max-age=31536000, immutable`
   (`internal/media/handler.go`). Anyone who gets the link can open it until
   the image is deleted: through a forward, browser history, or a proxy
   cache. The browser also keeps a copy on disk for a year.
2. **Chat shows images as plain `<img>` tags.** Right-click, "Save image as"
   and drag-to-desktop all work (`shot` and `openLightbox` in `web/app.js`).
3. **You cannot share a photo of yourself without showing your face.** There
   is also no photo that disappears once seen. On a stranger-chat app, these
   two things make sending a photo feel safe.

## Threat model

Who might try to misuse photos, and what stops them:

| Who | Wants | Stopped by |
|---|---|---|
| Curious recipient | Save the photo | No link, no cache, canvas viewer, no right-click menu (stops casual users only) |
| Determined recipient | Keep it anyway (devtools, screen capture, a second camera) | Cannot be stopped. The name put into every copy of a still photo makes them think twice. A moving GIF carries no name, and the send sheet says so |
| Third party with a forwarded link | Open it | Every request must be signed in and is checked against the message |
| Someone who breaks into the server | Originals behind blurred photos | Not stopped: originals are stored plain on disk, not encrypted (decision 1). The janitor deletes them after the 7-day retention, so only recent ones are there |
| Insider (staff) | Browse originals | Besides the sender, only staff can open an original (moderators and admins, with two-step sign-in on); every staff open is written to the audit log |
| Face recognition (by a person or a model) | Identify a blurred face | In the browser, each face box is made 40% bigger to cover hair, ears and chin, then shrunk to 6 blocks across, so no features are left; the detector also scans smaller parts of the photo to find small faces; the sender checks the result, and can blur by hand or blur the whole photo |

## Constraints

- One Go binary on one server. The blur engine (face-glitch-mob) is written
  in Python and OpenCV. So it runs as a sidecar: a separate program that the
  Go server calls.
- Go already re-encodes uploads (`media.Process`). This removes EXIF and GPS
  data. The sidecar only ever sees those clean bytes, at most 1280 px.
- Image decodes share one memory budget (`Service.decodes`): 384 MB on a
  big server, half the memory limit on a small one (175 MB on a 512 MB
  Render plan; `FitDecodes`).
  Each decode first reserves what the image's header says it will need, so
  two very large photos wait for each other, and small ones run side by
  side. At most 4 run at once (fewer on a small server), so many photos at
  once cannot slow down chat. Blur and watermark share this limit.
- Photos in private chats need the reveal ladder at `close`. That rule
  stays.
- Retention is 7 days (`DATA_RETENTION`), counted from when a file was
  uploaded or last sent. Every file follows it, except a card photo, what
  a report still needs, and what is taken down (see As built).

## Design

### 1. No public images

- Delete the public `GET /media/{full|thumb}/...` route for chat images.
- Add a new `GET /media/messages/{messageID}/{full|thumb}`, signed in. The
  server loads the message. It checks `message.Involves(viewer)` and that
  the image is not removed. Then it streams the bytes with these headers:
  `Cache-Control: no-store, private`, `Content-Disposition: inline`,
  `X-Content-Type-Options: nosniff`, `Cross-Origin-Resource-Policy: same-origin`.
- The client fetches the image with its bearer token. It draws the image on
  a `<canvas>` and throws away the bytes. There is no `src` to copy and
  nothing in the cache.
- The sender's own upload preview uses the same kind of endpoint for an
  unsent upload: `GET /media/{mediaID}/preview` (owner only).
- Profile photos (shown once two people get closer) move behind
  `GET /media/people/{userID}/photo`. It is checked against the hub's
  ladder. This is phase 2, because the ladder lives in the hub's memory.

### 2. A name on every copy

- The server draws each copy fresh for its viewer. It adds a faint repeated
  line of the viewer's name and a 6-character code across the whole image.
  The line is turned -30 degrees, at 8% opacity.
- The code is `HMAC(server key, viewer, message)`. So staff can trace a
  leaked screenshot to one account and one message. But the image does not
  carry an ID that anyone else can read.
- The server draws it, not the browser. A watermark drawn in the browser can
  be deleted in devtools.
- Cost: decoding, drawing and encoding a 1280 px JPEG takes about 15 ms. A
  small LRU cache of (message, viewer) results keeps repeat opens of normal
  photos cheap. View-once photos are never cached.

### 3. View once

- A sender turns on "View once" before sending. The message row gets
  `view_once = 1`.
- To open: `POST /media/messages/{id}/open`. The server runs
  `INSERT IGNORE INTO message_views (message_id, viewer_id)`.
  - One changed row means this is the first open. The server streams the
    watermarked image, then deletes the served file.
  - Zero rows means `410 Gone`, "Already opened".
- A view-once image has no thumbnail. The chat shows a sealed placeholder.
- The sender cannot open it again either. It cannot be sent again from
  Recents.
- Both sides get a `viewed` event, so the sender sees "Opened".
- If the download stops in the middle, it still counts as opened. This is
  on purpose: a retry would let the recipient get it twice.

### 4. Face blur

Flow: Go re-encodes the upload as it does today. If blur is on, Go sends the
clean JPEG to the sidecar over a Unix socket (5 s timeout). It gets back the
blurred JPEG and the face boxes.

What must change in face-glitch-mob before Drift can use it:

| Today | Why it fails privacy | Change |
|---|---|---|
| `LIKENESS=0.9`: `keep_likeness` puts the original's low frequencies (the rough shapes and colours) back | Face recognition works on faces as small as 16 px; the thumbnail still looks like the person | Force `likeness=0` on the privacy path |
| Glass bends the real face pixels | Bending moves pixels but keeps them; blur and movement can be partly undone | First replace each face with a 4x4 mosaic plus noise, then paint glass over that |
| Haar frontal cascade (an old face finder) | Misses profiles, tilted faces, dark skin and small faces. A missed face is a leak | YuNet (`cv2.FaceDetectorYN`, 230 KB ONNX model), with Haar kept as a second vote |
| The box fits tightly around the face | Hair, ears and jaw also identify people | Make every box 30% bigger |

Fail closed: if something goes wrong, do not send. If the sidecar is down or
too slow, the upload fails with a clear message. It never sends the photo
unblurred without telling anyone.

The sender always sees the result before sending, with the number of faces
found. This is because the face finder can miss faces.

### 5. Originals, sealed

- With blur on, the server keeps two files: the blurred copy (served) and
  the original (never served).
- Originals go to `<root>-vault/`. They are encrypted with AES-256-GCM using
  `MEDIA_VAULT_KEY` from the environment, with one random nonce per file.
- Only `GET /admin/media/{id}/original` reads them, for a report that staff
  are reviewing. Each read writes an audit row (who, which image, when,
  why).
- The janitor (cleanup job) deletes vault files after the 7-day retention,
  the same as messages. Removing an image also deletes its vault file.
- View-once photos keep their original in the vault for the same 7 days. So
  staff can still review a report filed from inside the viewer.
- Hash bans check the original's hash. So blurring a banned image does not
  get it past the ban.

## UI

### Persona and job

*Maya, 26, is on her phone at 1 am. She has just reached "Photos are open"
with someone she has talked to for an hour.* When I want to share a photo, I
want to choose how much of me it shows and how long it lasts. Then I can
share without worrying where it ends up.

Success metric: the share of photos in private chats sent with blur or view
once. Also, how often people give up on a send at the preview sheet (target
under 15%).

Principles:

1. **Show, then send.** Nothing is sent until the sender has seen exactly
   what the other person will see.
2. **Promise only what is true.** Never say "screenshots blocked".
3. **Fail closed.** If privacy cannot be applied, do not send.
4. **Quiet by default.** The privacy controls are on the preview, not in
   settings.

Reference apps: WhatsApp and Instagram "view once" (sealed bubble, "Opened"
receipt), Signal (blur faces tool before sending), Snapchat (the viewer
hides when you leave it).

### Send flow

```mermaid
flowchart LR
  A[Tap photo button] --> B[Pick file]
  B --> C[Uploading...]
  C --> D[Preview sheet]
  D -->|Blur faces on| E[Finding faces...]
  E --> F{Faces found?}
  F -->|Yes| G["2 faces blurred" + preview]
  F -->|No| H["No faces found" + Blur whole photo]
  E -->|Sidecar down| I[Can't blur right now]
  G --> J[Send photo]
  H --> J
  D --> J
  D --> K[Cancel]
```

Preview sheet (phone, 375 px):

```
+-------------------------------------+
|  Send to rahul                   x  |
|  +-------------------------------+  |
|  |                               |  |
|  |        photo preview          |  |
|  |      (canvas, blurred)        |  |
|  |                               |  |
|  +-------------------------------+  |
|  [face icon] 2 faces blurred        |
|                                     |
|  Blur faces                  [ on ] |
|  View once                   [ on ] |
|  They can open it one time.         |
|                                     |
|  [ Cancel ]          [ Send photo ] |
+-------------------------------------+
```

- Both switches remember the last choice on this device.
- The switch is called "Open once" in the app. The line under it is
  always shown, and says what the switch does. Then it says whether
  copies carry the viewer's name (see Copy). The server puts the name on
  every copy of a still photo, but not on a moving GIF. Until 2026-12-08
  the sheet promised the name for a GIF too (finding F86).

### Receive flow

Bubble states (always an icon plus text, never colour alone):

| State | Recipient sees | Sender sees |
|---|---|---|
| Sealed | [eye icon] Photo, view once. Tap to open | [eye icon] Photo, view once. Sent |
| Opening | Spinner, "Opening..." | (unchanged) |
| Opened | [check icon] Opened | [check icon] Opened 1:42 am |
| Expired (7 days) | Photo expired | Photo expired |
| Removed (report) | This photo was removed | This photo was removed |

Viewer:

- Full screen, black background, image on a canvas.
- View once: a 10-second ring counts down, with the seconds shown as text.
  Closing early ends the view. With `prefers-reduced-motion`, only the
  number changes.
- A kept photo you receive (sent with Open once off) shows only while
  pressed (with the pointer, or Space/Enter), and stays blurred in the
  chat. Until 2026-12-06 every view-once photo was held too, and its
  countdown ran only while held. Now a view-once photo opens with a tap,
  and its 10 seconds run at once.
- The canvas is cleared, not just hidden, when:
  - the window loses focus,
  - the tab is hidden,
  - Cmd+Shift or Win+Shift is pressed (the start of the system screenshot
    shortcuts, so the photo is gone before the last key),
  - `PrintScreen` is released,
  - or the page prints.

  Coming back to a view-once photo does not bring it back.
- The shortcut, `PrintScreen` and print cases also send
  `POST /media/t/{ticket}/captured`, at most once per photo per page. The
  server accepts it only for private-chat tickets, and only from the other
  person. The sender gets a `captured` event: "{name} may have taken a
  screenshot of your photo".
- Privacy curtain (`FEATURES.privacyCurtain`): private chat messages blur
  behind "Hidden while you are away" while the window is out of focus or
  the mouse is outside it.
- No right-click menu, no drag, no text selection on the viewer.
- Footer: "Marked with your name", only on a still photo someone else
  sent (the copies the server marks), and a Report button. Until
  2026-12-08 the footer said it on every photo, also on your own photo
  and on a moving GIF, which carry no name.

### Copy

The text the app shows today (`web/core/words.js`; the "already opened"
words come from the server):

| Where | Text |
|---|---|
| Blur on, working | Finding faces... |
| Blur done | 2 faces blurred. Check nothing was missed. |
| No faces | No faces found. |
| After a face blur, faces found or not | A "Blur the whole photo" button, since the finder can miss a face |
| Whole photo blurred | Whole photo blurred. |
| Blur by hand (a button on the send sheet, for every photo except a GIF) | Blur by hand |
| Painting | Paint over anything to hide. With the buttons Undo stroke, Discard and Done |
| Blur by hand, done | Blurred where you painted. Check nothing was missed. |
| This browser can't blur | This browser can't blur photos. Send without blur, or try another browser. (In the sheet's red box, as every refusal on the sheet is) |
| Under Open once, on | View once: they can open it one time, for 10 seconds. |
| Under Open once, off | They can look again: it stays blurred in the chat and shows while held. |
| Then, for a still photo | Screenshots can't be blocked on the web, so every copy carries their name. |
| Then, for a moving GIF | Screenshots can't be blocked on the web, and a moving GIF does not carry their name. |
| Viewer footer, on a still photo someone else sent | Marked with your name |
| Already opened | Already opened. View-once photos and play-once voice notes open one time. |
| Expired | Not built. The plan was "This photo expired. Photos are kept for 7 days." Today the server answers "image not found", and the app shows it as a sentence: "Image not found." |

### Accessibility

- The sealed bubble is a `<button>` named "Photo, view once. Open".
- Screen readers hear the countdown once ("10 seconds") through a polite
  live region. They do not hear it every second.
- Switches are real checkboxes with labels. Touch targets are 44 px.

### State machine (view-once bubble)

```
sealed --open--> opening --200--> open --close|timeout|blur--> spent
opening --410--> spent
opening --error--> sealed (toast, the claim did not happen)
any --removed--> removed
any --expired--> expired
```

`opening --error--> sealed` applies only when the server says nothing was
claimed (the network refused the request before it reached the server).
Once the server returns 200, the photo is spent, even if drawing it fails.

## Data changes (now in internal/database/schema.sql)

What `schema.sql` has for private images (SQLite; other columns left
out):

```sql
CREATE TABLE media (
    -- A blurred image is its own row and points at the original.
    source_id   INTEGER NULL REFERENCES media (id) ON DELETE CASCADE,
    -- A voice note's length (0 for images), so a listener sees it before
    -- playing a play-once note.
    duration_ms INTEGER NOT NULL DEFAULT 0,
    -- Set when staff take the image down.
    removed_at  DATETIME NULL
);

CREATE TABLE messages (
    -- The image opens one time for each viewer.
    view_once    INTEGER NOT NULL DEFAULT 0
);

-- One row for each (message, viewer) that opened a view-once image.
CREATE TABLE message_views (
    message_id INTEGER NOT NULL,
    viewer_id  INTEGER NOT NULL,
    viewed_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    PRIMARY KEY (message_id, viewer_id)
) WITHOUT ROWID;
```

The plan also had `media.blurred`, `media.vault_key`, `media.once` and a
`media_vault_reads` table, written for MySQL (Drift used MySQL until
2026-12-02). None were built. `source_id` marks a blurred copy, there is
no vault (decision 1), and each time staff open someone's image it is a
`view_media` row in `mod_actions`.

## Phases

1. **No public images:** signed-in endpoints, `no-store`, canvas viewer, no
   save menu. This alone removes the biggest leak.
2. **View once:** new columns, claim, `viewed` event, sealed bubble.
3. **Watermark:** a copy for each viewer, HMAC code, LRU.
4. **Face blur:** face-glitch-mob privacy path, sidecar, vault, admin read
   with audit, preview sheet.
5. **Profile photos** behind the ladder check.

## Testing

- Go:
  - Claim race: 100 goroutines open one view-once image, and exactly one
    gets the bytes.
  - `Involves` checks on every endpoint.
  - Vault round trip works, and a wrong key fails.
  - The janitor deletes vault files.
  - A sidecar timeout fails closed.
- Python:
  - The privacy path never returns a face area that matches the input
    (correlation of the face area before and after is below 0.1).
  - Boxes are padded.
  - YuNet finds the faces in the test set that Haar misses.
- Web:
  - State machine table test for the bubble.
  - Simulator run with view-once sends.
  - Check by hand that nothing appears in DevTools > Application > Cache.

## Decisions (Nov 15, 2026)

1. **Originals:** the sender and staff may open them. They are stored
   unencrypted on disk, like the rest of the uploads. We accept this
   trade-off: anyone who gets disk access sees every unblurred face. So the
   janitor deletes originals (and their blurred copies) at
   `DATA_RETENTION`, and every staff open is in the moderation log.
2. **View once** works in private chats (after getting closer) and in the
   room. In the room, each person may open it once. Changed on
   2026-12-06: rooms are text only now (`docs/tonight-server.md` section
   4), so view once is only in private chats.
3. **Watermark on every photo**, for every viewer except the owner. As
   built, a moving GIF is not marked (see below), and the app says so.

## As built (differences from the design above)

- **Tickets, not message lookups.** The design said
  `GET /media/messages/{id}/...` would check the message row. Instead, each
  image in a message event carries a signed ticket (`internal/mediaticket`:
  HMAC-SHA256, 128-bit tag, key derived from `JWT_SECRET`). The ticket names
  the image, the message, and who may open it.
  - Opening needs no database read to check permission.
  - It never races the background message writer. That writer may not have
    saved the message yet when the recipient taps it.
  - The request must still be signed in as someone the ticket allows.
- **Images name their id.** Each image in a message, and the photo on a
  close card, carries its media id (`media_id`, `photo_id`), so a person
  can report the photo itself. The id opens nothing: the ticket does, and
  every route that takes an id checks who is asking (own images, reports,
  staff).
- **No vault.** We followed decision 1. A blurred copy is its own media row,
  with `source_id` pointing to the original. There is no separate encrypted
  store and no `MEDIA_VAULT_KEY`.
- **Every image follows the retention, counted from its last use**
  (2026-12-07). The janitor deletes a photo, voice note or GIF, with its
  blurred copies and its files, once it was uploaded or last sent more
  than `DATA_RETENTION` ago (`PurgeMedia` in `internal/janitor`). It keeps
  a card photo, what an open report still needs
  (`moderation.MediaReportsNeed`), and what is taken down. An original
  also stays while a blurred copy of it is newer, a card photo, or in a
  newer message, since deleting the original deletes the copy. A copy a
  moderator removed does not keep its original: its files are already
  gone, and the original is the most sensitive file on disk. Before this,
  the janitor deleted only originals that had a blurred copy (with every
  copy, reported ones too), so a member's other photos, voice notes and
  GIFs stayed until the account was deleted (finding F64).
- **The served file is kept after a view-once open.** The claim row in
  `message_views` is what stops a second open. So the sender can still open
  their own photo, and staff can still review a report.
- **The watermark is the viewer's name, account id and time** (UTC), not an
  HMAC code. It is only ever on that viewer's own copy. And an id traces a
  leak without a lookup tool. A moving GIF is not marked: every frame
  would need its colours worked out again (`serve` in
  `internal/media/service.go`).
- **Every 1280 px mark costs about 17 ms** (`BenchmarkMarkForViewer`). The
  decode budget runs one per CPU the server may use (`GOMAXPROCS`), at most
  4, so one server marks about 60 to 240 opens a second (one CPU to four).
  If that ever becomes a limit, the next step is a cache of marked copies
  for normal photos. View-once copies must never be cached.
- **Blur sidecar** (face-glitch-mob `server/privacy.py`; removed on
  2026-12-06, see Blur in the browser):
  - It runs YuNet at 1x, and at 2x for small faces, plus Haar. Boxes are
    padded 30%.
  - The default style is frosted glass. Each padded face is shrunk to 8
    colours across (the face itself about 5). So the features are gone for
    good, not just blurred. Head shape and skin tone stay.
  - `PRIVACY_STYLE=glass` gives the older destroy-then-glass look.
  - Thresholds, padding and frost strength are `PRIVACY_*` variables (see
    the face-glitch-mob README).
  - It takes about 0.4 s per photo, mostly for finding faces.
  - The low thresholds also put boxes on a few lamps and reflections. This
    costs nothing. It can still miss faces, so the send sheet always says
    "Check nothing was missed" and offers "Blur the whole photo".
- **A removed message takes its image with it.** Every open by ticket
  checks that the message is not hidden (one query with the image row). So
  after a moderator removes the message, or reports hide it, its image
  answers `410` ("this message was removed") for everyone, the sender
  included. If the reports are dismissed, the message and its image come
  back. The sender still has the image at `/media/own`, and can send it
  again; another message with the same image is not affected. To take the
  image itself down, staff remove the image.
- **Upload memory is counted before decoding.** A progressive JPEG keeps
  every DCT coefficient while it decodes, about 4 bytes per pixel per colour
  channel. The header check counts this, so a 500 KB progressive JPEG of
  6320x6320 (which took 825 MB) is refused as too large. Big photos are
  first shrunk by averaging 2x2, 4x4 or 8x8 blocks, then the slow filter
  does the last step of less than 2x. Its scratch buffer stays small. A 12 MP
  phone photo now peaks at 92 MB (was 140 MB) and takes 0.37 s (was 0.53 s);
  a 40 MP baseline JPEG peaks at 192 MB (was 368 MB). The result looks the
  same (45 dB PSNR against the old output). `TestProcessPeakHeap` and
  `BenchmarkProcessPhoto` measure it.
- **Recents from an earlier visit** can no longer be sent again. An image
  opens only for the account that uploaded it, and a new guest visit is a
  new account.

## Blur in the browser (2026-12-03)

The app now blurs photos on the sender's device. It finds faces with
Google's MediaPipe face detector, which runs in the browser as
WebAssembly. Drift serves the detector itself (`make mediapipe` puts it in
`data/mediapipe`), so neither the photo nor the person's address goes to
Google or a CDN. Each face is shrunk to a few blocks and stretched back,
then blurred, so no detail is left to sharpen. The copy goes to `POST
/media/{id}/blurred` and is stored exactly as before: it points at the
original, which only the sender and staff can open.

Blurring on the sender's device is safe, because the blur protects the
sender's own photo: someone who skipped it would only expose themselves.

The server face service (`BLUR_URL`, a Python sidecar) was removed on
2026-12-06: the browser does all of it. A browser that cannot run the
detector says so and the switch turns off, so blur still fails closed.
The sections above describe the sidecar as it was designed; they stay as
history.

The detector is about 4 MB to download (gzipped). The app loads it in the
background the first time someone picks a photo to send, while the photo
uploads, so the first blur does not wait. It never loads when the page
opens.

**Blur by hand** (2026-12-07). The finder can miss a face, so the send
sheet also has Blur by hand. The sender paints over anything with a
finger or the mouse, and Done blurs exactly there, on top of any face
blur. The result is stored like any blurred copy, through `POST
/media/{id}/blurred`.

## My gallery, on the device (2026-12-18)

The owner asked for a way to send a photo again without finding it on
the phone a second time. There are two ways (web/media/resend.js).

**Send to someone else.** A button beside a photo of mine in a chat. It
sends the same stored file to up to 5 other close chats. The server
checks the file is mine on every send, so nothing is uploaded and no copy
is made. Each person gets a message of their own, with their own name on
their copy. Open once is asked each time.

**My gallery.** The photos I sent are kept in this browser, in
IndexedDB (web/media/gallery.js). The Photo button shows them before the
phone's picker. A pick is uploaded again from the device, so it still
works after the server deleted its old copy.

Rules:

- Only photos I sent myself. A photo someone sent me never enters the
  gallery and has no "Send to someone else".
- A photo is kept exactly as it was sent. A blurred photo stays blurred;
  the clear one is not kept.
- The newest 24 for each account. Photos are shrunk before upload, so
  this is about 10 MB at most.
- The gallery never leaves the device. The server does not know it
  exists.
- "Remove from this device" takes one photo out. Leave Drift empties the
  gallery of every account on this device, as it removes their chats. A
  guest who can never sign in again loses theirs too.
- A browser that refuses storage (a private window) keeps the gallery
  only until the tab closes.

**The trade-off.** Before this, Drift kept no photo on the device. Now a
person who opens this browser can see the photos its owner sent, like
the phone's own photo gallery. That is why the sheet says "kept on this
device only" and why Leave removes them. People on a shared computer
should use Leave.


## How to test the retention

**Automatic.** `make ci` and every push on GitHub run these. To run them
alone:

| What | Command |
|---|---|
| Old images nothing needs are deleted; card photos, reported and taken-down images stay | `go test -race -run 'TestSweep\|TestStoreSQL\|TestDeleteKeepsWhatReportsNeed' ./internal/janitor/` |
| The cost of a sweep, with 200,000 closed reports | `go test -run '^$' -bench PurgeMedia -benchmem ./internal/janitor/` |

**By hand** on the dev server. The shortest retention is an hour:

1. Start the server with `DATA_RETENTION=3600 LETTER_DELAY=60
   JANITOR_INTERVAL=60` (a letter must wait less than the retention).
2. Give a member a card photo. In a close chat, send a photo and a voice
   note.
3. An hour later the log says `janitor purged` with `images` above 0.
   The chat photo and the voice note no longer open. The card photo
   still shows.
