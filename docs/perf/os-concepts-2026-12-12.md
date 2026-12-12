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
| io_uring for sending | Built (`SEND_MODE=ring`, the owner's `gouring` library). It ties plain writes in steady state and loses under overload, so plain writes are the default |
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
- **Not worth it:** `splice` and `sendfile` (files are served from
  memory), busy polling (burns the one core), AF_XDP and DPDK (not for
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

### Huge pages: not decided yet

Four trials at 24,000 people on one core. CPU seconds for the whole run:

| Round | Normal pages | Huge pages |
|---|---|---|
| 1 | 143.3 (no profiler attached, so not a fair pair) | 139.8 |
| 2 | 151.4 | 150.3 |

Two runs of the same setting differed by 7% (139.8 and 150.3). Benchmarks
were running on the laptop during round 2, and that is enough to hide a
1 to 2% effect. Rule from here on: nothing else runs on the laptop during
a trial, and each setting gets three rounds. Huge pages are queued again.
