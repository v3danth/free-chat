# What Google Search's published designs teach Drift

This note compares Google's own published papers and talks with the Drift chat server.
Drift is one Go process on one box. Google Search is thousands of machines.
So most lessons do not carry over. A few do, and they are listed first.

Nothing was changed or run for this note. Every claim about Drift was checked by reading the code on 2026-12-11.

## What was read

These pages were fetched and read by the earlier research step. They were not fetched again in this review.

- The 1998 paper, "The Anatomy of a Large-Scale Hypertextual Web Search Engine":
  https://static.googleusercontent.com/media/research.google.com/en//pubs/archive/334.pdf
- Jeff Dean, WSDM 2009 keynote:
  https://static.googleusercontent.com/media/research.google.com/en//people/jeff/WSDM09-keynote.pdf
- Jeff Dean, Stanford talk, November 2010:
  https://static.googleusercontent.com/media/research.google.com/en//people/jeff/Stanford-DL-Nov-2010.pdf
- "The Tail at Scale" (Dean and Barroso):
  https://www.barroso.org/publications/TheTailAtScale.pdf and https://research.google/pubs/the-tail-at-scale/
- Percolator, the system under the Caffeine index:
  https://www.usenix.org/legacy/event/osdi10/tech/full_papers/Peng.pdf
- The Caffeine blog post: https://googleblog.blogspot.com/2010/06/our-new-search-index-caffeine.html
- "Web Search for a Planet":
  https://static.googleusercontent.com/media/research.google.com/en//archive/googlecluster-ieee.pdf
- SRE book chapters: https://sre.google/sre-book/handling-overload/ ,
  https://sre.google/sre-book/addressing-cascading-failures/ ,
  https://sre.google/sre-book/load-balancing-datacenter/
- Maglev: https://static.googleusercontent.com/media/research.google.com/en//pubs/archive/44824.pdf

## What was not available

- Google Search's source code is not public. Nothing here comes from it.
- Google Search is not written in Erlang or Elixir. The 1998 paper says most of it was C or C++, with the crawler in Python.
- The 1998 paper describes the Stanford prototype, not today's system.
- The SRE chapters and Maglev describe how Google serves traffic in general. They mention Search only in small examples. Almost every useful item for Drift comes from these, not from the Search papers.

## Worth doing (ranked)

### 1. One bad command must not stop the whole server

Google's lesson: a "query of death" can crash every machine, so they try a risky request on one machine first (Dean 2010, Tail at Scale).
On one box the same idea is: let a bad command drop one person, not everyone.

- Where: `Client.handle` in `internal/chat/client.go:248`. It serves both the reader goroutine (`readPump`, started at `internal/chat/handler.go:123`) and the epoll reader (`epollClient.Message`).
- Why: there is no `recover()` anywhere under `internal/` or `cmd/`. Commands do not run on a net/http goroutine, so net/http does not catch a panic. One panic in `Hub.run` (`internal/chat/hub.go:392`) ends the process. Everyone is dropped and memory-only chats are lost.
- What: a small wrapper around `handle` that recovers, logs once with `slog.Error` (user id, command type, stack; never the message body), counts it, and closes only that client.
- Decide first: a panic while the hub lock is held would leave the lock held for ever, which is worse than a crash. `internal/chat` has about 44 plain unlocks of `h.mu` against 28 deferred ones (read and write locks, tests left out). So either move those sections to `defer` first, or have the wrapper crash on purpose when it cannot take `h.mu` within a short time.
- Limit: the wrapper does not cover the sender, presence or writer goroutines. A panic there still stops the server.
- Also: `internal/chat/protocol_fuzz_test.go` fuzzes parsing only (`FuzzParseCommand`). Add a fuzz test that runs parsed commands through `Hub.run` on a test hub.
- How to measure: a test that sends a panicking command and checks the other clients stay connected and still get room lines. Fuzz time with no crash.

### 2. The app does not retry the way the load test assumes

Google's lesson: clients must back off, with randomness, and the server must make refusing cheap (SRE overload chapters).

- Where: `web/core/socket.js:85-97`, `internal/chat/handler.go:56-63`, `cmd/loadtest/hammer.go:192-212`.
- Why: when busy, the server answers 503 with `Retry-After` of 2 to 6 seconds, before any other work. The load test waits that time, up to 5 tries, and its comment says "as the app does". The app cannot: a browser WebSocket never shows the status or the headers. The app waits 0.25-0.75 s, then 0.5-1.5 s, 1-3 s, 2-6 s, and so on (base capped at 15 s, never gives up). Before each wait it also calls `GET /me`, which reads the user's row from the database because a refused person is not online (`auth.Resume`, `internal/auth/service.go:603`). So a refused person hits the server about four times in the first 8 seconds, each time with a refusal and a `/me`. The test models one or two, with no `/me`. The 14,000 and 16,000 "pass with retries" rows in `docs/perf/README.md` rest on the test's model. The test is also harsher in one way: it gives up after 5 tries and the app does not.
- What: (a) make `dialRetryingBusy` copy the app exactly, `/me` included, and run the trials again. (b) Then let the `/me` answer carry a "busy, wait N seconds" hint that `fetch` can read, and have `socket.js` wait the larger of its backoff and the hint. Send the hint as a header on the normal answer, not as a 503: `/me` is used elsewhere and must keep working.
- How to measure: the 14,000 and 16,000 soak with app-like retries, before and after. Compare busy waits, failed share and p99.

### 3. A restart brings everyone back at once

Google's lesson: drain before stopping, and let load ramp up slowly after a crash (SRE "lame duck").

- Where: `cmd/server/main.go:307` (`RegisterOnShutdown(hub.Close)`), `internal/chat/lifecycle.go:398`, `web/core/socket.js:70` and `:96`.
- Why: on shutdown `hub.Close` closes every socket together. A connected client has `state.retry` at 0, so each one tries again 250 to 750 ms later. Soak trials join at 50 people a second (`-rate` default). A restart at 16,000 people brings thousands a second; how many depends on how long the restart takes. The busy gate reads sender lag, which rises only after sockets are let in. Each connect also does database reads before the upgrade (`handler.go:64-93`). No load test covers this. No client or server code handles a "restarting" signal today.
- What: before closing, send a "restarting" frame that tells each client to spread its first retry over a window sized to the crowd (for example online / 100 seconds). A crash sends no frame, so also add a fixed cap on upgrades let in per second, next to the lag check in `serveWS`.
- How to measure: a new load test mode that holds N people, restarts the server, and reports time until everyone is back, failed share and peak memory.

### 4. Measure joining and the overload signal

Google's lesson: find where the slow tail comes from before fixing it (Tail at Scale).

- Where: `cmd/loadtest/soak.go:102` and `:132`, `cmd/loadtest/stats.go`, `internal/chat/stats.go:17`, `internal/capacity/capacity.go:162`.
- Why: the README says joining is the limit. But the soak throws away the time to get in (`conn, _, err := connect(...)`) and prints only message trip p50 and p99. `busyRefusals` is counted and never read: it is not in `Hub.Counts` and not in `WriteMetrics`. Sender lag (`Sender.Lag`, `internal/fanout/sender.go:229`) is the real overload signal and is not exported either.
- What: print join p50 and p99 in `trialLine`; add p99.9 (the `summary` type stops at p99); export sender lag and busy refusals in the metrics. Run each trial three times: the README itself says one run each cannot tell a change from noise.
- Gain: no speed-up. It makes items 2 and 3 measurable, and shows overload in production before people are dropped.

## Already done

Each line was checked against the code or `docs/perf/README.md`.

- Design around the slowest resource. For Drift that is the `write` system call (75-88% of CPU). One shared sender, a write window that grows with the crowd (`coalesceWindow`, `internal/chat/client.go`), hidden tabs written once a second: `internal/fanout/sender.go`, `internal/chat/fanout.go`.
- Batch small operations: message writes in groups (`internal/message/writer.go`), presence once a second (`internal/chat/presence.go`).
- Encode once and share: `Prepared` frames, a compression memo per pass (`internal/fanout/memo.go`), one shared "people" list, one log per room (`internal/fanout/topic.go`).
- Keep the "what has work" list apart from the data: the sender's `dirty` and `topics` lists.
- A full list once, then only changes: `internal/chat/roompeople.go`.
- Compact encodings picked for speed: short arrays for cards and lines (`internal/chat/protocol.go`), packed VPN ranges (16.7 MB to 510 KB), compression only from 2 KiB.
- Hard caps: 16 KiB frame, 64 KiB batch, 2,048 queued frames and 8 MiB backlog per socket, rate limits (`internal/ratelimit/limiter.go`, `CommandLimiter` in `internal/chat/hub.go`).
- Refuse early, do not melt: `Hub.busy` answers 503 before any work; slow listeners are dropped.
- Keep stored writes off the fast path: a line is sent before it is stored (`Hub.store`, `internal/chat/stats.go`).
- Serve from memory: the README records that live traffic reads no tables.
- Random backoff in the app: `web/core/socket.js` (but see items 2 and 3).
- Time limits on database work: 5 s per insert, SQLite `busy_timeout` 5 s, `dbTimeout` 5 s in `hub.go`, HTTP timeouts in `cmd/server/main.go`.
- Hostile input: nine fuzz test files, `cmd/spambot`, `internal/filter`.
- Stop optimising when it is no longer the limit, and write the trade-off down: "Ideas examined and rejected" in the README (PGO, io_uring, lock split, SIMD).
- Estimate and state goals first: `docs/perf/design-*.md`, `CLAUDE.md`.
- Full-size tests and capacity alerts: `cmd/loadtest` soak, `internal/capacity`.
- Simple blocking code where it is enough: one reader goroutine per socket. The epoll reader was built, measured as a draw, and left off.

## True, but not worth doing now

- Drop less important work first under load. Presence and room lists cost 0.7% of a core at 16,000, so dropping them buys nothing.
- Measure capacity in CPU, not people. `CAPACITY_USERS` is a people count, but admission already uses sender lag, a real load signal. Item 4 exports it.
- Checksums on stored data. No integrity check runs outside tests. A `PRAGMA quick_check` at backup time would be an operations task, not a speed task.
- Design for 10 times growth and expect a rewrite before 100 times. A good planning rule. Nothing to build.

## Does not apply, and why

- Shards, replicas, load balancers, subsetting, weighted round robin, Maglev hashing, routing by geography: Drift is one process. There is no second backend to choose.
- Hedged, tied and backup requests, probation, answers from only some leaves, tree fan-out, background work in step across machines: all need several machines that can answer the same read. A browser has one connection to one server.
- Deadlines and criticality passed down an RPC tree, retry budgets per layer: there is one hop, browser to server.
- Canary requests as Google does them: there is no second machine to try first. Item 1 is the one-box version.
- Index structures (2-byte hits, barrels, short and full indexes, Rice and group varint coding, pair cache, staged index rollout): Drift has no search index and reads no disk on the chat path.
- PageRank and ranking tuning: nothing is ranked on the hot path.
- Percolator and Caffeine (transactions on Bigtable, timestamp oracle, observers, lazy lock cleanup): SQLite already gives transactions on one box. The "do work only for what changed" idea is already in presence and room lists.
- Disk seek avoidance, a page repository, a crawler with a DNS cache: Drift crawls nothing. Go's runtime already does the async socket handling.
- Hardware buying rules (cheap PCs, cost per query, power per rack, fleet tools): these are fleet decisions. The one that carries over, profile the real workload first, is already done (`docs/perf/profiles`).

## What could not be verified

- The Google pages were not fetched again in this review. The numbers quoted from them rest on the earlier research step.
- From memory, not from a fetched page: the client throttling formula in the SRE overload chapter, max(0, (requests - K x accepts) / (requests + 1)). It is an image on the page and could not be read.
- None of the four "worth doing" items has been measured. The gains are reasoned from the code. Each needs the test named under it before and after.
- Item 3's reconnect rate was not measured. It depends on how long a restart takes, because the app keeps backing off while the server is down.
- Item 2: the size of the gap between the test's retry model and the app's is unknown until the test copies the app. It could make the published 14,000 and 16,000 results better or worse.
- The earlier claim that the janitor holds the write lock 11-18 ms every 10 minutes was not found in the docs searched, so it was left out.
- Corrections made to the earlier advice: the reader goroutine starts at `handler.go:123`, not 119; the plain unlock count is about 44, not 36; the restart rate "over 20,000 a second" was a best case and is now "thousands a second"; the `/me` busy signal is a hint on the normal answer, not a 503.
