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

## What was not tried, and why

| Technique | Why not |
|---|---|
| SIMD for the word filter | The filter looks each word up in a hash map: one lookup however long the list is. SIMD speeds up scanning bytes for many patterns at once, which this design does not do. And the filter is under 0.5% of the CPU |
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
