# Performance measurements

Each section gives its own date and machine. Where no date is given, the
numbers are from 2026-11-19, on one MacBook (Apple silicon, macOS), with
MySQL and the load generator on the same machine. Since 2026-12-02 the
database is SQLite (MySQL is gone). Many trials since then ran in a Linux VM
on the same laptop; the others ran on macOS. The raw output is in `data/`.
The CPU and heap profiles are in `profiles/`.

Measure again on the production machine before you trust any exact number.
System calls cost more on macOS than on Linux, so production should do
better.

To open a profile as a flame graph (a picture of where CPU time goes):

```sh
go tool pprof -http=localhost:0 docs/perf/profiles/flame-room-final.pb.gz
```

## Who is in each room (2026-12-07, Apple M1)

The people in a room now get its list of who is in it: the whole list
when they join, then who came in and who went out, one message per room
that changed, each second (`room_people`, docs/room-people.md). Nobody
outside a room gets its list.

`BenchmarkFlushRoomPeople` (internal/chat/presence_test.go) is one
second's batch: 50 people arrive (a second of the soak test's ramp), each
into their country's room, one of 20 city rooms and two of 40 tag rooms.
Everyone online is from one country, so one room holds them all (the
worst case), and user ids have seven digits. It counts the lists the
newcomers get and the changes every room gets. `BenchmarkFlushPresence` is
the same 50 arrivals told to everyone online: before this change, that
was the whole batch.

| People online | Before: presence | After: presence and room lists | Added by the lists |
|---|---|---|---|
| 8,900 | 0.74 ms, 55.2 MB | 3.7 ms, 64.9 MB | 2.85 ms, 9.7 MB (+18%) |
| 16,000 | 2.24 ms, 100.0 MB | 9.4 ms, 117.5 MB | 7.07 ms, 17.5 MB (+17%) |

Times are the middle of 6 runs. MB is the bytes queued to everyone by one
batch, before compression. Raw output: `data/flush-room-people.txt`.

- The batch runs once a second, so the added time is 0.3% of one core at
  8,900 people and 0.7% at 16,000.
- Almost all of it is queueing each message on each listener, about 80 ns
  each, the same as for presence. A person is in four rooms besides the
  main one, so a second's changes reach them four times where presence
  reaches them once. That is the goroutine path, which these benchmarks
  run. On the shared sender (the default) a room's message is one publish
  to the room's log, whatever its size, and it goes out in the write the
  listener already gets for presence, so no write is added.
- The biggest part of the bytes is the country room's list: 71 KB for each
  newcomer at 8,900 people. It is built once and shared by every newcomer
  until the room's next changes go out, and the shared sender compresses
  it once.
- One batch allocates 333 KB in 244 pieces at 8,900 people: the lists and
  messages themselves, each made once at its exact size, since they wait
  in queues. The id lists are built in one buffer the hub keeps, and the
  maps of changes are emptied and reused, so nothing else is made.

## Room calls, @any and @all (2026-12-07, Apple M1)

Every room line is now checked for "@any" and "@all" (docs/room-calls.md).
The rule was: a line without a call must cost what it did before.

| Benchmark | Before | After |
|---|---|---|
| `BenchmarkRoomLineCalls/plain`: a line in a room of 100 | 1,642 B, 21 allocations | 1,642 B, 21 allocations |
| `BenchmarkRoomLineCalls/mention`: a line with "@name" | 1,771 B, 22 allocations | 1,771 B, 22 allocations |
| `BenchmarkRoomLineCalls/staff_any`: a staff "@any" line | (no calls yet) | 2,002 B, 27 allocations |
| `BenchmarkCallsIn`: the check alone, no "@" / a mention / a call | (none) | 4 ns / 16 ns / 19 ns, 0 allocations |

Raw output: `data/room-calls.txt`. The time of a whole room line swings
from 9 to 36 microseconds between runs (100 goroutines drain the queues),
so the bytes and allocations are what to compare; they do not move.

- The check runs on the stack: one search for "@", and for each "@" a
  compare that ignores case. It makes nothing for the garbage collector.
- Only a line with a call pays more: the limits (two map lookups under a
  lock), the mark in the line, and for a call held back, the notice.
- The mark adds `,null,false,"any"` to the line only when there is a call.

## Deleting old images (2026-12-07, Apple M1)

The retention job now deletes every image nothing needs once it was
uploaded or last sent before the retention (`PurgeMedia` in
internal/janitor, SPEC.md "How long images are kept"). It picks the
images and deletes them in one transaction, which holds the database's
write lock, so every other write waits for it.

The test database is sized like docs/perf/database-indexes.md: 20,000
accounts whose card photos are older than the retention, 30,000 images
sent since, and 100,000 private messages, a third with an image. It also
has 200,000 closed reports, since reports are never deleted. An account
delete (`DeleteAccount`) holds the write lock too, and asks the same
question: which images do the open reports still need.

| Benchmark (write lock held) | Before `idx_reports_open` | With it |
|---|---|---|
| `BenchmarkPurgeMediaFindsNothing`: a sweep with nothing to delete | 20.4 ms | 11.6 ms |
| `BenchmarkPurgeMediaFullBatch`: deleting a full batch of 1,000 images | 26.9 ms | 18.4 ms |
| `BenchmarkDeleteAccount`: deleting an account with 20 images | 27.0 ms | 0.46 ms |

Times are the middle of 6 runs (2026-12-08). Raw output, both columns:
`data/purge-media.txt`.

- The pick reads every image row: there is no index on `created_at`. The
  other lookups it makes (card photos, messages, blurred copies, open
  reports) use an index (`EXPLAIN QUERY PLAN`).
- The open reports have their own partial index, `idx_reports_open`
  (upgrade 15). Before it, the lookup used `idx_reports_target` by type
  alone and read every closed report of that type too: about 44 ns each
  under the lock, so the cost grew with every report ever closed (finding
  F73). A delete asks three times, so it paid that three times. With the
  index, closed reports cost nothing here, and
  `TestMediaReportsNeedReadsOnlyOpenReports` fails if the plan stops using
  it.
- The pick runs once every `JANITOR_INTERVAL` (10 minutes), plus one more
  transaction for each full batch. A message batch waits at most this long
  to be saved, and chat itself never waits for the database.
- Picking outside the lock and checking again inside would shorten the
  hold, at the cost of a second query. Not worth it at these numbers.

## Epoll reads: tried, kept off (2026-12-03, Linux)

`EPOLL_READS=true` reads every socket from one epoll loop instead of a
goroutine each (`design-epoll-reads.md`). With the 1,400 MB cap of a 2 GB
box, against a reader goroutine per connection:

| People | Reader per connection | Epoll reader |
|---|---|---|
| 28,000 | pass; CPU 89%, 1,440 MB, 0 dropped, p99 570 ms | pass; CPU 91%, 1,364 MB, 7 dropped, p99 688 ms |
| 32,000 | pass; CPU 99%, 1,452 MB, 125 dropped, p99 1.3 s | pass; CPU 99%, 1,400 MB, 173 dropped, 39 not connected, p99 3.5 s |

It did not help. Under a memory cap the heap grows to the cap whatever is
live, so the memory saved shows only as less collector work, and that did
not appear; each read also copies the message and starts a short-lived
goroutine, while Go's own poller still watches the socket. At ~30,000 people
the limit is the CPU, mostly `write` calls, not memory per connection. The
reader stays in the code, tested, and off.

## One log per room (2026-12-03, Linux)

Each room is now a topic on the shared sender (`internal/fanout/topic.go`,
design in `design-room-log.md`): a line is published once, and every
listener keeps a cursor into the room's log, as a market-data feed works.
A listener whose whole send is the room's new lines points its send at
the one shared frame, with no copy. Blocks are a skip list on each line,
built from the sender's own block set. Subscriptions are a small slice,
not a map: starting to range over a tiny map cost 100 ns, twice per
listener per pass.

`BenchmarkRoomFanout` (ten lines to 2,000 listeners, one pass): 350 ns
per listener before, 64 ns after, and 2,025 allocations to 2.

The 12,000-person trial, step by step (same load tester):

| Step | CPU time | Peak CPU | Peak memory |
|---|---|---|---|
| Before 2026-12-03 | 72.4 s | 94% | 702 MB |
| Compress each batch once | 51.6 s | 52% | 509 MB |
| One log per room | 47.4 s | 52% | 501 MB |
| Subscriptions as a slice | 45.9 s | 49% | 496 MB |

A correction: the memory first reported for these steps (131, 65, 64 MB,
and in two commit messages) was the memory at the moment of peak CPU,
early in the ramp, not the peak. The numbers above are the peaks. Take a
peak with `sort -n` on its own column.

Now 75% of the CPU is the `write` system calls and Drift's own code is
about 9%. Profile: `profiles/cpu-12000-room-log.pb.gz`.

## Compress each batch once per pass (2026-12-03, Linux)

A profile at 12,000 people showed 35% of the CPU compressing each
listener's batch, though most listeners in a pass get the same batch (the
same shared room lines and presence changes). Messages compress with no
carried-over context, so the same bytes give the same frame. The sender
now compresses a batch once per pass and copies the frame to everyone
else holding it (`internal/fanout/memo.go`). A hit is checked against the
full list of messages, never a hash alone.

`BenchmarkEncodeSharedBatch` (2,000 listeners, the same 3 KB): 8.3 µs to
0.2 µs per listener, and 7 MB to 7 KB allocated per pass.

The 12,000-person trial, before and after (same load tester):

| | Before | After |
|---|---|---|
| Result | fail (1.47% lost) | pass (0.49% lost) |
| CPU, average | 45% | 32% |
| CPU, peak | 94% | 52% |
| Memory, peak | 702 MB | 509 MB |
| Line trip p50 / p99 | 135 / 932 ms | 99 / 274 ms |

Now 60% of the CPU is the `write` system calls themselves (one per socket
per window) and 19% is queueing each room line onto every listener. The
profile is `profiles/cpu-12000-memo.pb.gz`.

The load tester's lines changed for this: they differed only in a number,
and "x12.de" read as a web address, so the spam rules (rightly) refused
them. Lines now differ in a word, after a space.

## One shared sender (2026-12-02, Linux)

These trials ran on Linux (an Ubuntu VM on the same laptop, kernel 7.2),
with SQLite, the server held to one core, and the load generator on the
other cores. It is the same soak test as below: people join at 100 a
second, then stay 90 seconds while 100 of them talk. Only the way sockets
are written changes (`SEND_MODE`):

- **goroutines**: a writer goroutine for each socket (the old way).
- **writes**: one shared goroutine writes every socket, with plain writes
  (`internal/fanout`). This is now the default.
- **ring**: the same shared sender, but each batch goes to the kernel in
  one io_uring call ([gouring](https://github.com/v3danth/gouring)).

| People | goroutines | writes | ring |
|---|---|---|---|
| 8,000 | fail, 6.7% | **pass**, 0% | **pass**, 0% |
| CPU while holding 8,000 | 70-80% | **35%** | 36% |
| Memory at 8,000 | 1.2 GB | **about 295 MB** | about 290 MB |
| 10,000 | fail, 3.6% | **pass**, 0.45% | fail, 47.6% |
| 12,000 | fail, 11% | fail, 60% | fail, 41% |

What we learned:

- **One shared sender is the big win.** It removes a goroutine, a channel
  and a timer for every socket. That halves the CPU and cuts memory to a
  quarter.
- **io_uring is not faster for this.** On Linux, a system call is cheap,
  and most of a send is the kernel's own TCP work. A benchmark of 1,000
  sockets measured the two within about 7%. Under overload, io_uring did
  worse, so it stays an experiment (`SEND_MODE=ring`).
- **The shared sender fails all at once.** When the one core is full (too
  many people joining), every socket falls behind together. Past its limit
  it drops most people at once, while the old way failed a few at a time.
  A deeper queue (2,048 messages for each socket) moved this limit from
  about 8,000 to past 10,000.
- **Joining is now the limit.** Every newcomer gets the list of everyone
  online (about 1.5 MB at 12,000 people). Making that list smaller, or
  sending it in parts, is the next thing to try.

Then three smaller changes (2026-12-03), the same test with plain writes:
the hello sends cards as short arrays (under half the bytes), the write
window grows to 200 ms (it stopped at 100 ms), and block checks skip their
map lookups when neither side blocks anyone.

| People | Before | After |
|---|---|---|
| 10,000 | pass, 0.45% failed, p99 5.1 s | **pass, 0% failed, p99 2.3 s** |
| 12,000 | fail, 60% | fail, 38% |
| 14,000 | not tried | fail, 37% |

At 12,000 the server still fails while people are joining: the core is
full and memory climbs past 2 GB. Joining is still the limit. Next to try:
refuse new joins while the sender is behind (instead of dropping people),
and build the hello once for everyone who joins in the same pass.

Then joining (2026-12-03). A profile taken while 12,000 people joined
(`profiles/flame-ramp-12000.pb.gz`) showed **compression was 67% of the
CPU**: every newcomer's list of everyone online (about 0.5 MB) was
compressed again for them, 100 times a second. Two changes:

- The list is now its own message ("people"), built and compressed once
  per presence batch (once a second), and every newcomer gets the same
  bytes. It stays exact: anything that changes after it is built is in the
  next presence batch, which every newcomer gets.
- While the sender is a second or more behind, the server answers new
  connections with "busy, try again in 2-6 seconds" (503), instead of
  taking them in and dropping people who are already here. The app retries
  with some randomness.

| People | Before | After |
|---|---|---|
| 12,000 (two runs) | fail, 5% to 38% | **pass, 0% failed both times, p99 about 1 s** |
| 14,000 | fail, 37% | 1.5% failed: 346 newcomers told to wait; nobody in the room dropped, no line lost or late |
| Most memory at 12,000 | 2.2 GB | **about 570 MB** |

The load test does not retry a refused connection, so it counts each one
as a failure. The app does retry.

With the load test retrying a "busy" answer the way the app does (it waits
the server's Retry-After, with some randomness, up to 5 times):

| People | Result |
|---|---|
| 14,000 | **pass**, 0.01% failed; 1,179 waits, everyone got in but 2; p99 1.8 s; 837 MB |
| 16,000 | fail, 1.46%: 146 gave up after 5 tries, 233 lines late; nobody in the room dropped |

**Capacity on one core was then 14,000** (`CAPACITY_USERS` then defaulted to
it). It was 8,900 before this work.

Then Go's garbage collector. Collecting less often (`GC_PERCENT=200`, Go's
default is 100) with a cap on the heap (`MEMORY_LIMIT_MB=1400`, as on a
2 GB box):

| People | Default collector | GC_PERCENT 200, 1,400 MB limit |
|---|---|---|
| 14,000 | pass, 0.01% failed, 1,179 waits, p99 1.85 s | pass, 0.00%, 267 waits, p99 1.35 s |
| 16,000 | fail, 1.46%; memory up to 2.2 GB | **pass, 0.18% and 0.31% in two runs; memory held at 1.43 GB** |

Go reads its own settings before Drift loads `.env`, so the server applies
these itself at start. `MEMORY_LIMIT_MB=0` (the default) uses 70% of the
machine's memory. **Capacity on one core with a 2 GB box is now 16,000**
(`CAPACITY_USERS` defaults to it).

Kernel memory for the sockets themselves is small. During a 16,000-person
hold, all TCP sockets on the box (32,000: the server's and the load
tester's) used 966 pages, about 4 MB (`/proc/net/sockstat`). A socket's
buffer size (about 212 KB by default) is a ceiling, not memory taken up
front; the kernel allocates only while data waits. So shrinking the buffers
would save almost nothing here, and we did not.

How to run these trials: `docs/perf/design-sqlite-and-event-loop.md`.

## Capacity on one core, 2026-11-19 (macOS, MySQL): 8,900 after batching, 4,900 before

These results are after two changes: presence updates are sent in batches,
and the write window grows with the number of people
(`data/soak-batched.txt`, `data/server-usage-batched.txt`):

| People | Failed | Message p50 | Message p99 | Result |
|---|---|---|---|---|
| 5,000 | 0% | 47 ms | 131 ms | pass |
| 7,500 | 0% | 53 ms | 343 ms | pass |
| 8,700 | 0.22% | 67 ms | 914 ms | pass |
| 8,800 | 0% | 63 ms | 877 ms | pass |
| **8,900** | **0.15%** | **64 ms** | **839 ms** | **pass: capacity** |
| 9,000 | 2.03% | 70 ms | 3.9 s | fail (468 connects timed out, 103 slow) |
| 9,300 | 3.89% | 80 ms | 1.43 s | fail (1,115 connects timed out) |
| 10,000 | 3.19% | 83 ms | 1.26 s | fail (955 connects timed out) |

p50 and p99 mean that 50% and 99% of messages arrived within that time.

No listener (connected person) was dropped in any trial. The limit now is
new connections that time out while people are still joining. Each new
person costs a WebSocket handshake (without TLS) plus a hello, and the hello
lists everyone online.

Peak server CPU was 94%. Peak memory was about 990 MB (about 110 KB per
connection). At 5,000 people the median message now takes 47 ms. Before, it
took 485 ms at 4,900.

`CAPACITY_USERS` then defaulted to 8,900 (warning at 7,120). It is 16,000
now.

### Before batching

Soak test: `go run ./cmd/loadtest -soak`. People join at 50 a second. Then
they stay for 5 minutes while 100 of them talk. Each talker sends one line
every 2.5 s, and every line reaches everyone.

A trial fails when 1% or more of connects, connections or messages fail. A
message fails if it is lost or takes longer than 5 s. The server ran with
`GOMAXPROCS=1`. macOS cannot pin a process to one core; on Linux, use
`taskset -c 0`.

| People | Failed | Message p50 | Message p99 | Result |
|---|---|---|---|---|
| 1,000 | 0% | 22.0 ms | 49.7 ms | pass |
| 2,000 | 0% | 22.8 ms | 50.8 ms | pass |
| 4,000 | 0% | 23.1 ms | 79.0 ms | pass |
| 4,500 | 0% | 28.7 ms | 861 ms | pass |
| 4,700 | 0% | 753 ms | 915 ms | pass |
| 4,800 | 0% | 557 ms | 858 ms | pass |
| **4,900** | **0%** | **485 ms** | **1.29 s** | **pass: capacity** |
| 5,000 | 41.8% | 704 ms | 17.4 s | fail (4,782 dropped) |
| 6,000 | 3.69% | 777 ms | 992 ms | fail (840 connects timed out) |
| 8,000 | 10.63% | 796 ms | 932 ms | fail (2,801 connects timed out) |

Raw output: `data/soak.txt`.

Peak server CPU was 96%. Peak memory was about 400 MB (about 80 KB per
connection). `data/server-usage.txt` has CPU% and RSS (memory in use) every
5 s. From about 4,600 people, nothing fails, but the core is fully busy and
messages take half a second.

Monitoring warns at 80% of `CAPACITY_USERS` or at 0.5% failing. It is
critical at 100% or at 1%. We checked this at the old limit: the warning
fired at 4,000 people (`data/soak-verify*.txt`).

## Before and after the optimisation pass

Micro benchmarks (`data/bench-before.txt`, `data/bench-after.txt`). "allocs"
means memory allocations:

| Benchmark | Before | After |
|---|---|---|
| Filter on a clean English line | 3.40 µs, 40 allocs | 1.30 µs, 3 allocs |
| Filter on Hindi | 7.21 µs, 48 allocs | 4.06 µs, 3 allocs |
| Face SVG (v3) | 191 µs, 2,926 allocs | 104 µs, 378 allocs |
| Room message, 100 members | 7.37 µs, 18 allocs | 2.71 µs, 6 allocs |
| Arrival, 1,000 online | 224 µs | 192 µs |

HTTP, 16 clients per target (`data/load-before.txt`, `data/load-after.txt`):

| Target | Before | After |
|---|---|---|
| GET / | 50.8k req/s | 59.8k req/s |
| GET /me (signed in, offline user) | 12.6k req/s, p99 6.7 ms | 30.4k req/s, p99 1.7 ms |
| GET /app.js (gzip) | 6.0k req/s | 6.7k req/s |

Crowded room, 1,000 people, 100 talking (`data/load-room.txt` to
`load-room5.txt`, profiles `flame-room.pb.gz` and `flame-room-final.pb.gz`):

| | Before | After |
|---|---|---|
| Server CPU over the run | 20.3 s | 14.4 s |
| Joining p50 / p99 | 75 ms / 379 ms | 13 ms / 93 ms |
| Message trip p50 | 4.8 ms | 22.9 ms (the 40 ms write window) |

`profiles/flame-before.png` and `profiles/flame-after.png` are pictures of
these two profiles as flame graphs (20.3 s and 14.35 s of CPU).

Last-seen writes went from about 2,000 statements to about 5 per 5 s. The
message writer handled 54k messages a second in our test.

Other raw files from this pass:

- `data/load-mixed.txt`: one more run of the HTTP load above (the page, the
  script, faces, `/me` and chat). With it go a CPU profile and a heap
  profile of the mixed load (`profiles/flame-mixed.pb.gz`,
  `profiles/heap-mixed.pb.gz`). In the heap profile the VPN and proxy
  address ranges (`anonymizer.ParseRanges`) were 53% of the memory in use.
  They were packed on 2026-12-03 (16.7 MB to 510 KB).
- `profiles/filter.pb.gz`: a CPU profile of the filter's benchmarks.
- `data/ui-bench.txt` and `data/ui-bench-fixes.txt`: the UI benchmark
  (`tools/uibench`) before and after the client fixes. Building the people
  cards in idle-time slices cut entering with 5,000 online from 785 ms to
  85 ms (hello to painted frame, 4x slower phone CPU, median).
- `data/bundle.txt` (2026-11-20, Apple M1): one bundled `app.js` instead of
  42 modules. On a slow phone network the first paint went from 1,550 ms to
  582 ms. `data/serving.txt` (2026-11-20): the bundle's hashed name and
  Brotli. Both were measured with `bundle-load.mjs`.

## Where the CPU went, 2026-11-19 (macOS)

The room profile after this pass (`flame-room-final.pb.gz`):

| | Share |
|---|---|
| Writing to sockets (`writePump` -> `write`) | 75% |
| Waiting for ready sockets (`kevent`) | 11% |
| Scheduler | about 8% |
| Reading sockets | 1% |

The server encodes each room message once. It puts the same bytes in every
listener's queue. The cost is one `write` system call per listener per
40 ms window.

This was the old path: a writer goroutine for each socket (`writePump`).
Since 2026-12-02 one shared sender writes every socket by default, and the
window grows from 40 ms to 200 ms with the crowd. Newer profiles:
`profiles/cpu-12000-room-log.pb.gz` (12,000 people, Linux: `write` 75%,
Drift's own code about 9%) and `profiles/cpu-3000-talk300-2026-12-06.pb.gz`
(3,000 people, macOS: `write` 88%, Drift's own code about 3%).

## Hidden tabs are written to once a second (2026-12-06)

The profile at 3,000 people showed 88% of CPU in the kernel's `write`,
so fewer writes was the lever, not faster Go code. Writes were already
coalesced per window (40-200 ms, `coalesceWindow`), which keeps writes a
second level as the crowd grows. What was left: a tab nobody is looking at
(a phone in a pocket, a background tab) still got a write every window.

Now the page sends `{"type":"hidden","hidden":true}` when the tab is
hidden, and the shared sender (`internal/fanout`, `BackgroundEvery`)
writes to it at most once a second; coming back flushes at once. It never
waits so long that a socket could be dropped as too slow.

Same build, 3,000 in a room, 300 talking, `GOMAXPROCS=1`, macOS, runs in
turns after a warm-up (`cmd/loadtest -hidden 0.5` hides half the
listeners; the talkers stay visible, so the message trip is measured on
screens someone is looking at):

| Hidden listeners | Server CPU | Message p50 | Message p99 | Frames delivered/s | Dropped |
|---|---|---|---|---|---|
| none | 27.6%, 30.6% | 41.2-41.6 ms | 77.2-77.3 ms | 430-433k | 0 |
| half | 17.8%, 16.9% | 40.2-40.5 ms | 75.1-83.6 ms | 430-433k | 0 |

About 40% less CPU when half the room is hidden, with the same frames
delivered. Real crowds on phones are mostly hidden at any moment, so the
gain in production should be at least this. Data:
`data/hidden-tabs-2026-12-06/`. Tests:
`internal/fanout/background_test.go`.

## Ideas examined and rejected

- **SIMD for broadcast.** SIMD lets the CPU work on many bytes at once. But
  nothing is done per recipient: the frame is encoded once, and frames from
  server to client are not masked. The cost is the system call for each
  socket, and SIMD does not help with that. Go already uses SIMD where it
  matters (AES for TLS, SHA-256, `bytes.Index`).
- **One shared socket for broadcasts, and a separate one for reads.** A TCP
  connection joins exactly two ends. So the kernel cannot send one write to
  many people. Multicast works only with UDP on local networks, and browsers
  cannot use it. A WebSocket already sends and receives at the same time: a
  reader goroutine for each socket, and one shared sender that writes them
  all. A second socket would double the connections and still need N writes.
- **Fewer sockets.** At 4,900 people, sockets used 7% of the file-descriptor
  limit and about 20 MB of kernel socket memory. CPU is the limit, not
  sockets. Closing idle connections makes things worse: a reconnect costs
  about 4 times as much as a request on a kept-alive connection.
- **Grouped reads.** Reads are 1% of CPU. The netpoller (Go's code that
  waits for sockets) already reports all ready sockets in one call.
- **Grouped writes across sockets (io_uring).** Built and measured on
  2026-12-02 as `SEND_MODE=ring` (gouring): each pass hands every socket's
  write to the kernel in one call. It tied plain writes (within about 7% on
  1,000 sockets) and did worse under overload (10,000 people: 47.6% failed,
  where plain writes passed). So it stays an experiment, off by default (see
  "One shared sender"). Writes are already grouped per socket.
- **HTTP/2 for chat.** gorilla/websocket cannot run over it, and it saves no
  writes. Use it at the proxy for pages and images.
- **HTTP/3 / WebTransport.** Packet handling and encryption move from the
  kernel into our process. That means more CPU per byte, and CPU is already
  our limit.
- **Denormalizing tables** (keeping extra copies of data to avoid joins).
  Examined in the 2026-11-19 pass, with MySQL. Live traffic reads no
  tables: room history is in memory, online profiles come from the hub,
  and messages are written in batches. The joins that remain are `Recent`
  (run once at startup) and `selectUser` (two primary-key lookups for an
  offline user). Removing them would save microseconds, but we would risk
  two copies of the photo key. Admin counts are a cold path (rarely run).
  The database is SQLite since 2026-12-02 (commit 5d2c7ed). Both joins
  are still in the code (`internal/message/repository.go`,
  `internal/user/repository.go`), so the decision stands.
- **`checkConnLiveness=false`** (the 2026-11-19 pass, MySQL only). A
  setting of the MySQL driver: it skips the check that a pooled connection
  is still alive before each use. +2%, which is within noise. We reverted
  it. Since 2026-12-02 (commit 5d2c7ed) the database is SQLite, which has
  no such setting.
- **PGO (profile-guided optimization), 2026-12-06.** We took a 40 s CPU
  profile with 3,000 people in one room and 300 of them talking
  (`GOMAXPROCS=1`, macOS), built with `-pgo` and ran the same load in
  turns: plain, PGO, plain, PGO, plain, PGO, plain.

  | Build | Server CPU | Message p50 | Message p99 |
  |---|---|---|---|
  | Plain (runs 2-4; run 1, 44%, was a warm-up) | 35%, 29%, 30% | 42-44 ms | 78-89 ms |
  | PGO (runs 1-3) | 27%, 30%, 29% | 41-42 ms | 76-78 ms |

  There is no difference beyond noise. The profile says why: 88% of CPU is
  the kernel's `write` call (`syscall.rawsyscalln`), 6% is `kevent`, and
  Drift's own Go code is about 3%. PGO only speeds up Go code. We did not
  add a `default.pgo`: it would slow every build and need refreshing, for
  nothing. Try again if a profile ever shows Go code above about 30% of
  CPU. Data: `data/pgo-2026-12-06/`, profile:
  `profiles/cpu-3000-talk300-2026-12-06.pb.gz`.
- **Splitting the hub's lock, 2026-12-06.** The mutex profile (now on
  whenever `PPROF_ADDR` is set) showed 38 ms of lock waiting in 30 s with
  1,000 people and 100 talking, all in the shared sender's queue hand-off.
  The block profile showed only background loops idling between ticks.
  The hub's single lock is not a bottleneck, so it stays simple. Profile:
  `profiles/mutex-1000-2026-12-06.pb.gz`.

## Levers applied after this baseline

1. **Presence sent in a batch once a second**
   (`internal/chat/presence.go`). One batch of 50 joins to 5,000
   listeners takes 0.31 ms and 106 allocations (`BenchmarkFlushPresence`).
   Before, each join was sent to everyone on its own (0.25 ms per arrival
   at 1,000 online).
2. **The write window grows with the number of people.** It is 40 ms up to
   2,000 online. Then it adds 20 µs per person: 100 ms at 5,000 online. It
   stopped at 100 ms then; since 2026-12-03 it stops at 200 ms, reached at
   10,000 online (`coalesceWindow` in `internal/chat/client.go`). Messages
   that arrive inside the window are sent together.
3. Together, these raised capacity from 4,900 -> 8,900 on one core.

Checked and not changed:

- **One socket per person across tabs** was already built. The tab used
  last takes the connection. Other tabs show "Drift is open in another tab".
- **MySQL pool 25 vs 5** (`data/pool-ab.txt`, runs mixed in turn, one
  core): 5 gave a slightly better median and a worse p99. Both are within
  noise. The app uses the single core, not MySQL. The default stayed 25
  (`MYSQL_MAX_CONNS`). This is MySQL history: since 2026-12-02 the database
  is SQLite, and its pool is `DATABASE_CONNS`, default 8.

## Next levers

1. Fewer `write` system calls: more frames in each write. The writes are
   75-88% of the CPU in the newest profiles, and Drift's own code is 3-9%
   ("Where the CPU went"). Hidden tabs already get one write a second
   (2026-12-06).
2. HTTPS inside Drift, with the kernel encrypting (kTLS), so no proxy sits
   in front: [design-ktls.md](design-ktls.md).

The levers listed here on 2026-11-19 are done or tried:

- Make joining cheaper: done on 2026-12-03. Cards are short arrays, the
  list of everyone online is one shared "people" message, and a busy server
  answers 503 ("One shared sender").
- Run the soak test on Linux: done from 2026-12-02 (the trials above).
- io_uring writes: tried as `SEND_MODE=ring` on 2026-12-02. No faster, and
  worse under overload ("Ideas examined and rejected").

## Other documents in this folder

- [design-sqlite-and-event-loop.md](design-sqlite-and-event-loop.md): the move from MySQL to SQLite, the shared sender, and how to run the Linux trials.
- [design-epoll-reads.md](design-epoll-reads.md): reading every socket from one epoll loop; built, tried and kept off (`EPOLL_READS`).
- [design-room-log.md](design-room-log.md): one log per room on the shared sender.
- [design-ktls.md](design-ktls.md): proposed, not built: HTTPS inside Drift with the kernel encrypting (kTLS), and HAProxy's measured CPU cost.
- [google-search-designs.md](google-search-designs.md): what Google's published Search papers and SRE chapters teach a one-box server: four things worth doing, what is already done, what does not apply.
- [bits-audit.md](bits-audit.md): bytes and work cut on 2026-12-05; the sign-in check 3,390 ns -> 464 ns, shorter tokens, smaller frames.
- [mdn-js-review.md](mdn-js-review.md): the browser code checked against MDN's guide (2026-12-06); the staff desk loads only for staff, one click listener for the Tonight cards.
- [static-files.md](static-files.md): web files served from memory, the disk looked at once a second at most.
- [browser-research-2026-12.md](browser-research-2026-12.md): Chrome, Firefox and Safari guidance checked against Drift; prerender on hover, stale-while-revalidate, dvh on iPhone.
- [database-indexes.md](database-indexes.md): nine unindexed foreign keys; deleting 2,000 guests 12 s -> 47 ms, 2,000 photos 46 s -> 8 ms.
- [ui-tonight.md](ui-tonight.md): the Tonight screens measured; a chat burst 137 ms -> 32 ms.
- [audit-2026-12-07.md](audit-2026-12-07.md): the 2026-12-06 work checked; private message spam checks 2,856 ns -> 1,243 ns, photo decodes sized to the box, INP unchanged in all three engines.
- [size-constants-2026-12-12.md](size-constants-2026-12-12.md): sizes checked against Go's memory sizes; all fit; a join's memory 8,532 -> 1,776 bytes.
- [cpu-techniques-2026-12-15.md](cpu-techniques-2026-12-15.md): twelve low-level CPU techniques checked against a profile; two sender changes kept (4.3% less CPU at 16,000), and why SIMD and the rest were not worth it.
- [os-concepts-2026-12-12.md](os-concepts-2026-12-12.md): every OS and kernel idea looked at, what was measured, and the list still to test.
- [protobuf-2026-12-12.md](protobuf-2026-12-12.md): protobuf against JSON on the server and in three browsers; JSON stays; a room message 1,035 ns -> 162 ns by hand.
- [http-version-and-headers-2026-12-12.md](http-version-and-headers-2026-12-12.md): which HTTP version for pages and for the chat socket, HTTP/3 weighed, TLS handshake size, and header bytes; research, not load tested.
- [load-run-2026-12-13.md](load-run-2026-12-13.md): live and local load, spam and bot runs after the Leave chat release.

## Replies (2026-12-18, Apple M1)

Every Lounge line now has a Reply button, so the busy room draws one more
button for each line. Measured with `tools/uibench` (busy room, 40 lines a
second for 10 seconds, 1000 online, 3 runs, before and after run in
turns). The number is how busy the main thread is. Lower is better.

| Page | Laptop | Phone (CPU 4 times slower) |
| --- | --- | --- |
| Before replies | 18.3% to 18.9% | 27.6% to 28.4% |
| Replies, button built for each line | 19.1% to 19.3% | 30.4% to 30.6% |
| Replies, button copied from one made once (kept) | 19.3% to 19.5% on a run where before was 18.8% | 29.5% to 30.0% |

So a Reply button on every line costs about 0.5 points on a laptop and
about 2 points on a slow phone. No long task, no slow frame, and the
layout count is the same (250) in every run. Page size: JavaScript 159 KB
to 163 KB gzip, CSS 23.6 KB to 24.0 KB gzip.

Tried and kept: copying one built button (`cloneNode`) so the icon is
not parsed again for every line. It took the laptop cost from about 1.2
points to about 0.5.

Not tried yet: drawing the button only when a line is hovered or tapped.
It would bring the cost to zero, but on a phone the button must be there
before the tap.

The benchmark's private chat step (`5 DM chat`) is broken on the
committed code: it looks for a Knock button on the Tonight list, and that
button now lives on a person's sheet. These numbers were taken with that
step skipped. It needs its own fix (docs/todo.md).

## Zero copy, asked again (2026-12-18)

The owner asked whether Drift should use zero copy because it is faster.
It was measured on 2026-12-12 (os-concepts-2026-12-12.md), and nothing
new was built:

- **Chat frames: no.** A frame is about 300 bytes. The cost is the trip
  into the kernel, not the copy. `MSG_ZEROCOPY` was 32 to 46% slower at
  every size tried, and io_uring `SEND_ZC` lost the same way.
- **Static files: no.** `sendfile` was 1 to 13% worse up to 39 KB, which
  is Drift's biggest file. They stay in memory.
- **Already zero copy where it pays:** one built frame is shared by every
  reader of a room (no copy for each person), and files over 2 MB leave
  through `sendfile`.
- **Built the same day: stored files leave through `sendfile`.** A GIF,
  a voice note and an owner's own photo go out exactly as stored. The
  server used to read the whole file into memory and write it out. Now
  it opens the file and the kernel sends it (`Served.File` in
  internal/media). A still photo for anyone else cannot use it: the
  server draws the viewer's name on every copy, so those bytes are made
  fresh each time.

`BenchmarkServeUnmarkedFile` in internal/media is the whole request
through `net/http`, one core, Apple M1, Go 1.27.4, mean of three:

| File size | Read then write (before) | `sendfile` (now) | CPU | Memory for each request |
|---|---|---|---|---|
| 30 KB | 55,997 ns | 56,324 ns | the same | 36.5 KB to 3.9 KB |
| 100 KB | 68,800 ns | 61,832 ns | 10% less | 110 KB to 3.9 KB |
| 500 KB | 142,984 ns | 110,713 ns | 23% less | 520 KB to 3.9 KB |
| 2 MB | 704,893 ns | 368,699 ns | 48% less | 2.1 MB to 3.9 KB |

The memory matters as much as the CPU: twenty people opening a 2 MB GIF
at once used to hold 40 MB for a moment, and now hold almost nothing.

Not measured: the same benchmark on Linux, where the server runs
(Docker was not running on the test machine). The bare call was
measured on Linux on 2026-12-12 and won 30 to 40% from 16 KB up, so the
direction is the same. Run it there before quoting these numbers:
`go test -run xxx -bench ServeUnmarkedFile -cpu 1 ./internal/media`.

The gallery in the browser copies nothing extra either: the page hands
IndexedDB the same Blob it uploaded.

## Signal's small things, garbage collection, and smaller frames (2026-12-20, Apple M1)

The owner asked for four things in one go: build the small ideas from
Signal's server, find more like them, show how Drift avoids garbage
collection, and take unused or repeated data off the wire. Everything
below was measured on an Apple M1 with Go 1.27.4. Nothing here was
measured on Linux.

### Signal's small things, one by one

| Idea from Signal | In Drift |
|---|---|
| No compression window kept for each connection | Already so (`internal/fanout/frame.go`). Nothing to do. |
| A test mode that needs no outside service | Already so: `POW_DIFFICULTY=0`, `GIF_PROVIDER=`, `BLUR_URL=`, `BLOCK_AUTOMATED=false`. |
| Uploads go straight to storage, not through the app | Does not fit. Drift must see each photo to watermark and blur it. |
| Count unique things with an estimate, not a set | Nothing to use it on. The only map of counted names (`internal/clienterrors`) already stops at a fixed number of kinds. |
| Refuse old clients by version | Built, in the form a web page needs: `hello` carries `wire`, and a page that knows a lower number loads itself again (SPEC.md, Wire version). |
| The server never pings; clients send a keep-alive | Looked at, not changed. Drift pings each socket every 54 seconds. At 32,000 people that is about 600 pings a second, against well over 100,000 writes a second, and a ping rides in a write that was going out anyway when there is one. Under 1% of the writes. |
| Last-seen time written at most once a day | Drift already groups these writes (`internal/user/lastseen.go`), and the database is about 2% of the CPU. Not changed. |

### How Drift avoids garbage collection

Measured with a 3,000-person crowd on one Go thread
(`GODEBUG=gctrace=1`, an allocation profile, 100 people talking, 147,000
frames a second going out):

| Part of the run | Collections | Memory allocated |
|---|---|---|
| Start-up (first 2 seconds) | 13 | 520 MB, almost all of it two things (below) |
| 3,000 people joining (30 seconds) | 7 | about 70 KB for each person |
| Everyone talking and listening (60 seconds) | **0** | too little for the profile to catch a single sample |

So while people only talk and listen, the collector does not run at all.
The reasons, all already in the code:

- The sender builds every frame into one buffer it keeps and reuses
  (`internal/fanout`, the arena), and each connection reuses its queue.
- A room line is written by hand into one buffer, once for the whole
  room (`roomLineFrame`), not once for each listener.
- Compressors, read buffers and hash states come from pools
  (`sync.Pool` in `internal/fanout`, `internal/mac`, `internal/httpx`).
- `GC_PERCENT=200` and a memory limit of 70% of the box
  (`cmd/server/memory.go`): the collector waits for more garbage before
  it runs.

The 3 to 6% of CPU that earlier profiles gave the collector is the cost
of people joining, not of chat.

Now it can be watched: `/metrics` has `drift_gc_cycles_total`,
`drift_gc_cpu_seconds_total`, `drift_go_cpu_seconds_total`,
`drift_alloc_bytes_total`, `drift_alloc_objects_total` and
`drift_heap_live_bytes` (SPEC.md, Metrics for alerts).

Two start-up costs the profile showed, both fixed:

| What | Before | After | How |
|---|---|---|---|
| Compressing a web file with brotli (`BenchmarkBrotliWindow`, style.css, 78 KB) | 41.7 MB allocated | 9.3 MB | The window is sized to the file. The default window is 4 MB whatever the file, and at the best quality the encoder allocates tables as big as the window. Same time (about 100 ms); the output is the same size or one byte more. |
| The same, a 16 KB file | 36.2 MB | 2.9 MB | |
| The same, a 7 KB file | 35.3 MB | 1.8 MB | |
| Loading a 285,000-line address list (`BenchmarkParseRanges`) | 83 MB, 76 ms | 6.6 MB, 30 ms | Ranges are merged as the lines are read, not all kept until the end. Apple's list merges into about 7,000 ranges. |

Before, a start allocated 288 MB for brotli and about 180 MB for the
lists (loaded once at start and once more after the first download).
On a 512 MB box that is the difference between a calm start and the
collector running flat out.

### Smaller frames

| Frame | Before | After | Notes |
|---|---|---|---|
| Presence, a join (`BenchmarkPresenceFrame`) | 164 bytes, 455 ns, 3 allocations | 102 bytes, 25 ns, 1 | `["p", card]`. It went through `json.Marshal`, which checked the card's bytes again. |
| Presence, a leave | 61 bytes, 256 ns, 3 allocations | 21 bytes, 22 ns, 1 | `["p", id]` |
| A batch of 50 joins to 1,000 listeners (`BenchmarkFlushPresence`) | 70.6 µs, 156 allocations, 6.2 MB sent | 46.3 µs, 56 allocations, 3.6 MB sent | 41% fewer bytes before compression |
| History, 20 lines (`BenchmarkHistoryFrame`) | 3,570 bytes, 8.1 µs, 4 allocations | 2,173 bytes, 2.6 µs, 1 | Lines in the short form live lines have, oldest first; the page no longer turns the list round. |

Removed because nothing read them: `to` on `letter_sent`, `from` on
`letter`, `country` in the cities answer, `faces` and `original_url` in
the upload answer (`faces` was never even set), and the frame type
`media` (an old name for `chat` that no client sent).

### Measured and not done

- **Private messages as arrays.** One message is 129 bytes as it is
  and 78 as an array with no time (the id holds it); compressed, 97 and
  55. It saves about 50 bytes for each private message, sent to two
  sockets, and no CPU: the cost of a send is the system call, not the
  bytes. It would change the page, the direct (WebRTC) messages, the
  simulator and the tests. Worth doing only together with another
  change to that frame.
- **One-letter field names.** For the same message: 99 bytes against 78
  for the array. Where bytes matter, an array beats short names, and
  where they do not, long names are easier to read. So no renaming.
- **Protobuf.** Measured on 2026-12-12
  ([protobuf-2026-12-12.md](protobuf-2026-12-12.md)): slower in Safari,
  the same in Firefox, faster only in Chrome. Arrays won in every
  browser. Later the same day the owner chose protobuf anyway; see
  "Protobuf on the socket" below.
- **`thumb_url` in an image.** It repeats the ticket that `url` already
  has (about 108 of 270 bytes on a GIF line). Not removed yet: kept
  chats on the device hold the old shape, and the rule that a view-once
  photo has no thumbnail must be checked on the server first.
- **GIF search `width` and `height`.** Not read by the page today.
  Kept: the better fix is to use them to reserve the tile's space.
- **`location` on a card.** Only test bots set it, and it costs a
  3-byte placeholder in most cards. Removing it means removing the
  feature (the column, the profile field); left for the owner.
- **The staff desk's answers.** About 25 fields nothing reads
  (`reporter_id`, `handled_by`, `slug` and others). Staff only, a few
  requests an hour. Listed in docs/todo.md.

### The sign-up puzzle

`POW_DIFFICULTY` is 20 by default (was 18). The page's solver does 2.1
million tries a second on an M1 (`web/pow-worker.js`, timed in Node), so
on average: 18 bits 0.12 s, 20 bits 0.5 s, 22 bits 2 s. A phone is about
four times slower: 20 bits is about 2 seconds, in the background while
the form is filled in. The surge limit stays at 22 bits (about 8 seconds
on a phone), so a surge now adds at most 2 bits, not 4.

## Protobuf on the socket (2026-12-20, Apple M1)

The owner asked for protobuf on every socket frame, after seeing the
numbers from 2026-12-12 again: the server wins, the browser loses, and
neither by enough to change how many people one box holds. This is what
it did. The design is in
[../design/protobuf-frames.md](../design/protobuf-frames.md). Nothing
here was measured on Linux.

**In short:** the server writes a room line 3 times faster and reads a
command 5 to 10 times faster. Frames are 20 to 50% smaller before
compression and about the same after it. The page reads a frame as fast as JSON in
Chrome and 1.4 to 2.3 times slower in Firefox and Safari; the page as a
whole is level. A 3,000-person trial shows no change a person would
notice.

### The server (`go test -bench`, one core)

| What | JSON | Protobuf |
|---|---|---|
| Write a room line | 178 ns, 197 B | 58 ns, 133 B |
| Write a presence join | 29.9 ns, 102 bytes sent | 25.6 ns, 74 bytes sent |
| Write a presence leave | 25.8 ns, 21 bytes sent | 17.0 ns, 10 bytes sent |
| Write a room's history (20 lines) | 2,825 ns, 2,173 bytes sent | 800 ns, 1,673 bytes sent |
| Read a `block` command | 333 ns, 2 allocations | 35 ns, 1 allocation |
| Read a `chat` command | 502 ns | 78 ns |
| Read a `dm` command | 416 ns | 79 ns |
| Presence batch to 1,000 people | 58.8 µs, 3.65 MB sent | 52.7 µs, 1.70 MB sent |
| People list for 1,000 online | 115 KB, 5 KB compressed | 94 KB, 4 KB compressed |

The frames that go to many people are written by hand
(`internal/chat/protocol.go`). The rest are written from the schema by a
plan made once at start-up (`wire.Bind`): 192 ns for a room line, which
is why the room line is not written that way. A test holds each
hand-written frame to the schema.

### The page (three browsers, `tools/protobench/browser/codec.mjs`)

Nanoseconds to turn one thing from the socket into the object the
handlers read. JSON here is the short-array form the page read until
today. The page has had two protobuf readers: the first looks each field
up in the schema's table (`web/core/proto.js`); the second is a function
for each message, written from the schema by `go generate`
(`web/core/wire_reader.js`). The page uses the second.

| | Room line: JSON | table reader | written reader | Card: JSON | table reader | written reader |
|---|---|---|---|---|---|---|
| Chromium | 269 | 338 | **259** | 388 | 586 | **400** |
| Firefox | 290 | 505 | **410** | 325 | 775 | **595** |
| WebKit (Safari) | 170 | 440 | **395** | 275 | 550 | **435** |

The written reader is 10 to 30% faster than the table reader. In Chrome
it reads a room line faster than JSON and a card about as fast. In
Firefox and Safari protobuf is still slower: 1.4 times for a line in
Firefox, 2.3 times in Safari. `JSON.parse` is built into the browser and
Safari's is very fast; the protobuf reader is script. It is still under
a microsecond: a room with 50 lines a second costs the page about 20
millionths of a second each second, and the people list for 1,000
online takes under half a millisecond to read, once, on connect.

Why the written reader wins: the table reader sets `out[field.name]`,
so the browser cannot tell what an object will look like. The written
one says `out.room_id = ...` and starts each object with its usual
fields, so every object of one message has one shape.

The whole page in Chrome (`tools/uibench`, three runs, best of each;
JSON from the code before this change):

| | JSON | Protobuf |
|---|---|---|
| Enter with 1,000 online, handler | 4.1 ms | 4.2 ms |
| Enter with 5,000 online, handler | 7.5 ms | 7.6 ms |
| Enter with 5,000 online, handler, slow phone | 32.6 ms | 33.9 ms |
| A presence batch of 50, main thread | 2.2 ms | 1.7 ms |
| Busy room, 40 lines a second, main thread | 20.8% | 19.7% |
| The same on a slow phone | 34.9% | 30.2% |
| 200 private messages one by one, each | 0.6 ms | 0.5 ms |
| Tasks over 50 ms | none | none |

Reading frames is a small part of what the page does with them, so the
whole page is level. Firefox and Safari were not run through this
benchmark; it drives Chromium only.

Bytes for the same lines and cards:

| | JSON | Protobuf | JSON compressed | Protobuf compressed |
|---|---|---|---|---|
| A room line | 94.1 | 78.1 | 32.7 | 33.5 |
| A card | 103.3 | 73.2 | 20.1 | 17.9 |

Small frames go out uncompressed, so a busy room sends about 17% fewer
bytes. Big ones (the people list, history) are compressed, and there the
two are about equal.

Ideas for the reader, with what each did:

- **A reader function for each message, written at build time**: 10 to
  30% faster in every browser (the table above). Kept. It costs 26 KB of
  generated source that nobody edits, and a test fails when it is stale.
- **Finish a card in place** (set `kind` and `role` on the object that
  was read, not on a new one): a card is 5 to 9% faster in every browser
  (Chromium 440 to 400 ns, Firefox 640 to 595, WebKit 455 to 435). Kept.
  The card keeps its `flags` number, which nothing reads.
- **Build short text with one `String.fromCharCode.apply` call** in
  place of adding one letter at a time: much slower everywhere (a card
  in Firefox 775 ns to 1,930 ns). Reverted.
- **Hand text over 16 bytes to `TextDecoder`** (the limit is 48): 0 to
  3% either way, inside the noise. Left at 48.

The table reader stays for the tests and tools, which read frames
without the page's finishing steps, and for writing commands.

### The whole server (3,000 people, one Go thread, this Mac)

Two runs each, taken in turn (`scratchpad/gc/trial.sh`): 100 people
talking, 147,000 frames a second going out.

| | JSON, run 1 | JSON, run 2 | Protobuf, run 1 | Protobuf, run 2 |
|---|---|---|---|---|
| Server CPU for the run | 27.2 s | 27.5 s | 25.8 s | 25.6 s |
| CPU samples in 30 s | 8.92 s | 8.85 s | 8.77 s | 8.67 s |
| Memory at the end | 125 MB | 133 MB | 136 MB | 126 MB |
| Round trip, half of lines | 28.6 ms | 28.7 ms | 29.1 ms | 29.7 ms |
| Round trip, 99 in 100 | 62.0 ms | 62.1 ms | 62.1 ms | 61.6 ms |
| Collector runs | 16 | 15 | 15 | 15 |

Protobuf used 2 to 6% less CPU. Do not read much into it: the same
trial on the same code, run earlier in the day, differed by more than
that (24.7 s to 27.5 s). The honest reading is "no worse, maybe a
little better". The write call is 87 to 92% of the server's CPU in every
run, before and after; no frame format changes that.

The trial itself reports 100 of 3,571 lines lost in every run, JSON and
protobuf alike, and in the runs from before either change. That is how
this trial counts at this size, not something the change did.

**Not proven:** that one core still holds 32,000 people. That number
was taken on Linux with JSON frames. Nothing measured here suggests it
dropped, but it has not been run again (docs/todo.md).

### What else changed with it

- A tab from before the change is told to reload (SPEC.md, Wire
  version). It could not read one frame.
- One schema file (`internal/wire/schema.go`) writes `proto/drift.proto`
  and the page's schema. A test fails if either is stale.
- Both readers, Go's and the page's, are tested against one file of the
  server's real bytes (`internal/chat/testdata/wire_frames.json`), and
  both are fed cut-off and random bytes.
- A bug this found in the new reader (F210): `at += varint()` in
  JavaScript adds to the old value of `at`, so every skip landed short.
