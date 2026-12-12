# Size constants checked against Go's memory sizes (2026-12-12)

The question: should every limit and size in Drift be a power of 2, so
memory is used better? The short answer is no. It matters only for numbers
that size a piece of memory. Those were checked here, and one real waste
was found and fixed.

## How Go hands out memory

Go gives out memory in fixed sizes: 8, 16, 32, 48, 64 bytes and so on up
to 32 KB, then in whole 8 KB pages. A request between two sizes gets the
next size up, and the rest is wasted. A power of 2 is always one of the
sizes. So the rule is only for buffers: ask for a size Go has.

## What was checked

| Thing | Size | Go gives | Wasted |
|---|---|---|---|
| `chat.Client` (one per person) | 760 bytes | 768 | 8 bytes |
| `fanout.Conn` (one per person) | 256 bytes | 256 | 0 |
| A queued frame (`fanout.item`) | 32 bytes | 32 | 0 |
| WebSocket read buffer | 1 KB | 1 KB | 0 |
| WebSocket write buffer (from a pool) | 16 KB | 16 KB | 0 |
| Epoll reader's buffer (one for all) | 64 KB | 64 KB | 0 |
| The goroutine path's send queue, 256 frames | 6,144 bytes | 6,144 | 0 |

Every one of them already fits. The rest of the numbers in the code
(rate limits, name length 32, last 20 lines, batch sizes, `CAPACITY_USERS`)
are only compared against. They size no memory, so 16,000 and 16,384 act
the same. They stay as the product needs them.

## Message length stays at 1,000

`MESSAGE_MAX_LENGTH` is 1,000 characters. Making it 256 or 1,024 saves no
memory: a message takes the memory of its own length, not of the limit. A
lower limit would only cut off long messages. The frame limit of 16 KB
already covers the longest message (1,000 characters is at most 4,000
bytes).

## The waste that was found (F156)

Every join made a send queue for the old goroutine path: 6,144 bytes plus
a small wake-up channel. On the shared sender's path, which is the one in
use, the queue was dropped right after. It was most of what a join
allocated.

`BenchmarkNewClient`, same machine, three runs each:

| | Before | After |
|---|---|---|
| Memory for one join | 8,532 bytes, 26 allocations | 1,776 bytes, 23 allocations |
| Time | 2,166 ns | 1,630 ns |

The queue is now made only when a socket stays on the goroutine path
(`Client.queueOwnFrames`). This is less work for the garbage collector
during a join ramp, which is where the server is closest to its limit. It
is not standing memory: the old queue was already freed at the next
collection. The capacity test was not run again for this.

## The database: no fixed sizes

The same idea was asked for the database: make every row and column a
fixed size. In SQLite this does not help, and it cannot really be done.

- SQLite stores each value in only the bytes it needs. A small number
  takes 1 byte, a short name takes its own length. A fixed size would
  make rows bigger, so fewer fit on a page and reads get slower.
- `VARCHAR(1000)` in the schema is a note for people. SQLite does not
  reserve 1,000 bytes; the limit is checked in Go.
- The one power of 2 that matters is the page size, and it is already
  4,096 bytes, the same as the disk's block. The cache is 64 MB and the
  log is cleaned every 4,096 pages (`internal/database/sqlite.go`).
- Chats are kept in memory only, so the database is not on the path of a
  message at all.

What makes a database faster here is already in place: one round trip,
not many; an index on what is filtered; prepared statements; batched
writes ([database-indexes.md](database-indexes.md)).

## A correction

An earlier answer in chat said io_uring would be the next thing to try for
sends. It was already tried: `SEND_MODE=ring` measured within about 7% of
plain writes and did worse under overload ([README.md](README.md), "What
we learned"). So it is not a next step.

## Proof

The benchmarks behind this page are in `internal/sizebench`, and their
numbers are in [os-concepts-2026-12-12.md](os-concepts-2026-12-12.md),
section 1.
