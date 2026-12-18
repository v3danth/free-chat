# Logging: lines are collected and written together

Date: 2026-12-18. Code: `internal/logbatch`. Benchmark:
`go test -run xxx -bench LogLine -cpu 1,8 -count 5 ./internal/logbatch`.

## The problem

Every log line was written by itself: one line, one `write` system call.
System calls are where the server spends most of its CPU.

## The rules that must not break

- No log line is lost on a clean stop or on a failed start.
- Lines are never cut or mixed into one another.
- The log looks the same as before (same format).
- Memory is bounded: a burst of lines cannot grow the buffer without end.

## What was measured

One `slog.Info` line with three fields, written to a real file. Apple M1,
Go 1.27.4, 5 runs each. Lower is better.

| Way of writing | 1 core | 8 cores | Memory per line |
| --- | --- | --- | --- |
| Each line its own write (before) | about 3,000 ns | about 4,100 ns | 0 |
| **Batched (chosen)** | about 630 ns | about 400 ns | 0 |
| A queue and one writer goroutine | about 670 ns | about 650 ns | 80 bytes, 1 allocation |
| No output at all (the floor) | about 430 ns | about 120 ns | 0 |

Batched is about 5 times faster than before on one core and about 10
times on eight. Most of what is left is the cost of making the line, not
of writing it.

The queue lost: each line must be copied to cross the channel (one
allocation), and on many cores the channel itself is the slow part.

## How it works

- A line is added to a buffer in memory.
- The buffer is written when 100 ms have passed since its first line, or
  when it holds 32 KB, whichever comes first.
- The timer is set only when a line arrives. An idle server does not
  wake up for logging.
- `main` flushes the buffer on every way out, a failed start included.

## The trade-off

If the process crashes or is killed with `kill -9`, the lines of the last
100 ms are lost. Go prints a crash (panic) report straight to the
terminal, not through this buffer, so the crash report itself is never
lost.

## How much it helps the real server

Very little today, and that is good news: the server logs about 15 lines
at start and almost nothing after. It does not log per message or per
request. This change matters only if logging grows (for example a line
per sign-up under a flood). It was done because the owner asked for it
and it costs little to keep: one small package, no new setting.

## Tried and not kept

- A queue with one writer goroutine: slower and it allocates (table above).
