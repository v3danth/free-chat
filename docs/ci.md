# Continuous integration

Every push to `main` and every pull request runs `.github/workflows/ci.yml`
on GitHub Actions. It runs the same checks as before a commit by hand:

| Job | What it runs |
|---|---|
| Go | `gofmt`, `go vet ./...`, golangci-lint (v2.15.0), `go test ./...` |
| JavaScript | ESLint on `web/` and `tools/` (`tools/lint`), the unit tests in `tools/e2e/unit` |
| Browser suite | builds the server from the commit, then all of `tools/e2e` in headless Chromium |

The browser suite needs nothing secret. It makes a fresh `JWT_SECRET` each
run, and its server creates its own admin (`tools/e2e/lib/server.mjs`). It
downloads the face detector with `make mediapipe`, which checks its SHA-256.
The server log and the coverage table are kept 7 days as an artifact of
the run, so a failure can be read.

A newer push to the same branch cancels the older run.

## The cross-browser check, by hand

`.github/workflows/inp.yml` (Actions tab, "Cross-browser INP", Run
workflow) measures taps and typing in Chromium, Firefox and WebKit
(`tools/uibench/inp.mjs`) and puts the table in the run summary. It does
not pass or fail: shared runners vary, so compare runs with each other.

## Running the same checks here

`scripts/ci.sh` holds every command, and the GitHub workflow calls it, so
the two always run the same checks:

| Command | Runs | Time |
|---|---|---|
| `make ci` | everything, browser suite included | about 5 minutes |
| `make ci-quick` | Go and JavaScript checks, no browser suite | about a minute |
| `make hooks` | turns on a pre-push hook that runs `ci-quick` before every `git push` (skip once: `git push --no-verify`; turn off: `git config --unset core.hooksPath`) | |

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
covered by something, not stable, or gone from the page. To catch a rare
one, run its file several times at once (load makes races show), for
example four `node tools/e2e/run.mjs --only '07-card'` at a time.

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

## Deploying

There is no deploy job yet: there is no server to deploy to. When there is,
add a job that runs after these three pass on `main` and calls
`deploy/update.sh` on the server over SSH, with the key as a repository
secret.
