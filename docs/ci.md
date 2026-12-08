# Continuous integration

Every push to `main` and every pull request runs `.github/workflows/ci.yml`
on GitHub Actions. It runs the same checks as before a commit by hand:

| Job | What it runs |
|---|---|
| Go | `gofmt`, `go vet ./...`, golangci-lint (v2.15.0), `go test -race ./...`, then every benchmark once (`go test -run '^$' -bench . -benchtime 1x ./...`) |
| JavaScript | ESLint on `web/` and `tools/` (`tools/lint`), the unit tests in `tools/e2e/unit` |
| Browser suite | `.github/workflows/e2e.yml`: builds the server from the commit, then all of `tools/e2e` in headless Chromium |

Until 2026-12-08 the Go job ran plain `go test`. Two problems passed it
that way: a test that failed about one run in 20 with the race detector
(F50 in docs/test-plan.md), and a benchmark that no longer ran (note 48
in docs/review-notes.md). `make test` on a laptop always used the race
detector; now GitHub does too. The benchmarks run once each only to prove
they still work: shared machines are too uneven to time them.

The browser suite needs nothing secret. It makes a fresh `JWT_SECRET` each
run, and its server creates its own admin (`tools/e2e/lib/server.mjs`). It
downloads the face detector with `make mediapipe`, which checks its SHA-256.
The server log and the coverage table are kept 7 days as an artifact of
the run, so a failure can be read. Saving them never fails the run: on
2026-12-08 the upload timed out after the suite passed, the run was marked
failed, and Render did not deploy the commit until the job was run again
(`continue-on-error` on that step in `.github/workflows/e2e.yml`).

A newer push to the same branch cancels the older run.

## Every night

`.github/workflows/nightly.yml` runs at 03:17 UTC. Start it by hand from
the Actions tab: Nightly, Run workflow.

| Job | What it runs |
|---|---|
| Go tests, many runs | `scripts/ci.sh repeat`: every Go test 10 times, in random order, with the race detector |
| Browser suite, runs 1 to 3 | the whole browser suite three times at once, on three machines |

Why: a test that fails one run in twenty passes almost every push. F50
was one; finding it took 600 runs by hand. A night of many runs finds
such a test without anyone looking. GitHub emails the owner when a
nightly run fails.

The first nightly run, started by hand on 2026-12-08, found two (both
fixed, F78 and F79 in docs/test-plan.md): a Go test that assumed the
sender could not run in the middle of its burst, and a real bug in the
@ list, below. The second run, on those fixes, hit a third real bug, in
the Rooms sheet (F83, below; it was already written down as review note
52). Its ten Go runs with the race detector all passed.

To replay a Go failure in the same order: the log of the failed package
shows `-test.shuffle <seed>`. Run
`go test -race -shuffle=<seed> -count=10 ./internal/<package>/`.

## The cross-browser check, by hand

`.github/workflows/inp.yml` (Actions tab, "Cross-browser INP", Run
workflow) measures taps and typing in Chromium, Firefox and WebKit
(`tools/uibench/inp.mjs`) and puts the table in the run summary. It does
not pass or fail: shared runners vary, so compare runs with each other.

## Running the same checks here

`scripts/ci.sh` holds every command, and the GitHub workflows call it, so
they always run the same checks:

| Command | Runs | Time on a laptop |
|---|---|---|
| `make ci` | everything a push runs, browser suite included | about 10 minutes |
| `make ci-quick` | Go and JavaScript checks, without the race detector or the benchmarks | about a minute |
| `make hooks` | turns on a pre-push hook that runs `ci-quick` before every `git push` (skip once: `git push --no-verify`; turn off: `git config --unset core.hooksPath`) | |
| `scripts/ci.sh repeat` | the nightly Go run (`REPEAT_COUNT=20` for more runs) | 10 times one run; one run takes about a minute and a half |

The browser suite needs no `.env`: the script makes a fresh `JWT_SECRET`
when none is set. It installs the Node packages and the face detector the
first time.

Proved on 2026-12-06: a copy of the repo with no `.env` and no database
passed all 84 browser tests with only a generated `JWT_SECRET`. That run
found two things now fixed: the server could not create its database
folder on a first start, and one failing test could end the whole run.

## When a browser test fails now and then

A failure prints the last lines of Playwright's call log under the error
(`tools/e2e/run.mjs`, `failureText`), which say why an action waited:
covered by something, not stable, or gone from the page. Under that, one
line for each person in the test says how many sockets their page
opened, how many hellos it got and what had focus (`pageNote`). More
than one hello means a reconnect, which draws the room again.

To catch a rare one, run its file several times at once (load makes
races show), for example four `node tools/e2e/run.mjs --only '07-card'`
at a time. Give each its own `DATABASE_PATH` and `MEDIA_STORAGE_PATH`, so
they do not share the dev database. Busy cores help too (`yes >
/dev/null` once per spare core): F79 failed 5 times in 40 runs that way.

Two causes found this way on 2026-12-07, both real bugs, not test bugs:

- **A late `focus()`.** Sheets focused their first box in a `setTimeout`.
  On a busy device the timer ran after the next box was tapped, and the
  password went into the email box ("a valid email is required"). Chrome
  runs input before timers when it is busy. Now the first box has
  `autofocus`, which `showModal()` focuses at once. Test ACCOUNT-9 holds
  timers back to show it.
- **A pane built again closes what was open in it.** The Tonight pane is
  rebuilt when someone arrives in an empty section, the last one leaves a
  section, or the socket reconnects. The "who can knock" choices were open
  inside it and came back closed, so a tap missed. Open state now lives
  outside the pane. Test REACH-8 forces a rebuild with a reconnect.

Three found on GitHub on 2026-12-08. The first was a test bug:

- **Reading a card in two steps.** Any change to a person draws their
  card on Tonight again, as a new node. Playwright's `locator.evaluate`
  finds the node in one call and reads it in a second. A redraw between
  the two leaves it reading the old node, and a node no longer in the page
  has no style at all: its picture reads as `''`. The closeness test took
  that for "a photo showed before getting closer" and failed on GitHub's
  slower machines (commit 21b2d40). It now finds and reads the card in one
  step inside the page (`backgroundOf` in
  `tools/e2e/tests/04-closeness.mjs`). Read anything a redraw can replace
  that way.

The second, from the first nightly run, was a real bug:

- **A close left over from a tap away.** Leaving the message box closes
  the @ list 100 ms later. The test tapped the Lounge tab, came straight
  back and typed "@bo" within those 100 ms, and the old close shut the
  new list. A person tapping away and back lost the list the same way,
  and Enter then sent the line instead of picking the name. Now focus
  coming back cancels the close (F79). A probe that recorded every change
  to the list's hidden flag, with the code that made it, showed the cause:
  the close came from the timer every time, with no reconnect and no
  focus change.

The third, from the second nightly run, was a real bug too:

- **A sheet drawn once.** The Rooms sheet drew its rows and their "N
  new" counts once, when it opened. The test opened it just after the
  other person sent a line. On a busy machine the line came a moment
  after the sheet was drawn, and the count never showed. A person with
  the sheet open saw the same thing. Now a line updates its row's count
  while the sheet is open, and the sheet draws itself again when rooms
  open or close, when places or tags change, and after a reconnect (F83).
  The failure's page note ruled out a reconnect: one socket and one hello
  on each page. The rooms test now opens the sheet first and sends the
  line after, so it fails every time on the old code instead of now and
  then. The same failure had shown once in a full local run on
  2026-12-07 and was written down as review note 52, but it stayed open
  until the nightly run hit it again. A failure that comes and goes is
  worth fixing the day it shows.

## Deploying

Render builds the app from GitHub. With Auto-Deploy set to "After CI
Checks Pass" (docs/deploy-render.md; `autoDeployTrigger: checksPass` in
`render.yaml`), it deploys a commit only once every check above has passed
on it. A push whose tests fail never goes live.

For your own server (docs/deploy.md) there is no deploy job yet. When
there is one, add a job that runs after these three pass on `main` and
calls `deploy/update.sh` on the server over SSH, with the key as a
repository secret.
