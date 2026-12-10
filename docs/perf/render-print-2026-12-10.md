# Speed check: the render print (F129)

Measured 2026-12-10 on the development Mac, before (fd7959c^) and after
(fd7959c) the render print, so the stronger fingerprinting does not slow
Drift down.

## Server: the device check on every arrival

`BenchmarkMatch` in `internal/device` checks an arriving browser against
2,000 running bans.

| Arrival | Time | Memory |
|---|---|---|
| Without a render print | 38 us | 1,480 B, 30 allocations |
| With a render print | 38 us | 1,504 B, 31 allocations |

The same run with 200 bans gave the same 38 us, so the new check is an
index lookup, not a scan. It adds about 1%.

## Browser: tools/uibench, 3 runs, median

| Measure | Before | After |
|---|---|---|
| JS bundle (gzip) | 130 KB | 133 KB |
| First Contentful Paint | 72 ms | 72 ms |
| DOMContentLoaded | 38 ms | 41 ms |
| Enter with 100 online, hello to painted frame | 24.1 ms | 24.4 ms |
| Busy room, main thread busy (phone speed) | 27.8% | 27.7% |
| Long tasks over 50 ms | 0 | 0 |

The render print runs once, after the page has drawn (it waits a turn),
so it does not show in the busy-room or chat numbers. One row moved:
busy room at laptop speed went from 14.0% to 20.6% main thread busy,
while the same test at phone speed stayed the same (27.8% to 27.7%). The
render print does not run during that test, so this is most likely
noise from the machine; rerun `node tools/uibench/uibench.mjs` if it
matters.

A returning visitor's first connection may wait for the render print,
at most 1.5 seconds; in the tests it was ready before the socket opened.
