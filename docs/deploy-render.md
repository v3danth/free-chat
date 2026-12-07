# Deploying on Render

The main guide (docs/deploy.md) is for your own server. This page is the
shorter path on Render. `render.yaml` in the repo is the same setup as a
blueprint (Render dashboard: New, Blueprint).

## Build and start

| Setting | Value |
|---|---|
| Build Command | `make mediapipe geoip && CGO_ENABLED=1 go build -tags netgo -ldflags '-s -w' -o app ./cmd/server` |
| Start Command | `./app` |
| Health Check Path | `/healthz` |

- `./cmd/server` is needed: there is no Go code at the repo root.
- `CGO_ENABLED=1`: the SQLite driver is C; without cgo it does not build.
- `-tags netgo` uses Go's own DNS resolver; `-s -w` makes the binary
  smaller. Both are fine.
- `make mediapipe` downloads the face detector for photo blur and checks
  its SHA-256. Without it, blur says it cannot run.
- `make geoip` downloads the free DB-IP country database for flags, into
  `./data/`. Leave `GEOIP_DB_PATH` at its default (`./data/dbip-country-lite.mmdb`)
  or unset. If the file is missing the server now starts with flags off
  (first seen on Render: it stopped with "open geoip database").
- The server reads `./web` at start, so run it from the repo root (Render's
  default).

## Settings (Environment tab)

| Key | Value |
|---|---|
| `PORT`, `SERVER_PORT` | `10000` (Render sends traffic to PORT; Drift reads SERVER_PORT) |
| `JWT_SECRET` | 32+ random characters (`openssl rand -hex 32`). Changing it signs everyone out and resets staff two-step |
| `BUNDLE_WEB` | `true` |
| `BEHIND_PROXY` | `true` |
| `TRUSTED_PROXIES` | `10.0.0.0/8`: Render's proxy network, so each visitor's own address is used for limits and bans. Check the first sign-ups in the logs show different hashed addresses |
| `PUBLIC_URL` | `https://<your service>.onrender.com` or your domain |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | the first admin; turn on two-step at the first sign-in |
| `DATABASE_PATH` | `/var/data/drift.db` (on the disk) |
| `MEDIA_STORAGE_PATH` | `/var/data/uploads` |
| `ANONYMIZER_DIR` | `/var/data/anonymizer` |

## Free plan settings (0.1 CPU, 512 MB)

`deploy/render-free.env` has every setting for the free plan. In the
Environment tab use "Add from .env", paste it, then fill three things:
`JWT_SECRET` (the placeholder is too short on purpose, so the server will
not start with it), `PUBLIC_URL`, and `ADMIN_EMAIL` with `ADMIN_PASSWORD`.

Why the values differ from a big server:

| Setting | Free plan | Why |
|---|---|---|
| `GOMAXPROCS` | `1` | A tenth of a CPU: more Go threads only take turns on it |
| `GC_PERCENT` | `200` | CPU is the scarce part: fewer collections |
| `MEMORY_LIMIT_MB` | `350` | 70% of 512 MB; the rest is for SQLite, sockets and the kernel. Drift reads the box's memory by itself too, but this does not depend on that working |
| Photo decodes | half of the limit (175 MB) | Set from `MEMORY_LIMIT_MB` (FitDecodes). The old fixed 384 MB was sized for a 2 GB server. One big photo at a time; phones shrink photos to 1280 px before sending, so most are small |
| Decodes at once | one per Go thread | Counted from GOMAXPROCS, not NumCPU: a container with a CPU limit can still see all of the host's cores |
| `DATABASE_CONNS` | `2` | Each connection may cache up to 64 MB of the database |
| `CAPACITY_USERS` | `500` | One core held 8,900 people; a tenth of one, with room to spare |
| `STAGING` | `true` | The free copy is wiped often: keep it out of search results (noindex). Set it to false on the real site |

Measured on a laptop with these settings: start-up takes 0.37 s of CPU
(0.27 s of it building the web bundle), so about 4 s on a tenth of a CPU.
Render's own wake-up from sleep takes longer than that.

Paid Starter (0.5 CPU, 512 MB, `render.yaml`) uses the same memory
settings, with `CAPACITY_USERS` 2,500: at about 90 KB a person, memory ends
first, near 3,900 people.

## The plan matters

- **Free plan: no disk.** The database, accounts and photos are wiped on
  every deploy and every restart, and a wake from sleep is a restart. The
  admin is made again from `ADMIN_EMAIL` each time, but staff two-step
  must be set up again too (its secret was in the wiped database). Good
  for a look, not for people.
- **Free plan sleeps** after about 15 idle minutes: every open chat ends,
  and the next visitor waits for it to wake.
- **A paid plan with a Disk** (mounted at `/var/data`) keeps the data. With
  a disk Render runs one instance and stops the old one before starting
  the new one, so a deploy ends live chats for a few seconds; people
  reconnect by themselves. That is how Drift works anyway (chats live in
  memory).
- One instance only: SQLite and the live chat hub are in one process.

## What Render does not have

- **ffmpeg:** voice notes are stored as recorded instead of re-encoded
  (the log says so). They still play.
- **City rooms:** the city database is about 125 MB (`make geoip-city`);
  add it to the build and set `GEOIP_CITY_PATH` if you want city rooms.
- **Backups:** Render snapshots disks daily. For every-second copies, run
  Litestream (docs/deploy.md, section 6a) as a separate worker with the
  same disk, or move to your own server.

Not yet tried on Render: written from Render's settings and Drift's own
needs. After the first deploy check the log for "server running", the
health check, a sign-up, and a WebSocket chat between two browsers.
