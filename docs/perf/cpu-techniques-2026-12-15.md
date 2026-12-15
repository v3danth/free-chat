# CPU techniques: what a list of twelve was worth here (2026-12-15)

The owner sent a ranked list of twelve low-level techniques for fast
C++ (cache warming, compile-time dispatch, constexpr, loop unrolling,
short-circuiting, signed against unsigned, branch reduction, slow path
removal, SIMD, prefetching, lock-free code, inlining). This page says
what each one could do for Drift, what was tried, and the numbers.

## First, the profile

One core, 2 GB, 16,000 people, nobody dropped
(`raw-2026-12-15/profile-16k.txt`).

| Where the CPU goes | Share |
|---|---|
| The kernel's `write` call, one per person per pass | 70% |
| Making the frames to send (`fanout.(*Sender).encode`) | 8% |
| Joining: sign-in, the welcome, the database | about 10% |
| Garbage collection and memory | 3 to 4% |
| The word filter | under 0.5% (not among the 45 hottest functions) |

So Drift's own code is a small part. A technique that makes Drift's
code faster can win a few percent in all, not more.

## What was tried

Each one has a benchmark in the code, and a real run in the Linux VM:
the build before against the build after, 16,000 people on one core,
three rounds, taking turns.

| Idea | Technique | Small benchmark | Kept? |
|---|---|---|---|
| Look at the last batch first. In a room, one listener after another gets the same lines, so the sender compares with the batch it has just made before it hashes and looks in the map | short-circuiting | `BenchmarkRoomFanout/topic`: 129.7 to 96.5 microseconds for 2,000 listeners, 26% less. `BenchmarkEncodeSharedBatch`: 30% less | yes |
| Put what the sender reads for every listener at the front of a connection, in two cache lines, not four | cache | `BenchmarkRoomFanout/topic-16000`: a further 5% less. No change at 2,000, where everything fits in the cache anyway | yes |
| A two-letter check before walking the blocked phrases | branch reduction | `BenchmarkApply`: with 85 more built-in words and 18 phrases the filter costs the same as before them (1.6% more, inside the noise). Without the check, 18 phrases cost 9.5% more on a plain line | yes |

The real run, both sender changes together
(`raw-2026-12-15/memo-layout-ab.txt`):

| Round | CPU seconds before | after | CPU while holding, before | after |
|---|---|---|---|---|
| 1 | 95.4 | 89.2 | 31.1% | 30.1% |
| 2 | 92.8 | 92.4 | 30.6% | 29.2% |
| 3 | 86.5 | 81.3 | 28.4% | 26.7% |
| Mean | 91.6 | 87.6 | 30.0% | 28.7% |

The new build used less CPU in all three rounds: 4.3% less in all,
4.5% less while holding. Nobody was dropped in any run, and the trip
times are the same. The rounds differ from each other by more than the
gain, so read the pairs, not single numbers.

## Second round (2026-12-16)

The owner asked for every remaining spot in the profile. Five changes,
tested together (`raw-2026-12-15/sender4-ab.txt`):

| Spot | Share in the profile | Change |
|---|---|---|
| `lagging` made a new list after every send | 1.7% | The sender passes its own buffer (`laggingTopics`) |
| A listener of two rooms with news got both frames copied | 1.4% | The frames are joined once per pass for everyone who gets the same ones (`framesJob`, `joinedFrames`). `BenchmarkRoomFanout/two-topics`: 347 to 217 microseconds, 38% less, and 81% less memory per pass |
| A topic walked a map of its listeners every pass | 0.4% | A slice, with a map only to find a leaver. `BenchmarkRoomFanout/topic`: 17% less |
| `write` put an errno on the heap for every send | 0.4% | Only when a write fails (`errnoResult`) |
| The room-choices query was prepared again on every join | part of the join rush | Prepared once (`database.Stmts`) |

16,000 people, one core, three rounds, taking turns. Every run delivered
the same traffic and dropped nobody.

| Build | CPU seconds | CPU while holding | Peak memory | Trip, middle |
|---|---|---|---|---|
| Before (commit 937db49) | 87.0, 87.3, 87.5 | 29.4% | 608 MB | 110 ms |
| After | 77.3, 77.5, 76.7 | 24.4% | 508 MB | 83 ms |
| After, profile-guided build | 77.5, 76.3, 77.2 | 24.6% | 498 MB | 83 ms |

- After against before: 11.6% less CPU in all, 17% less while holding,
  100 MB less memory. It won every round.
- The profile-guided build (a `default.pgo` made from the new code's own
  profile) gave nothing, as on 2026-12-12. Not adopted.
- Careful with the trip time: listeners are now sent to in the order
  they joined, not in a random order, and the load tester's timed
  clients join early. Part of that drop may be the order, not speed.

A bug found on the way: a listener too far behind in one room is
dropped, and the frame made for it from its other room was taken back
while the pass still pointed the next listener at it. That listener got
nothing. Now the check runs before anything is made
(`TestADroppedSlowListenerDoesNotSpoilAFrameForOthers`, F191).

## The most one core holds (2026-12-16)

The new code, one core, the real server's 2 GB, people joining at 200 a
second, then a 90 second hold with everyone talking
(`raw-2026-12-15/capacity-1core-steps.txt` and
`capacity-1core-repeats.txt`). The three numbers in a cell are three
separate runs.

| People | Dropped | CPU while holding | Peak memory | Trip, middle | Trip, slowest 1% |
|---|---|---|---|---|---|
| 20,000 | 0 | 26% | 638 MB | 97 ms | 365 ms |
| 24,000 | 0 | 32% | 837 MB | 103 ms | 419 ms |
| 28,000 | 0, 0, 0 | 34%, 34%, 35% | about 1,000 MB | 112 ms | 467, 474, 487 ms |
| 32,000 | 0, 0, 0 | 38%, 39%, 39% | 1,157 to 1,753 MB | 126 ms | 849, 869, 898 ms |
| 36,000 | 0, 0, 0 (one failed connect in two runs) | 43%, 44%, 44% | 1,601 to 2,040 MB | 141 ms | 1,283, 1,284, 1,406 ms |
| 40,000 | broke | 92% | 2,033 MB | no result | no result |

- **Clean limit: 32,000 people.** Nobody dropped in three runs, and the
  slowest 1% of messages arrive in under a second.
- **36,000 holds but is past the edge:** nobody is dropped, the slowest
  1% take 1.3 to 1.4 seconds, a connect fails now and then, and memory
  touches the 2 GB cap.
- **At 40,000 the limit is memory, not CPU.** The server reached its
  2 GB cap, the CPU went to 92% (the garbage collector fighting the
  cap) and connects began to fail. At 36,000 the CPU was only 44%. The
  load generator was killed for memory later in the same run, so that
  step has no clean numbers.
- So the next gain in people per server is memory per person, not CPU:
  about 50 KB per person at 36,000.
- The first run at 32,000 had a slow tail of 1.3 seconds and 34 busy
  waits; the three repeats did not. One run proves little here.

The numbers before these two days: 24,000 was the last clean hold
measured (2026-12-12).

## What was not tried, and why

| Technique | Why not |
|---|---|
| SIMD for the word filter | The filter looks each word up in a hash map: one lookup however long the list is. SIMD speeds up scanning bytes for many patterns at once, which this design does not do. And the filter is under 0.5% of the CPU |
| Profile-guided build | Tried twice (2026-12-12 and 2026-12-16): no gain |
| Inlining | The compiler already inlines the small hot functions (`span`, `sameBatch`, `batchHash`, `settle`). The ones it refuses (`batchFrame`, `sharedJob`, `appendItems`) are several times over its size limit |
| Compile-time dispatch, constexpr | Go has no templates. Constants and lookup tables are already built once at start |
| Loop unrolling, signed against unsigned | The compiler's job; nothing in the profile points at a loop |
| Prefetching | Go has no public prefetch call. The layout change does the same job for the sender's pass |
| Lock-free | The hot counters are atomics already. The profile shows no time waiting for a lock on one core |
| Cache warming | The sender visits every listener every pass, so its data is warm already |

## What is left

The 70% in `write` is the kernel, not Drift. The ways to cut it are
the ones already measured: fewer writes per person (the batching
window) and io_uring, which lost under overload
([os-concepts-2026-12-12.md](os-concepts-2026-12-12.md)).
