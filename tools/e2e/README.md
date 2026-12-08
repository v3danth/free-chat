# e2e: press every button, check every screen

This suite drives real browsers through Drift, against a real server and
the real database. It walks the state machines in
[docs/test-plan.md](../../docs/test-plan.md). Each test names the moves
(ids like `REPORT-6`) it walks. At the end the runner prints every move
in the plan as passed, failed or not covered, with the reason.

## Run it

You need Go and Node 26. A `.env` is optional: without one, set
`JWT_SECRET` (32+ characters) and the server makes its own database.
Install the pinned Playwright and its headless Chromium:

```sh
npm ci --prefix tools/e2e
node tools/e2e/node_modules/playwright-core/cli.js install --only-shell chromium
node tools/e2e/run.mjs
```

CI runs the same (docs/ci.md). `make ci` and `scripts/ci.sh e2e` run the
suite with a fresh `JWT_SECRET` when none is set, so they need no `.env`.

The runner:

1. builds the server (`go build -o $TMPDIR/drift-e2e-server ./cmd/server`);
2. starts it on a free port, from the repo folder, so it reads `.env` and
   uses the dev database;
3. runs every test in `tests/`, in file order;
4. stops the server and prints the coverage table.

It never touches a server you already run. It sets these on top of
`.env`:

| Setting | Why |
| --- | --- |
| `SERVER_PORT` | a free port |
| `BEHIND_PROXY=true` | each test person comes from its own made-up address (`X-Forwarded-For: 10.x.y.7`), so sign-up limits do not get in the way. Private addresses are never checked for VPNs |
| `METRICS_ADDR=`, `PPROF_ADDR=` | so a dev server already on those ports keeps them |
| `LETTER_DELAY=60` | the shortest the server allows, so a letter arrives during the run |
| `REJOIN_GRACE=4` | a chat with someone who left ends in 4 seconds, not 10 minutes, so the leave tests do not time out. The name of someone whose connection dropped is held for the same 4 seconds, so a test that signs up with that name waits that long first |
| `NAME_HOLD_AFTER=1` | a visit must last 1 second, not a minute, before a drop holds the name. The name tests wait for that second first (`stayForNameHold`), so a test that Leave or a kick frees the name has a held name to free |
| `EXTRA_EMAIL_DOMAINS=e2e.example.test` | new accounts must use a mainstream email (Gmail, Outlook and the like). This lets test accounts use `@e2e.example.test` |
| `CALM_SIGNUPS=100000` | the suite's own burst of sign-ups is not a surge, so the proof of work does not get harder |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `ADMIN_NAME` | the server makes a fresh admin for this run (`SUITE_ADMIN` in `lib/server.mjs`), so the staff tests run against the real server. A new email each run: a run that stops half way never leaves the next one an admin whose two-step secret nobody knows |
| `STAFF_TWO_STEP=true` | staff must turn on authenticator codes, as on a real server, even if `.env` turns this off. `tests/13-staff.mjs` turns them on and signs in with codes from `lib/totp.mjs` |
| `DELETED_ACCOUNT_DAYS=365` | the delete words name the days left to bring an account back, so the delete test can check them (ACCOUNT-12; the words at 0 are checked in `unit/words.test.mjs`). 365 is the longest the server allows: this server's janitor shares the dev database, and erases only accounts deleted over a year ago |

Options:

- `--bin PATH` builds the server there. `--no-build` uses the one already there.
- `--only TEXT` runs the tests whose name or file has TEXT.
- `--headed` shows the browser.
- `--log PATH` is where the server's log goes (default `$TMPDIR/drift-e2e-server.log`).
- `--out FILE` also writes the results and the coverage table to FILE.

A full run takes about 3 minutes. The letters test waits up to two
minutes for its letter (the server checks for due letters once a minute),
so it runs beside the tests after it.

## What a test does

A test makes people, walks a machine, and checks the page (the DOM, never
screenshots) after each move. It also tries some moves that must be
refused, and checks they are.

```js
test('report: a room message', ['REPORT-1', 'REPORT-5'], async (t) => {
  const a = await t.person({ label: 'Uma' });   // a guest, in the room
  const b = await t.person({ label: 'Vic' });
  ...
});
```

- `t.person({ label, kind, phone, card })` is one test user in their own
  browser context, with their own address and storage. `kind` is
  `visitor` (no card yet), `guest` or `member`. Guests and members are
  made through the real API (with the real proof of work), then the page
  opens with their saved login. `phone: true` uses a 375 x 812 screen.
- `t.bot(label)` is a guest with a socket and no browser: a cheap other
  person to knock, or to be knocked on. `close()` makes them leave, and
  `rejoin()` brings them back with the same login.
- Any console error or page error fails the test. A refused state machine
  move logs one, so it fails the test too. A test that causes a failed
  request on purpose (a 409, a 500) says so with `p.expectHttpError(path)`.

Room lines carry a code for the run (`said('text')`), because the room
keeps its last lines when the server restarts.

## Fakes, and where they are used

The suite uses the real server everywhere it can. Staff are real too: the
suite's server makes a fresh admin on every run (see the settings above),
and `tests/13-staff.mjs` signs in as that admin, with two-step codes from
`lib/totp.mjs`.

Two kinds of fake are marked in the coverage table:

- **fake server**: `lib/fake-desk.mjs` answers `/me`, the socket's hello
  and every `/admin/*` call with data in the Go handlers' shapes. A test
  can be a moderator or an admin, and finds reports, words and log rows
  already there. Only `tests/10-desk.mjs` (the control panel) and
  `tests/11-rooms.mjs` (rooms that admins open, rename and close) still
  use it. Both were written before the suite made its own admin.
- **fake frame**: a few frames come only after a staff action (kick,
  report actioned). The test hands that frame to the page's live socket.

Some tests also make the real server's answer fail on purpose
(`page.route`) to reach error states: a 500, no network, a slow answer.

## Unit tests

`unit/` holds JavaScript unit tests for the web app's pure code (the
words, forms, keys, who is in each room and so on), plus a few checks
on the files in `web/`. They need no browser and no server:

```sh
node --test tools/e2e/unit/
```

`make ci` and `make ci-quick` run them, and so does CI.

## Known bugs

A test marked with `{ bug: 'ID' }` checks the right behaviour and is
expected to fail until that bug is fixed. It does not fail the run.

None right now. Add a row here when a test is marked.

| Bug | What | Repro |
| --- | --- | --- |

Fixed while building this suite (each has a test that failed first):

- The proof of work showed "Failed to fetch" when the challenge could not
  be fetched (`web/session/pow.js`).
- A message typed while the socket was down was cleared but never sent
  (`web/core/socket.js`, `web/ui/controls.js`, `web/room/letters.js`).
- A reconnect wiped the half-typed room line (`web/room/shell.js`).
- A kept chat did not offer "Knock again" when the other person came back
  (`web/session/frames.js`).
- A staff member's desk tab never stepped aside for a second tab, so two
  tabs took the one socket in turn (`web/app.js`, `web/core/state.js`).
- No way to unblock (F4): my card now lists blocked people, with Unblock
  and Undo (`web/ui/blocks.js`).
- Nothing said "offline" when the server stayed down (F7): an offline bar
  with Try now (`web/core/socket.js`, `web/session/offline.js`, `web/core/state.js`).
- No Try again for a saved login after a network error at boot (F8)
  (`web/app.js`, `web/session/enter.js`).
- A refused letter was lost (F9): the sheet now waits for the answer
  (`web/room/letters.js`, `web/core/socket.js`, `web/ui/controls.js`).
- A failed setting save kept showing the new choice (F10) (`web/ui/me.js`).
- "Answer newest" opened the older of two knocks in one second (F18)
  (`web/room/knocks.js`).

## Adding a test

1. Find the moves in docs/test-plan.md. If the screen has no table, add
   one there first.
2. Add the test to the file in `tests/` for that screen, naming the ids.
3. If a move cannot be tested yet, say why in `lib/uncovered.mjs`.
