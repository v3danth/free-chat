# To do: parked questions and work

Parked by the owner on 2026-12-10. Each item says what it is, why it
matters, what is already done, and what is needed to start. Nothing here
is being worked on until the owner picks it up.

## 1. Email check on sign-up

**What.** When someone makes an account with an email, Drift sends a
6-digit code. Until they type it in, the new account stays limited (for
example: no knocks or photos).

**Why.** It is the biggest remaining hole against banned people coming
back. A new Gmail address takes a minute, and today any email works
without proof. Device signals (F121 to F124, F129) and the network watch
(F123) catch many returns, but a careful person on a new phone and a new
network still gets through.

**Done so far.** Nothing. The sign-up flow, the guest/member split and
the limits on new accounts (`chat.ProbationFor`) already exist and can
carry it.

**Needs from the owner.**
- Pick an email service and make an account: Amazon SES (cheapest,
  needs domain checks) or Postmark (simplest), a few dollars a month.
- A sending address on our own domain, so the domain must be chosen
  first (see item 2).
- Decide what an unchecked account may not do, and for how long the
  code is valid.

**Size.** About half a day once the service is ready.

## 2. Launch decisions

**What.** The domain name, which country to launch in first, and the
budget.

**Why.** The email check, real landing pages, the legal documents and
marketing all wait on these.

**Done so far.** Research in `docs/go-to-market.md`, brand notes
(Drift, English only), marketing plans in `docs/marketing/`.

**Needs from the owner.** The three choices. If the UK or EU is first,
item 4 must be signed before launch.

## 3. Fingerprinting questions still open

From `docs/research/fingerprinting.md` ("Owner's decisions" and "Open
questions"). Questions 1 to 4, 6 and 7 are answered or built.

- **Question 5: phone number check.** Optional, as a "verified" badge or
  only for accounts the system flags. Strongest defence against ban
  evasion, but costs money per text (for example Twilio Verify, a few
  cents each) and puts some people off. Needs: yes or no, and a budget.
- **Question 8: paid services.** A commercial device-recognition service
  (for example Fingerprint Pro, roughly 100 dollars a month and up) or a
  VPN and proxy detection feed. Better accuracy than the free render
  print, which Safari, Brave and strict Firefox scramble. Needs: a
  budget and an account.
- **JA4 (the TLS print).** Not a question, a blocked task: Render ends
  TLS before Drift sees the browser's ClientHello, so it can only be
  built after the move to our own server with HAProxy
  (`docs/deploy.md`, `deploy/haproxy.cfg`).

## 4. Legal drafts to sign

**What.** `docs/legal/lia-device-signals.md` and
`docs/legal/dpia-device-signals.md`, plain-English drafts.

**Needs.** The owner or a lawyer fills in the parts in [brackets] and
signs, before an EU or UK launch. Two points are marked for a lawyer:
- whether the EU needs a consent step before the render print is read;
- whether an automatic ban needs a person to review it first (Article
  22 of the GDPR).

## 5. Known trade-offs to watch after launch

- The render print with two parts bans on any network (the owner's
  choice, F129). People with the same phone model and similar settings
  may be banned by mistake for up to 7 days. Moderators see each one on
  the desk ("Draws like the device of banned X" for hints; automatic
  bans are listed with their end) and can lift it. If wrong bans show
  up, tighten the rule (for example require the same network too).
- `DELETED_ACCOUNT_DAYS` is now 365 days (decided 2026-12-10). Ask the
  lawyer reviewing item 4 whether a year fits each launch country.
- Render auto-deploy is set to "After CI Checks Pass" and worked on
  2026-12-09.

## 6. Page gaps found by the audit (2026-12-10)

Four agents compared the page with the page before the Tonight redesign
(f144bcc), SPEC.md, requirements.md and the mockups, and the desk with
the staff server; a second agent checked each finding. The GIF picker
was the first such gap (now rebuilt, F133). These are left, all small.
The CEO review (docs/ceo-review-2026-12-10.md) says to freeze features
until launch, so decide which, if any, go before it.

1. **Sound switches for knocks and room messages.** `web/ui/sounds.js`
   still reads `room` and `knock`, but the Sounds sheet
   (`web/ui/me.js` openSounds) shows only Sound on and Vibrate. Room
   sounds can never be turned on; knocks can be muted only with all
   sound. Two switch rows and their words.
2. **People filter and sort** (Everyone / Men / Women; Longest here /
   A-Z). In the page before f144bcc (`web/room/people.js`
   peopleControls); listed in the requirements decisions of
   2026-11-28. One checker thought the cut was on purpose: owner's call.
3. **Note to self about a person**, kept on the device only. Removed
   with `web/room/closeness.js`; docs/design/README.md:311 still lists
   it in the chat menu.
4. **Opener questions as chips when knocking.** Removed with
   closeness.js (OPENERS); docs/design/README.md:296 still asks for
   "openers as chips".
5. **Recent GIFs and photos in the GIF picker**, send again in one tap.
   The old picker had a Recent tab (readRecents, writeRecents).
6. **Handled reports on the desk.** `GET /admin/reports` takes
   `status=actioned|dismissed`; the desk only asks for `open`
   (`web/desk/desk.js`).
7. **Undo after a plain block** (from a card or a knock). Only Leave
   and block has Undo (`web/room/people.js` blockPerson).
8. **The Tonight loading state.** Designed, not built: the page is
   blank until hello arrives.

Checked and not gaps (cut on purpose by the redesign): the typed city
field, coloured names and glows, "pick this up tomorrow", the "you
talked before" card. Loose end: the server still stores and checks the
typed `location`, and the desk shows it, but nobody can set it now;
remove it from the server or bring the field back.

Fixed the same day: the GIF picker's tiles overlapped on phones (a grid
squeezed to the sheet's height); they are now square tiles in wrapping
rows that scroll.

## 7. Set aside by the owner (2026-12-10)

- **Photo safety from the CEO review** (matching uploads against
  known-abuse hash lists such as PhotoDNA or PDQ with NCMEC reporting,
  and a 48-hour takedown form for intimate images). The owner said to
  ignore it for now. Note: US law (18 U.S.C. 2258A) requires a photo
  host to report child abuse images it learns of from the first upload,
  so revisit before real users arrive.

## 8. Voice calls before real users (2026-12-10)

Calls are built as a peer-to-peer test, off unless `CALLS=on` (F136).
Before turning them on for real users:

1. **A TURN relay** (coturn), listed in `CALL_ICE_SERVERS`, and the page
   set to relay-only (`iceTransportPolicy: 'relay'`). Peer to peer shows
   each side the other's IP address, so rough location. On Indian mobile
   networks (CGNAT, often symmetric) many direct calls also fail without
   one; Jio-to-Jio over IPv6 usually works.
2. **Count first:** the server logs `voice call result=connected|failed`
   for each call; read the share that connects directly.
3. Done on 2026-12-10: call steps have their own rate limit, and rings
   a small one (docs/perf/calls-2026-12-10.md).
4. **The law in each launch country** for internet calling (India: the
   2023 Telecommunications Act rules are still being written).

## 9. Open list after the calls, notes and SEO work (2026-12-11)

### Ready to build, nothing needed from the owner

1. **One bad command must not stop the server.** Done on 2026-12-15
   (F187): a crash in a command closes only that connection. If it left
   a lock held, the server still stops, so it restarts and never
   freezes.
2. **Looser rate limits.** Suggested: messages 30 a minute, bursts of 5
   in 5 seconds, uploads 20 per 10 minutes, reports 10 per 10 minutes,
   sign-ups 20 and sign-ins 30 per network per 10 minutes. The owner has
   not said yes or no.
3. **The load test should retry the way the app does.** Then run the
   14,000 and 16,000 results again, because they depend on it
   (perf/google-search-designs.md, item 2).
   Under overload it also swells to 3.7 GB and was killed for memory in
   seven of twelve runs on 2026-12-14
   (perf/os-concepts-2026-12-12.md, "io_uring under overload").
4. **Measure join time** (p50 and p99), and export the sender's lag and
   the count of refused joins (perf/google-search-designs.md, item 4).
5. **A restart brings everyone back at once.** Test it; think about a
   "restarting" message and a cap on new connections per second
   (perf/google-search-designs.md, item 3).
6. **`/faces`** canonical link and description. Done on 2026-12-15 (F188).
7. **A closing animation for notes.** Done on 2026-12-15 (NOTE-2 to
   NOTE-4): a note shrinks back into the bar in 0.2 s.
8. **Trim the `css-perf` skill** (552 lines) to the size of the others.
9. **SPEC.md section 7** still lists four landing pages; there are six.

### Needs the owner first

1. **Domain and brand name.** The biggest SEO choice still open: a search
   for "Drift chat" shows another company's product
   ([marketing/seo-leak-2026-12.md](marketing/seo-leak-2026-12.md)).
   See also section 2.
2. **Who runs Drift, a contact address and the jurisdiction**, for
   `/about`, `/safety` and the legal pages (section 4).
3. **A TURN relay for calls** on mobile data. It needs an account with a
   provider or a small server (section 8).
4. **Mockups to approve before building:** the share image for link
   previews (1200 by 630), one plain line under the home headline with
   the search phrase, and typing, reactions, reply and unsend
   (`docs/design/tonight/messages.html`).
5. **On Render:** check that `CALLS=on` and `PUBLIC_URL` are set.
6. **Test on a real iPhone:** call Firefox from Safari and see if the
   first call connects.
7. **"Real moderators read reports"** is on three landing pages. It must
   be true at launch, or the line changes to "Reports are read by a
   person".
8. **A wider pass on UI wording.** Show a before and after list first.
9. **Delete the `drift-pixel` branch**, or keep it.

## 10. Performance, found on 2026-12-12

1. One sender for each core. Today a second core adds only 57% (28,000
   people to 44,000) because one sender thread does 82% of the work.
   See docs/perf/os-concepts-2026-12-12.md, "One, two and four cores".
2. A bigger test machine (or a second one for the load generator): the
   7-core one cannot test a 4-core server.
3. Send a busy frame as one JSON array: 14 to 42% less time to read it
   in the browser (docs/perf/protobuf-2026-12-12.md).
4. Done 2026-12-18: GIFs, voice notes and an owner's own photos leave
   through `sendfile` (docs/perf/README.md, "Zero copy, asked again").
   Left to do: run `BenchmarkServeUnmarkedFile` on Linux.

## 11. Font note (owner, 2026-12-12; noted only, not being worked on)

The owner asked whether Drift can use more than one font size and font
style on purpose, and whether the marketing pages should follow colour
theory. This is a note for a later design pass. Nothing is being built.

What is there today:

1. Two fonts: Bricolage Grotesque for the name "Drift" and headings,
   Instrument Sans for everything else. Both are served by Drift itself.
2. Sizes are picked one screen at a time. There is no single list of
   sizes that every screen draws from.
3. The app is black and white by the owner's rule. The only colours are
   the red dot in the name and the red on front page field errors.

Questions for that pass:

1. A fixed list of sizes (for example 12, 14, 16, 20, 24, 32) with a
   set weight and line height for each, and which one each kind of text
   uses: a name, a message, a time, a label, a button, a heading.
2. Whether styles other than size carry meaning: weight for names,
   italics for system lines, numbers that line up in times and counts.
3. The marketing pages and share images: whether they keep black and
   white only, or take one accent colour, chosen by colour theory (the
   60-30-10 rule, enough contrast to read, a meaning for each colour)
   and by what the positioning in `docs/marketing` says the brand should
   feel like.
4. Whether the red on the front page goes, to match the black and white
   rule everywhere else.

Show mockups before any of it is built.

- `tools/uibench` step `5 DM chat` fails: it clicks a Knock button on the Tonight list, which is now on the person's sheet. Fix `openBenchChat` (found 2026-12-18).

## Left from the wire and collector pass (2026-12-20)

Measured and written up in docs/perf/README.md ("Signal's small things,
garbage collection, and smaller frames"). None of these is started.

- **Staff desk answers carry fields nothing reads.** A search of
  `web/desk` found these unread; check each again before removing it:
  `capacity.online`, `people.guests_7d` and `page_errors[].last` in the
  overview; `reporter_id`, `status`, `handled_by`, `handled_at` in
  reports, and `id`, `room_id`, `sender_id`, `media_id`, `view_once` in
  their evidence messages, `id` and `owner_id` in the evidence image,
  `id`, `kind`, `country` in the evidence user; `slug` and `place` in
  rooms; `created_at` in words; `reasons[].event` in karma;
  `banned_user_id` in evasion; and most of the card in the staff list.
  Staff only, so the bytes do not matter; it is tidiness.
- **`thumb_url` in an image** repeats the ticket in `url` (about 108 of
  270 bytes on a GIF line). Before removing it: check that the server
  itself refuses a thumbnail of a view-once photo, and make the page
  read kept chats that still have the old shape.
- **Private messages as an array**: done another way. Every frame is
  protobuf since 2026-12-20, so a private message is small too.
- **Hello carries each open chat's card twice** (`doors[].peer` and
  `doors[].card`, both whole objects), and for that one use every
  client encodes its card twice at each change
  (`internal/chat/client.go`, `c.card` and `c.compact`). Send the short
  card and read only the photo from `peer`.
- **`location` on a card** is set only by test bots and costs most
  cards a 3-byte placeholder. Removing it removes the feature; the
  owner decides.
- **GIF search results** carry `width` and `height` that the page does
  not use. Use them to reserve each tile's space (less layout shift),
  or remove them.
- **The register answer** is a whole profile that the page throws away
  (it signs in straight after). Small, once per account.
- **The load test always reports 100 lost lines** (one for each of its
  100 talkers, in every run since at least 2026-12-14). With a small
  crowd that alone is over 1% and the run says FAIL. Find out whether
  it is the last line before the test stops or a line the server
  refuses.
- **Old fallbacks**: the page (`web/session/frames.js`) and the
  simulator still read `people` or `online` from `hello`, which no
  server has sent since the people frame.
- **Run the new benchmarks on Linux**: `BrotliWindow`, `ParseRanges`,
  `PresenceFrame`, `HistoryFrame`.

## Left from the protobuf change (2026-12-20)

Every socket frame is protobuf now (docs/design/protobuf-frames.md,
results in docs/perf/README.md, "Protobuf on the socket").

- **Prove 32,000 people again on Linux.** The change was measured on a
  Mac with 3,000 people. The 32,000 figure
  (docs/perf/README.md) was taken with JSON frames on a Linux box and
  has not been run again.
- **Firefox and Safari still read a frame slower than JSON** (1.4 and
  2.3 times for a room line), after the reader was rewritten as one
  function for each message. Chrome is level. It is under half a
  microsecond a line, and the whole page measures the same as before in
  Chrome. Not measured: the whole page in Firefox and Safari
  (`tools/uibench` drives Chromium only).
- **Deploy note.** Tabs open during the deploy get "Drift was updated.
  Reload this page to keep chatting." and must reload. Nothing else
  breaks, but pick a quiet hour.
- **Bots written by others.** Anything outside this repo that talks to
  the socket in JSON stops working. `internal/botclient` is the Go
  client; `proto/drift.proto` is the schema for any other language.
