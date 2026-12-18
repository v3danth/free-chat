# Drift

Drift is a web chat for talking to strangers. You make a card, and the app
opens on Tonight: the people online, your city first. The Lounge tab is the
public room (words, and mild GIFs from the GIF search), and the Chats tab holds your private chats. To start
a private chat with someone, you knock on them. Guests do not need to sign
up or give an email. If a guest stops visiting, their card is deleted 7 days
after the last visit (set by `DATA_RETENTION`). Every name gets its own
face: an animal mask over both eyes, in the colour of the person's gender,
with a second colour picked from the name.

It uses Go, SQLite and WebSockets. The frontend is plain HTML and JavaScript.
It has no build step. You edit a file in `web/` and reload the page.

On a live site, the server joins `web/app.js` and all the files it imports
into one small file when it starts. This makes the first visit faster. The
file's name changes when its contents change, so browsers keep it and do
not download it again on the next visit. It
is on when `PUBLIC_URL` is set, and you can turn it on or off with
`BUNDLE_WEB=true` or `false`. If you change a file, the server builds it
again within a second. If the code has an error, the server will not start.

## Run it locally

You need Go 1.27.4 or newer with a C compiler (SQLite is built in through
cgo; on a Mac, the Xcode command line tools) and curl. There is no database
server: the app keeps everything in one SQLite file, `data/drift.db`, and
makes it on first start.

```sh
cp .env.example .env      # then fill in JWT_SECRET
make geoip                # optional: country flags
make mediapipe            # optional: photo blur in the browser (about 19 MB)
make start                # http://localhost:8080
```

`make start` first checks the settings and the port. Then it builds and
runs the server. `make db-reset` deletes the database file, and `make
db-shell` opens it in the sqlite3 shell. `make help` lists every command.

To create the admin account at startup, set `ADMIN_EMAIL` and
`ADMIN_PASSWORD` in `.env`. Sign in with them on the "Sign in" tab. Staff
tools stay locked until you turn on two-step sign-in (`STAFF_TWO_STEP`, on
by default): open Me, then Two-step sign-in, add Drift to an authenticator
app and type the 6-digit code it shows. Then sign in again with your
password and a code, and open the control panel. Members create their own
accounts. Only the admin can add moderators, in the control panel.

## Pages

| Path | What it is |
|---|---|
| `/` | Guest card, member sign-up and sign-in, the three tabs (Tonight, Lounge, Chats), control panel |
| `/faces` | Type a name, pick a gender, and see the face you get |
| `/chat-with-strangers`, `/anonymous-chat`, `/talk-to-strangers`, `/random-chat` | Landing pages for what people search for |
| `/terms`, `/privacy` | The terms of use and the privacy policy |
| `/healthz` | The health check: `ok` while the server and its database answer |

## Docs

Start here:

- [SPEC.md](SPEC.md): the HTTP and WebSocket API.
- [docs/requirements.md](docs/requirements.md): every feature, whether it
  is built, and the owner's decisions.
- [internal/database/schema.sql](internal/database/schema.sql): the whole
  database (every table) in one file.
- [docs/codemap/INDEX.md](docs/codemap/INDEX.md): a map of every function:
  where it is, what it calls and what calls it.

Testing and running it:

- [docs/test-plan.md](docs/test-plan.md): every screen and move the tests
  walk, and every bug found.
- [tools/e2e/README.md](tools/e2e/README.md): how to run the browser suite.
- [docs/ci.md](docs/ci.md): the checks GitHub runs on every push, and the
  nightly runs.
- [docs/deploy.md](docs/deploy.md): putting Drift on a server, with HTTPS,
  backups and updates.
- [docs/deploy-render.md](docs/deploy-render.md): the shorter way, on
  Render.
- [docs/production-readiness.md](docs/production-readiness.md): what is
  still missing before a public launch.
- [docs/perf/README.md](docs/perf/README.md): performance measurements,
  and the ideas we tried and dropped.
- [docs/playbook.md](docs/playbook.md): the order of work: model the
  behaviour, simulate users, measure, then change one thing.

Design and features:

- [docs/design/](docs/design/README.md): the design work.
  [docs/design/tonight/](docs/design/tonight/README.md) is the design the
  app uses now.
- [docs/chat-states.md](docs/chat-states.md): the state machines in the
  browser: screen, connection, private chat, the reveal ladder and the
  view-once photo.
- [docs/private-images.md](docs/private-images.md): private photos: no
  public link, view once, the viewer's name on every copy, and face blur.
- [docs/account-deletion.md](docs/account-deletion.md): what Delete my
  account does, and why the account can come back.
- [docs/room-people.md](docs/room-people.md): who is in each room, for the
  @ list.
- [docs/room-calls.md](docs/room-calls.md): calling the whole room with
  @any and @all.
- [docs/tonight-server.md](docs/tonight-server.md): the server changes for
  the Tonight design.
- [docs/signup-defenses.md](docs/signup-defenses.md): what stops bot
  sign-ups.
- [docs/tor-tunnel-test.md](docs/tor-tunnel-test.md): a test that shows Tor
  through a Cloudflare tunnel is blocked.
- [docs/review-notes.md](docs/review-notes.md): review notes: what is
  wrong, why it matters and the fix, and which ones are done.

Growth:

- [docs/go-to-market.md](docs/go-to-market.md): market research,
  competitors, the search (SEO) plan with the brand and domain choice, and
  the law in each market.
- [docs/marketing/](docs/marketing/README.md): the marketing plan, women
  first: Instagram, Snapchat, games, influencers, adult networks, search.

## Code layout

`cmd/server` starts the server and connects all the parts. The parts live
under `internal/`:

| Package | Job |
|---|---|
| `auth` | Guest sign-up, member login, JWT sessions, role checks |
| `twostep` | Two-step sign-in for staff: a 6-digit code from an authenticator app |
| `pow`, `anonymizer`, `device` | Keeping bots and banned people out: proof of work at sign-up, the VPN, proxy and Tor block, and device bans |
| `switches` | Attack switches: staff pause new accounts, guest cards or uploads in one tap |
| `user` | Profiles, cards and checking their fields |
| `chat` | The live hub: rooms, who is online, private chats (knock and door) |
| `rooms` | The list of public rooms: the main room, the rooms admins open, and the country, city and tag rooms that open by themselves |
| `message` | Message model, storage, and the writer that saves messages in groups |
| `letters` | Slow mail between members: a letter arrives hours later |
| `media` | Image uploads: re-encode them and remove hidden data (metadata) |
| `mediaticket` | The signed ticket a person needs to open an image, since no image has a public link |
| `gifs` | GIF search; a chosen GIF is stored like any other upload |
| `moderation` | Reports, bans, mutes, banned words, audit log |
| `karma` | The trust score: what people do raises or lowers it |
| `admin` | Control panel numbers and staff accounts |
| `capacity`, `clienterrors`, `uievents` | Counts for alerts and the control panel: how close the server is to full, errors in browsers, and which buttons people tap (no names) |
| `avatar` | Faces made from a name (the masks the app shows, and the older pixel faces), and their endpoints |
| `busy` | Learns the busiest hours of each city and country |
| `site` | Public pages: landing pages, terms, privacy policy, robots.txt and the sitemap |
| `filter`, `text` | The live banned-word filter |
| `block`, `ratelimit`, `geo`, `janitor` | Blocks, rate limits, country lookup, deleting old data |
| `static` | Serves the files in `web/`, joined into one file on a live site |
| `dictcomp` | After an update, sends that joined file as only the change from the copy the browser already has |
| `fanout` | Writes messages to thousands of sockets from one goroutine |
| `botclient` | The API client that the simulator and the load tester use to act like people |
| `apperr`, `httpx`, `config`, `database`, `id`, `mac`, `mediapath` | Shared code used by the other packages |

The code checks every input at the point where it comes in. The `Parse...`
functions turn raw input into values that are known to be valid. The code
inside works only with those values. Views decide what data goes out.

## Tests

| Command | What it runs | Time on a laptop |
|---|---|---|
| `make test` | the Go tests, with the race detector | about a minute and a half |
| `make ci-quick` | Go format, vet, lint and tests; ESLint; the JavaScript unit tests | about a minute |
| `make ci` | what a push runs on GitHub: `ci-quick` with the race detector, every benchmark once, and the browser suite | about 10 minutes |
| `make hooks` | runs `make ci-quick` before every `git push` | |

- **On GitHub:** every push and pull request runs the same checks as
  `make ci` (`scripts/ci.sh`). A nightly run repeats the Go tests and the
  browser suite many times, to catch tests that fail only now and then.
  Render deploys a commit only once its checks pass. See docs/ci.md.
- **Browser suite:** `tools/e2e` presses every button in real Chromium,
  against a real server. docs/test-plan.md lists every move it walks, and
  every bug found with the test that proves it fixed. To run it alone, see
  tools/e2e/README.md.
- **Faces:** `internal/avatar/testdata/golden_v3.json` stores every face
  the app draws. If a change would draw an existing face differently, the
  test fails. `golden.json` and `golden_v2.json` do the same for the two
  older styles.
- **By hand:** `cmd/simulate` fills a local server with scripted guests, so
  you meet every chat state. With `-sneha-model` one more guest joins,
  Sneha, and a language model on your Mac writes her private replies (how
  to start the model is at the top of `cmd/simulate/main.go`). With
  `-model` a model writes what every guest says. What the models are told
  is in `cmd/simulate/prompts.yaml`, in plain English: change the words
  there and run again. Bots are for your own test server, never the live
  site; a test server can raise `SIGNUPS_PER_NETWORK` so they all get in. `cmd/loadtest` measures
  many people at once; `cmd/spambot` attacks your own server like a spammer would;
  `tools/uibench` times the web app.
