# Protobuf for every socket frame (design, 2026-12-20)

The owner chose this on 2026-12-20, after seeing the numbers below.

## The problem

Every frame on the WebSocket is JSON text. The server writes it and the
page parses it. The owner wants protobuf on the socket, both ways, for
every frame, because the server encodes and reads protobuf faster.

## What was measured before the choice

From [protobuf-2026-12-12.md](../perf/protobuf-2026-12-12.md), run again
on 2026-12-20 (Apple M1, one core):

| | JSON today | Protobuf by hand |
|---|---|---|
| Server writes one room line | 175 ns | 58 ns |
| Server reads one chat command | 455 ns | 31 ns |
| Safari reads one room line | 163 ns | 233 ns (43% slower) |
| Chrome reads one room line | 271 ns | 215 ns |
| Bytes for one line, compressed in a frame of 20 | 27.3 | 27.1 |

The server gain is real but small: about 0.002% of a core at today's
chat rate, because 89% of the CPU is the `write` system call. Safari gets
slower. The owner chose to go ahead knowing this. The job of this design
is to make the change safe and to measure it honestly at the end.

## Rules that must not break

1. Nobody gets a frame they may not see. The privacy rules live above the
   encoder and do not change.
2. A frame is still encoded once for the whole room, and a card once for
   each change. No work moves into the loop that runs for each listener.
3. The server still holds 32,000 people on one core. The capacity trial
   is run again before this is called done.
4. The page's handlers read the same objects as today. Only the code
   that turns bytes into those objects changes.
5. A tab left open across the deploy must not sit there broken.

## The design

**One schema, in one place.** `internal/wire/schema.go` lists every
message and its fields: a number, the name the page uses, and a kind.
Everything else comes from it:

- `proto/drift.proto`, written by `go generate`, so any protobuf tool
  can read Drift's frames.
- `web/core/wire_schema.js`, written by `go generate`, for the page.
- `web/core/wire_reader.js`, also written by `go generate`: a reader
  function for each message. Added after the first measurements, when
  the reader that walks the table turned out slow in browsers.
- The server's encoders, which match its frame structs to the schema by
  the field names the structs already have.

A test fails if a generated file is stale, if a struct has a field the
schema lacks, or the other way round.

**On the wire.** A WebSocket message is now binary. It holds one or more
frames, each written as a protobuf field: the field number says which
frame it is (1 is a room line, 2 a presence notice, and so on) and the
bytes are that frame's message. So a whole WebSocket message is one valid
protobuf message (`Batch` in the proto file), frames need no separator,
and the `type` text is gone. A command from the page is one `Command`
message.

**On the server.** `encode` writes protobuf from the schema. The frames
that go to everyone (room line, presence, the people list, history) are
written by hand, as they are today, and a test holds each to the same
bytes as the schema encoder. Cards are kept encoded, as today, and
spliced in.

**In the page.** A small decoder (`web/core/proto.js`, no library; the
`protobuf.js` library is 52 KB and slower) turns each frame into the
object the handlers already read. A test holds this to today's JSON:
for every frame type, the object from protobuf must equal the object
from JSON.

**Other readers.** The Go test clients, the simulator and the load test
all read frames through `botclient.ExpandLine`, and the browser tests'
scripted people through one function too. Each gets the decoder; the
tests themselves stay as they are.

**Old tabs.** The page asks for the socket with `wire=3`. A page that
does not ask (old code) gets one JSON notice that says to reload, and
the socket is closed.

## The trade-off

- Gain: less server CPU for each frame written and read; smaller frames
  before compression.
- Cost: Safari reads frames more slowly; frames can no longer be read
  by eye in the browser's network tab; a schema to keep; about 400 lines
  of codec in Go and 200 in the page.
- Not changed: the HTTP API stays JSON. It is a few requests for each
  visit, not a stream.

## How it will be measured

1. Go benchmarks for each hand-written frame and for `encode`, before
   and after.
2. The browser benchmark (`tools/uibench`) and the three-browser
   decoder benchmark (`tools/protobench`), before and after.
3. The capacity trial, before and after, same machine.
4. Bytes for each frame, plain and compressed.

The numbers go in `docs/perf/README.md`, winners and losers both.

## The order of work

1. The codec and the schema, with tests, not yet used by the server.
2. The switch: server, page, Go clients, browser test clients.
3. Hand-written frames, the measurements, the docs.

All three are done (2026-12-20). The results are in
`docs/perf/README.md`, "Protobuf on the socket".
