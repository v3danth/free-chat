# OS and kernel ideas for speed: what we learnt (2026-12-12)

This page lists every operating system idea we looked at for Drift on
2026-12-12: what it is, where Drift stands, what was measured, and what is
still to test. The owner's rule for this work: keep anything that wins,
even 1 to 2%. Leave out kTLS; the host does TLS.

Words used here:

- **Measured** means a benchmark or load trial in this repo gave the
  number.
- **Expected** means a guess from how the thing works. It is not a result.
- **Cannot test here** means the test machine (a Linux VM on a laptop,
  loopback network) cannot show it. It needs a real server.

Where the time goes today, from earlier trials: at 16,000 people on one
core, 50 to 70% of the CPU is the kernel sending data, and 3 to 6% is Go's
garbage collector ([README.md](README.md)).

## 1. Measured today

The benchmarks are in `internal/sizebench`. Run them with
`go test ./internal/sizebench/ -run xxx -bench . -benchmem`.

### Memory sizes

Go hands out memory in fixed sizes. A power of 2 is always one of them.
One byte over costs the next size up.

| Asked for | Go gave | Wasted |
|---|---|---|
| 1,000 or 1,024 bytes | 1,024 | 0 |
| 1,025 | 1,152 | 12% |
| 4,097 | 4,864 | 19% |
| 16,385 | 18,432 | 12% |
| 32,769 | 40,960 | 25% |

So: size buffers at, or just under, a size Go has. Drift's buffers
already do ([size-constants-2026-12-12.md](size-constants-2026-12-12.md)).

### Limits are only compared

A rate limit of 30 or 32, 16,000 or 16,384: 59 to 60 ns each, no memory.
The value of a limit changes nothing. Pick it for the product.

### A queue that wraps

Reading a queue by position: 2.4 ns with a power-of-2 size (a bit mask),
5.2 ns otherwise (a division), when the size is not known at build time.
This matters only on a path that runs millions of times a second.

### The database

| | Rows as they are | Every row padded to one size |
|---|---|---|
| Disk for each row | 64 bytes | 228 bytes |
| Read one row by id | 2,315 ns | 2,397 ns |
| Read all 50,000 rows | 2.96 ms | 5.23 ms |

Fixed-size rows make SQLite bigger and slower. SQLite refuses a page size
that is not a power of 2 (a test proves it). On the Mac, 16 KB pages read
one row about 15% faster than 4 KB ones (2,420 against 2,860 ns); the Mac
uses 16 KB memory pages. This is not yet measured on Linux, and the
database is not on a message's path.

### CPU cache

- **Data kept close together.** Reading one flag for each of 16,000
  people: 24.4 µs when the records are spread over memory, 16.7 µs when
  the flags are packed together. That is 8 µs saved for each pass of the
  sender. One write to a socket costs about a thousand times more than
  one of these reads, so this is small.
- **Two counters on one cache line** (false sharing): 7.2 ns apart, 33.6
  ns on the same line, when two cores write at once. On one core it is
  the same (13.9 ns). Drift runs on one core, so this does not apply yet.
  It will with a second core.

### TLB (the processor's map of memory)

Touching memory at random: 6.8 ns inside 1 MB, 13.6 ns inside 64 MB, 15.9
ns inside 1 GB (Linux VM). With 2 MB pages in place of 4 KB pages, the 1 GB
case took 14.0 ns, about 12% less. Drift's heap at 16,000 people is about
1.4 GB, so this is worth a real trial (section 3).

### A fix that came out of this

A join made a 6 KB queue and dropped it at once. Fixed: a join now takes
1,776 bytes, not 8,532 (finding F156).

## 2. What Drift already has

| Idea | In Drift |
|---|---|
| epoll | Go uses it for every socket. Our own reader is on the `epoll-reader` branch: a draw, so off |
| io_uring for sending | Built (`SEND_MODE=ring`, the owner's `gouring` library). On 2026-12-03 it tied plain writes in steady state and lost under overload, so plain writes are the default. On 2026-12-12 it used 4.5% less CPU in steady state (see Results) |
| Batched writes | One shared sender; each person's messages joined into one write |
| File limits, accept queue | Raised (`deploy/sysctl.conf`, `deploy/drift.service`) |
| Heap cap | `MEMORY_LIMIT_MB`; 16,000 people held at 1.43 GB |
| Grouped database commits | WAL, `synchronous=NORMAL`, checkpoints off the hot path |

## 3. To test, in this order

Each one gets a load trial or a benchmark, before and after. What wins
goes in; what does not is written down here with its number.

| # | Idea | What it is | Expected | Works on a hosted plan |
|---|---|---|---|---|
| 1 | Huge pages | 2 MB memory pages, so the TLB covers more | a few % | no |
| 2 | Profile-guided build (PGO) | the compiler is given a CPU profile from real load | 2 to 10% of Drift's own code | yes |
| 3 | Socket buffer sizes | less kernel memory for each connection | memory, not CPU | yes |
| 4 | Unsent-data limit (`TCP_NOTSENT_LOWAT`) | the kernel holds less unsent data for each socket | memory, fewer wake-ups | yes |
| 5 | TCP keepalive off | the app already pings; one check may be enough | tiny | yes |
| 6 | Send paths side by side | plain write, `writev`, `MSG_ZEROCOPY`, ring send, ring with registered sockets, ring zero-copy (`SEND_ZC`), ring with thread-pinned flags; at 300 bytes and at 16 KB | zero-copy loses at chat sizes | yes |
| 7 | Multishot receive with provided buffers | one io_uring request keeps giving reads; idle sockets hold no buffer | the best hope on the read side; the most work | yes |
| 8 | Multishot accept | one request accepts every new connection | small, on joins | yes |
| 9 | Cache layout of the sender's records | keep what a pass reads close together | under 1% (see section 1) | yes |
| 10 | Hot paths | profile read, parse and join; remove small wastes | a few % | yes |
| 11 | Fewer clock reads | `time.Now` on a hot path | the profile will say | yes |
| 12 | Memory locked in place (`mlock`) | the kernel cannot page the server out | steadier, not faster | no |
| 13 | Pressure stall information (PSI) | the kernel says how long tasks waited | a better overload signal | no |
| 14 | Safety settings | no swap, a hard memory cap, killed last, CPU pinning | safety | no |
| 15 | `sendfile` for static files | the kernel sends the file without copying it into the server | 30 to 40% of a static request from 16 KB up | yes |

### 3b. More socket ideas (asked on 2026-12-12)

A second pass over system calls, socket options and kernel settings for
sockets alone. Two facts decide what is worth testing:

- **Drift's sockets end at the proxy.** In production HAProxy (or Render)
  holds the connection to the phone, and Drift's socket is the short hop
  to the proxy. So an option on Drift's socket changes memory and CPU on
  the box, not how the phone's network behaves. Network behaviour (loss,
  dead phones, slow start) is set by kernel settings, which cover the
  proxy too on our own box.
- **On the test machine the client is on loopback.** The kernel does the
  client's receive work inside the server's `write` call, so a send looks
  dearer here than on a real network card. The capacity numbers are on
  the safe side for that reason.

To test (each is a setting, off by default, kept if it wins):

| # | Idea | What it is | Expected |
|---|---|---|---|
| 16 | Nagle on (`TCP_NODELAY` off) | the kernel may join small frames into one packet while the last one is unanswered | fewer packets; adds delay, so likely no |
| 17 | Auto-corking off (`tcp_autocorking=0`) | the kernel stops holding small writes back to merge them | either way; one setting |
| 18 | `TCP_DEFER_ACCEPT` on the listener | the server is woken for a new connection only when its request has arrived | one wake-up less for each join |
| 19 | Close with a reset (`SO_LINGER` 0) when dropping a slow or dead socket | its kernel memory is freed at once, not after timeouts | memory under overload |
| 20 | Pin the sender to one core (`sched_setaffinity`) | the sender's thread stays on a warm cache | 2 cores only |
| 21 | io_uring `SQPOLL` | a kernel thread picks up sends, so no system call to hand them over | 2 cores only: it burns a core |
| 22 | io_uring `DEFER_TASKRUN` and `SINGLE_ISSUER` | completions run only when the sender asks | a few % of ring mode |
| 23 | io_uring registered ring | the kernel skips a file lookup on every call | 1% of ring mode |
| 24 | io_uring `SEND_ZC` | zero-copy send through the ring | loses at chat sizes, like `MSG_ZEROCOPY` |
| 25 | `TCP_CORK` or `MSG_MORE` for static files | header and file leave as one packet train | static files only |
| 26 | Buffer sizes by kernel setting (`tcp_wmem`, `tcp_rmem`) | the same as item 3 with no system call for each join | saves 2 calls a join; not testable here, the rig shares the kernel |
| 27 | Reads without the wasted call | Go reads until the kernel says "nothing left", so each message costs two `read` calls; `TCP_INQ` or reading only on readiness saves one | under 1%: reads are 1.1% of CPU |

Looked at and left out, with the reason:

| Idea | Why not |
|---|---|
| `sendmmsg`, `recvmmsg` | UDP only; for TCP the batch across sockets is io_uring |
| `TCP_FASTOPEN` | browsers do not use it |
| `TCP_QUICKACK` | changes when the kernel answers; nothing to gain with a local proxy |
| `SO_BUSY_POLL`, epoll busy poll, NAPI settings | spin a core, and need a real network card |
| `SO_RCVLOWAT` | chat frames are tiny; nothing to hold back for |
| `SO_REUSEPORT`, `SO_INCOMING_CPU`, `EPOLLEXCLUSIVE` | for more than one core; they go with "one sender for each core" |
| `TCP_INFO`, `SIOCOUTQ` | ask the kernel how a socket is doing: a system call each, and a full queue already tells Drift |
| `SO_MAX_PACING_RATE`, `SO_PRIORITY`, `IP_TOS` | traffic shaping; chat does not need it |
| `TCP_REPAIR`, passing sockets to a new process | keeps connections over a restart; the chat state is in memory, so it does not help yet |
| eBPF socket maps, AF_XDP | a different server design |
| io_uring zero-copy receive | needs network card support; clients send little |

For a real network (settings in `deploy/sysctl.conf`, marked "not
measured", in addition to section 4): `tcp_retries2=8` drops a dead phone
after about 100 seconds, not 15 minutes; `tcp_thin_linear_timeouts=1`
resends sooner on a chat-thin stream; `tcp_fin_timeout` and
`tcp_max_orphans` bound what closing sockets hold.

## 4. Real, but cannot test here

These go into `deploy/` marked "not measured".

| Idea | Why it matters for chat |
|---|---|
| `tcp_slow_start_after_idle=0` | chat sockets sit idle; by default TCP slows down again after each pause |
| BBR with the `fq` queue | better on lossy mobile networks |
| MTU probing | no stalls on networks with small packets |
| `TCP_USER_TIMEOUT` | the kernel drops a dead peer after a set time |
| Connection tracking (conntrack) | a firewall table that fills at tens of thousands of connections |
| 16 KB kernel pages on ARM | four times the TLB reach with no huge pages |
| CPU governor and sleep states | a core that naps wakes slowly |
| `tcp_mem`, orphan limits | global TCP memory caps |
| Zero-copy gain | loopback copies anyway, so only its cost shows here |

## 5. For later, or not at all

- **More cores:** `SO_REUSEPORT` listeners, steering interrupts to cores
  (RPS, RFS), keeping counters on their own cache lines.
- **Restarts:** systemd socket activation keeps the listening socket open
  over a restart ([todo.md](../todo.md), section 9).
- **Not worth it:** `splice` (`sendfile` is now item 15, on trial), busy polling (burns the one core), AF_XDP and DPDK (not for
  TCP chat), disk tuning (the database is off the message path).
- **Do not do:** turning off the CPU's security mitigations. It makes
  system calls cheaper and the server less safe.

## 6. Rust and Go together

Asked on 2026-12-12. It can be done, and it is not worth it now: the time
is in the kernel, and Rust makes the same system calls. It would take back
the 3 to 6% of garbage collection and a little more. It makes sense only
if a profile shows Drift's own code, not the kernel, as the top cost.

## Results

Filled in as each test finishes.

### Where the CPU goes (24,000 people, one core, 2026-12-12)

From two minutes of CPU profile during a trial; the server used half a
core.

| Work | Share of the server's CPU |
|---|---|
| The sender's pass, in all | 91% |
| of that, the kernel's write calls | 75% |
| of that, Drift's own work in the pass | about 15% |
| Memory allocation | 2.8% |
| Compression | about 1.2% |
| Reading and handling incoming messages, with JSON parsing | about 1.1% |
| JSON encoding, all of it | 0.78% |

So the place to look in Drift's own code is the 15% inside the pass.

### JSON or protobuf (asked on 2026-12-12)

Stay with JSON. All JSON work is under 1.5% of the CPU. In the browser
`JSON.parse` is built in and fast, while protobuf needs a library of 20 to
70 KB (the whole bundle is 140 KB) and decodes in JavaScript. A room
message is encoded once for the whole room, not once for each listener.

Protobuf was then built and timed on request: faster on the server (55 ns
against 162 ns to write a room message), slower in Safari, and no smaller
once compressed ([protobuf-2026-12-12.md](protobuf-2026-12-12.md)).

What was done instead: the room message is written by hand, with no
reflection, into one buffer (finding F157). A room message went from 21
allocations to 6, and from 1,529 to 1,393 bytes. The bytes on the wire are
the same.

### Allocations on the hot paths (2026-12-12)

| Path | Runs | Allocations |
|---|---|---|
| Fan-out to listeners (topic) | for each listener | 3 for a message to 2,000 listeners |
| Word filter, clean line | for each message | 0 |
| Presence flush, 16,000 online | once a second | 157 |
| Room message | for each message | 6 (was 21) |
| Parse a command | for each message | 2 |
| Private message spam checks | for each message | 6 |
| Join: the client record | for each arrival | 23, 1,776 bytes (was 26, 8,532) |
| Join: the hello, 1,000 online | for each arrival | 17, 84 KB |

### One, two and four cores: the baseline (2026-12-12)

The same trial as always (people join at 100 a second, then stay 90
seconds), with the server held to 1, 2 or 4 cores of the 7-core test
machine and the load generator on the rest. Code: commit `33318b5`.

| Server | Memory limit | People | Result | p99 delay |
|---|---|---|---|---|
| 1 core | 1,400 MB | 28,000 | pass | 400 ms |
| 2 cores | 2,800 MB | 32,000 | pass | 485 ms |
| 2 cores | 2,800 MB | 44,000 | pass, twice | 1,204 and 1,288 ms |
| 2 cores | 2,800 MB | 48,000 | fail, twice | - |
| 4 cores | 4,200 MB | 44,000, 48,000, 60,000 | not a fair test | - |

What this says:

- **A second core adds 57%, not 100%.** One sender thread does 82% of the
  server's work, and one thread can use one core. The second core takes
  only the joins, the reads and the garbage collector off it. At 44,000
  people the whole server used 91% of one core while people stayed, and
  up to 124% while they joined.
- **Where 2 cores give way.** At 48,000 the failure came at about 47,000
  people, near the end of the join ramp: the sender fell behind, memory
  rose from 2.0 GB past the 2.8 GB limit, and 41,516 people were dropped
  together. Joins cost more the more people are online.
- **Four cores cannot be measured on this machine.** With 4 cores for the
  server, 3 are left for the load generator, and it needs more: it used
  470% of a core to bring 44,000 people in. In the 4-core run it sat at
  290 to 296% of its 3 cores from 39,000 people on, while the server used
  only 105% of its 4. The generator gave way, not the server.
- **What to expect from 4 cores:** about what 2 cores give, since the
  sender cannot use them.

**The change that would make cores count:** one sender for each core,
with people split between them. Not built. It is a design change to
`internal/fanout` (931 lines), not a setting, and it needs a bigger test
machine to prove.

Every item below is screened on 1 core. A winner is then run again on 2
cores. No item is run on 4 cores, for the reason above.

### Ways to send (2026-12-12)

`BenchmarkSendPath` in `internal/fanout` (Linux only): 1,000 sockets on
the test machine, each sent one frame a round, with a reader draining
them. The number is CPU time for one send, in nanoseconds, mean of three.

| Way | 300 B | 4 KB | 16 KB | 40 KB | 140 KB |
|---|---|---|---|---|---|
| `write` of a ready buffer (today) | 1,250 | 1,704 | 2,555 | 3,507 | 9,515 |
| join the parts, then `write` | 1,209 | 1,776 | 2,835 | 4,255 | 12,286 |
| `writev` of the parts | 1,204 | 1,697 | 2,757 | 3,808 | 9,714 |
| `MSG_ZEROCOPY` | 1,654 | 2,093 | 3,380 | 5,125 | 13,886 |
| `sendfile` from a file | 1,269 | 1,431 | 1,778 | 2,184 | 5,669 |
| io_uring | 1,031 | 1,513 | - | - | - |
| io_uring, registered sockets | 1,056 | 1,585 | - | - | - |

What it says:

- **A room frame is about 300 bytes, and there the copy is not the cost.**
  A 300-byte send costs 1,250 ns and a 4 KB one 1,704 ns: thirteen times
  the bytes for a third more time. The time is the trip into the kernel
  and through TCP, so nothing that only saves the copy can help chat.
- **`MSG_ZEROCOPY`: slower at every size, 32 to 46%.** Not used. One
  caution: these sockets are on loopback, where the kernel copies anyway,
  so the big sizes are not a fair test of it. The small sizes are, and
  small is what Drift sends.
- **`writev`: no gain on small frames**, 11% better than joining at 40 KB.
  Drift writes one ready buffer, which is as good or better. Not used.
- **`sendfile`: 30 to 40% less CPU from 16 KB up.** That is the static
  files (the app's script is 39 KB gzipped). Worth a trial, but small: a
  visitor loads those files once and the browser keeps them for a year.
  Drift serves them from memory today, so this means keeping them as
  files too.
- **io_uring: 11 to 17% less CPU for each send.** It is already in Drift
  (`SEND_MODE=ring`), and whole-server trials on 2026-12-03 put it within
  7% of plain writes and worse under overload. The new whole-server trial
  is below: 4.5% less CPU.
- **Registered sockets with io_uring: no gain** (2 to 5% worse). Not used.

### `sendfile` for static files: no gain (2026-12-12)

The bare call won from 16 KB up (table above). A real request is more
than the call: `sendfile` needs its own open file (taken from a pool) and
a seek, and the header goes out on its own. `BenchmarkServeStaticFile` in
`internal/httpx` is the whole request through `net/http`, CPU time in
nanoseconds, mean of four on one core:

| File size | From memory (today) | `sendfile` | |
|---|---|---|---|
| 4 KB | 8,962 | 10,168 | 13% worse |
| 16 KB | 9,997 | 11,078 | 11% worse |
| 39 KB (the app's script, gzipped) | 12,691 | 12,822 | 1% worse |
| 140 KB | 23,369 | 22,754 | 3% better |

Two cores gave the same picture (6% better at 140 KB). Drift's biggest
static file is the 39 KB script, so there is nothing to win: files stay
in memory. Static files over 2 MB already leave through
`http.ServeFile`, which uses `sendfile`. `TCP_CORK` for static files
(item 25) is dropped with it.

One place was left where it could pay: photos and voice notes (built on 2026-12-18, see README.md, "Zero copy, asked again"),
which are 100 KB and up and were read into memory and written out
(`internal/media`).

### Socket buffers, unsent limit, keepalive: no gain (2026-12-12)

24,000 people, one core, three rounds each, in turn. CPU-seconds for the
whole trial:

| Setting | Round 1 | Round 2 | Round 3 | Mean |
|---|---|---|---|---|
| as it is | 144.5 | 143.8 | 149.2 | 145.8 |
| `SOCKET_SEND_BUFFER=32768`, `SOCKET_RECV_BUFFER=4096` | 145.2 | 144.6 | 153.2 | 147.7 |
| `SOCKET_NOTSENT_LOWAT=16384` | 145.8 | 150.1 | 148.1 | 148.0 |
| `SOCKET_KEEPALIVE=false` | 146.9 | 149.0 | 145.1 | 147.0 |

Every run: nobody dropped, 0.27% failed, p99 316 to 363 ms.

- **No setting is better than leaving the socket alone.** Each mean is
  1% worse, which is inside the spread of the baseline itself (143.8 to
  149.2, 3.7%). All three stay off.
- **No memory to win either.** The kernel held 0.0 MB in the server's
  socket queues in every run: the sender drains them, so there is nothing
  for a smaller buffer to save while clients keep up. Smaller buffers
  would matter only with many slow clients, and there Drift's own cap
  (`MaxPending`) already drops them.
- **What this trial cannot see.** Two runs of the same build differ by up
  to 3.7%. A 1 to 2% gain needs a benchmark of the one thing changed (as
  for the send paths), not a whole-server trial. That is the rule from
  here on: small ideas are judged by a benchmark, and only a winner gets
  whole-server rounds.

### Huge pages: 2.4% less CPU (2026-12-12)

The setting is the kernel's `transparent_hugepage/enabled`: `madvise`
(the Ubuntu default, which gives Drift normal 4 KB pages) or `always`
(2 MB pages wherever the kernel can).

The first two tries were not fair: one pair had no profiler on one side,
and benchmarks ran on the laptop during the other. They are dropped. The
fair rerun: 24,000 people, one core, three rounds, the two settings taking
turns, nothing else running.

| Round | Normal pages, CPU s | Huge pages, CPU s | Normal, peak memory | Huge, peak memory |
|---|---|---|---|---|
| 1 | 145.6 | 142.6 | 819 MB | 865 MB |
| 2 | 145.8 | 142.8 | 811 MB | 839 MB |
| 3 | 147.4 | 142.9 | 965 MB | 1,084 MB |
| Mean | 146.3 | 142.8 | | |

- **CPU: 2.4% less**, and huge pages won all three rounds. The three
  huge-page runs are within 0.3 seconds of each other, so this is the one
  whole-server result today that stands clear of the noise.
- **Memory: 28 to 119 MB more at the peak.** The kernel hands out 2 MB at
  a time, so partly used pages cost more.
- Message round trip: the same (p50 131 to 134 ms, p99 312 to 323 ms).
  Nothing dropped in any run.

**Decision: a gain, kept as a server setting, not code.** It is set in
`deploy/drift.service`. On the smallest box, where memory runs out before
CPU, take that line out. On two cores the gain did not show: see "Huge
pages and io_uring on two cores" below.

### Profile-guided build (PGO): no gain seen (2026-12-12)

The compiler was given a CPU profile taken from the server under this
same load (a 55 KB `default.pgo`), and the server was built with it.
24,000 people, one core, three rounds, taking turns.

| Round | Normal build, CPU s | PGO build, CPU s |
|---|---|---|
| 1 | 146.8 | 145.7 |
| 2 | 145.1 | 144.0 |
| 3 | 144.6 | 144.6 |
| Mean | 145.5 | 144.8 |

- 0.5% less on average, which is inside the noise (same builds differ by
  up to 3.7%). Round trip and drops are the same.
- Why so small: PGO only speeds up Drift's own Go code. About 75% of the
  CPU is the kernel's write calls, which no compiler setting touches.
- **Decision: adopted, the owner's choice** ("any gain is a good gain",
  2026-12-12). The profile is `cmd/server/default.pgo`; `go build` uses
  it by itself. It did no harm, and it will matter more when the kernel's
  share goes down.
- **To refresh it** after the hot code changes: run the server under
  load with `PPROF_ADDR` set, then
  `curl -o cmd/server/default.pgo "http://$PPROF_ADDR/debug/pprof/profile?seconds=30"`.
  A stale profile is safe: the compiler ignores what no longer matches.

### io_uring for the sender, whole server: 4.5% less CPU (2026-12-12)

`SEND_MODE=ring` makes the sender hand all its sends to the kernel in one
call per pass (io_uring), in place of one `write` call per socket.
24,000 people, one core, three rounds, taking turns.

| Round | `write` calls, CPU s | io_uring, CPU s |
|---|---|---|
| 1 | 144.2 | 137.9 |
| 2 | 145.4 | 138.8 |
| 3 | 145.2 | 138.4 |
| Mean | 144.9 | 138.4 |

- **CPU: 4.5% less**, and io_uring won all three rounds by 6 to 7
  seconds. That is past the 3.7% noise line.
- It fits the send-path benchmark above, where one io_uring send cost
  11 to 18% less than one `write`. Sends are not the whole of the CPU, so
  the whole server gains less.
- Round trip: the same (p50 130 to 133 ms, p99 314 to 324 ms). Nothing
  dropped.
- Peak memory moved between 826 and 1,443 MB with no pattern, on both
  sides. Not a cost that can be pinned on io_uring from these runs.

**Decision: a gain, but the default stays `writes` for now.** io_uring
needs Linux 5.11 or newer, and many container hosts block it. And this
trial is steady load only: on 2026-12-03 ring mode dropped people under
overload at 10,000, and that has not been tried again on today's code.
Still to do before it can be the default on a real server: an overload
run, the same pair on two cores, and the extra io_uring settings (items
21 to 24 in 3b), which now have a 4.5% base to build on.

### Nagle, auto-corking off, deferred accept: no gain (2026-12-12)

Three settings from list 3b. 24,000 people, one core, three rounds,
taking turns. CPU seconds for the whole run:

| Round | Normal | Nagle on (`SOCKET_NAGLE=true`) | Auto-corking off (`tcp_autocorking=0`) | Deferred accept (`LISTEN_DEFER_ACCEPT=3s`) |
|---|---|---|---|---|
| 1 | 143.9 | 144.3 | 144.8 | 146.9 |
| 2 | 147.7 | 145.5 | 144.8 | 147.9 |
| 3 | 144.4 | 144.8 | 145.4 | 146.7 |
| Mean | 145.3 | 144.9 | 145.0 | 147.2 |

- **Nagle on: no gain** (0.3% less, inside the noise). The sender already
  joins each person's messages into one write, so the kernel has nothing
  left to join.
- **Auto-corking off: no gain** (0.2% less, inside the noise), for the
  same reason.
- **Deferred accept: 1.3% more CPU**, higher in all three rounds, though
  still inside the noise. It cannot help here anyway: a browser sends its
  request right after connecting, so there is no early wake-up to save.
- Round trip and drops: the same in every run.

**Decision, the owner's choice on 2026-12-12: take what did not hurt.**

- Nagle is now on by default (`SOCKET_NAGLE=true`). The trial had the
  proxy's side on the same machine, as on our own box. Behind a proxy on
  another machine (Render) it is not measured: if messages feel late
  there, turn it off first.
- Auto-corking is off in `deploy/sysctl.conf`.
- Deferred accept stays off: it was worse in all three rounds.

### Sender pinned to one core, two cores: no gain (2026-12-12)

`SENDER_CORE=0` keeps the sender's thread on one core, so its data stays
in that core's cache. 44,000 people, two cores, 2.8 GB, three rounds,
taking turns.

| Round | Normal, CPU s | Pinned, CPU s | Note |
|---|---|---|---|
| 1 | 403.9 | 399.1 | both clean |
| 2 | 440.4 | 518.7 | both in trouble: normal had 87 slow messages and 31 failed connects; pinned went to 4.7 GB of memory and did not finish cleanly |
| 3 | 422.2 | 427.0 | both clean |

- In the two clean rounds pinning was 1.2% better, then 1.1% worse. That
  is noise.
- Round trip was no better pinned (p99 1,431 and 1,829 ms against 1,269
  and 1,596 ms).
- **44,000 on two cores is too close to the edge to compare anything.**
  The same normal build took 404, 440 and 422 CPU seconds. Two-core
  comparisons from here on use 36,000 people.

**Decision: stays off.** Go already keeps a busy thread where it is. The
setting stays in the code for the day there is one sender for each core,
where pinning each to its own core is the usual design.

### Huge pages and io_uring on two cores (2026-12-12)

36,000 people, two cores, 2.8 GB, three rounds, the builds taking turns.
CPU seconds for the whole run, lower is better.

| Round | Normal | Huge pages | io_uring |
|---|---|---|---|
| 1 | 337.2 | 302.0 | 292.6 |
| 2 | 315.1 | 313.9 | 297.9 |
| 3 | 313.4 | 329.9 | 298.4 |
| Mean | 321.9 | 315.3 | 296.3 |

- **io_uring: 8.0% less CPU**, and it won all three rounds. Its three
  runs are within 6 seconds of each other; the normal build's spread is
  24. Nothing dropped. The slowest round trips were also shorter (p99
  727 to 1,253 ms against 1,307 to 3,185 ms). The gain is bigger than
  the 4.5% on one core.
- **Huge pages: no clear gain on two cores.** It won round 1, tied round
  2 and lost round 3. In round 3 it also dropped 70 people and 101
  could not connect, the only run today that dropped anyone. One bad
  round in three is not proof that huge pages caused it, but it is not
  a win either.
- Peak memory moved between 1.7 and 2.8 GB for every build with no
  pattern, so this run says nothing about memory.

**Decision.** io_uring is the biggest gain found, on one core and on
two. It stays behind `SEND_MODE=ring` until the overload run is done,
because ring mode dropped people under overload on 2026-12-03. Huge
pages stay set in `deploy/drift.service` on every box: the owner's rule
(2026-12-12) is that a setting that wins any round is kept. The round
that dropped 70 people is still unexplained, so the next two-core run
should watch for it.

### Everything together, one core (2026-12-12)

24,000 people, one core, three rounds, the builds taking turns. "Before"
is the old build with the old settings. "All" is today's build with every
default changed today: the PGO build, Nagle on, auto-corking off, huge
pages. "All and io_uring" adds `SEND_MODE=ring`. CPU seconds, lower is
better.

| Round | Before | All | All and io_uring |
|---|---|---|---|
| 1 | 152.2 | 158.7 | 141.8 |
| 2 | 154.3 | 145.1 | 146.6 |
| 3 | 143.6 | 147.3 | 139.8 |
| Mean | 150.0 | 150.4 | 142.7 |

- **All and io_uring: 4.9% less CPU than before**, and it won all three
  rounds (6.8%, 5.0% and 2.6%). Nothing dropped in any run.
- **All, without io_uring: no gain to see.** It won round 2 by 6.0% and
  lost rounds 1 and 3 by 4.3% and 2.6%. The means are the same.
- **This trial was noisier than the others, and that is our doing.** The
  old build alone moved between 143.6 and 154.3, a spread of 7%, where
  earlier runs today spread under 4%. The laptop was not kept quiet:
  mockups were rendered and tests run on it while the trial ran. Round 1
  of "All" (158.7, with a slow tail of 1.4 s against 0.3 s elsewhere)
  looks disturbed. So the 0.3% difference between "Before" and "All"
  means nothing either way.

**Decision.** The four defaults stay, by the owner's rule (a setting that
wins a round is kept): each won rounds on its own, and together they
cost nothing that can be measured. The gain worth having is io_uring.
"All" runs again, three more rounds on a quiet laptop, as the base of
the next trial.

### The four other socket settings together, one core (2026-12-12)

The owner's rule is that a setting that beats or matches the old build
in even one round is used. Four settings had done that alone and were
still off: the unsent limit (16 KB), keepalive off, smaller socket
buffers (32 KB out, 4 KB in) and deferred accept (3 s). This trial turns
all four on at once, on top of "All" from the section above. 24,000
people, one core, three rounds, taking turns, on a quiet laptop. CPU
seconds, lower is better.

| Round | All | All and the four | All, the four and io_uring |
|---|---|---|---|
| 1 | 141.2 | 145.8 | 137.6 |
| 2 | 143.3 | 144.3 | 139.1 |
| 3 | 148.2 | 146.4 | 140.5 |
| Mean | 144.2 | 145.5 | 139.1 |

- **The four together: no gain.** They lost round 1 by 3.3% and round 2
  by 0.7%, and won round 3 by 1.2%. On average 0.9% more CPU, which is
  inside the spread of "All" itself (141.2 to 148.2).
- **With io_uring on top: 3.5% less CPU than "All"**, ahead in all three
  rounds.
- Nothing dropped in any run, and the round trip was the same (p50 129
  to 133 ms, p99 309 to 345 ms). Peak memory was 870 to 960 MB, with one
  run of "All" at 1,441 MB.
- "All" on a quiet laptop: 141.2, 143.3, 148.2. That is the clean rerun
  the section above asked for, and it sits a little under the old
  build's usual 144 to 147.

**Decision: on by default, by the owner's rule**, since they won a
round. This is not a measured gain: the mean is slightly worse. All four
can be turned back with `SOCKET_SEND_BUFFER=0`, `SOCKET_RECV_BUFFER=0`,
`SOCKET_NOTSENT_LOWAT=0`, `SOCKET_KEEPALIVE=true` and
`LISTEN_DEFER_ACCEPT=0`. The small receive buffer and the unsent limit
are the ones to turn back first if big frames or slow phones misbehave;
neither was tested with slow clients.


### Reruns on two cores (2026-12-14)

The two two-core questions left open above, run again on today's build:
36,000 people, two cores, 2.8 GB, three rounds, the builds taking turns,
the laptop kept quiet. CPU seconds, lower is better.

| Round | Normal | Sender pinned | Huge pages off (`madvise`) | Huge pages on (`always`) |
|---|---|---|---|---|
| 1 | 289.8 | 295.4 | 291.1 | 294.2 |
| 2 | 289.5 | 294.3 | 315.5 | 303.5 |
| 3 | 290.3 | 290.5 | 311.4 | 297.5 |
| Mean | 289.9 | 293.4 | 306.0 | 298.4 |

The first two columns are one trial and the last two another, so compare
within a pair only.

- **Sender pinned: 1.2% more CPU**, and it lost all three rounds (1.9%,
  1.7%, 0.1%). Round trips were the same (p99 584 to 609 ms against 570
  to 599). **Stays off**, as decided on 2026-12-12.
- **Huge pages: 2.5% less CPU.** They lost round 1 by 1.1% and won
  rounds 2 and 3 by 3.8% and 4.5%. The slowest round trips were shorter
  too (p99 655 to 717 ms against 592 to 872). They stay on, as set in
  `deploy/drift.service`.
- **Nobody dropped in any of the twelve runs.** The 70 people dropped in
  one huge-page round on 2026-12-12 did not happen again. Three people
  could not connect once, in a run without huge pages.

### io_uring under overload: not settled (2026-12-14)

The overload run that should decide whether `SEND_MODE=ring` becomes the
default did not give a fair answer:

- 44,000 people on one core (it holds 24,000 cleanly) ran the 8 GB test
  machine out of memory: the server took about 3 GB and the load
  generator 2.7 GB, and the kernel killed the load generator in four of
  the six runs.
- The two runs that finished both fell over: plain writes lost 40% of
  the crowd (17,593 dropped), io_uring 63% (28,534 dropped, slowest round
  trip 52 s). One run each is not a comparison, but it is the second
  time io_uring did worse under overload (the first was 2026-12-03).
- A second run overloaded by how fast people join: 30,000 people at 800
  a second, against 100 normally. It also ran out of memory, in three of
  six runs, this time from the load generator alone: under overload it
  grows to 3.7 GB, holding retries for everyone waiting.

| Run (30,000 joining fast, one core) | CPU s | Could not connect | Dropped | Failed | Slowest round trip |
|---|---|---|---|---|---|
| Plain writes, round 1 | 109.4 | 428 | 989 | 6% | 21 s |
| io_uring, round 1 | 135.7 | 2,107 | 22,759 | 78% | 33 s |
| io_uring, round 2 | 124.5 | 868 | 9,336 | 34% | 30 s |

The CPU column counts different work in each run (a dropped person costs
nothing more), so the failure columns are the ones to read.

**Decision: `SEND_MODE=ring` stays off.** In every overload run that
finished, on 2026-12-03 and today, io_uring lost far more people than
plain writes. Its 8% CPU gain is in steady load only, and a server is
judged by how it fails. Before it is tried again, two things must
change: the load generator must stop swelling under overload (the open
item "the load test should retry the way the app does",
docs/todo.md section 9), and the test machine needs more than 8 GB.
