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

## The plan matters

- **Free plan: no disk.** The database, accounts and photos are wiped on
  every deploy and every restart. Good for a look, not for people.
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
