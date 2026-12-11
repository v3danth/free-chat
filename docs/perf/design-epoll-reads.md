# Design: read every socket from one epoll loop

Status: built on 2026-12-03, and off by default (`EPOLL_READS=false`).
Trials at 28,000 and 32,000 people found no gain. At about 30,000 people
the limit is the CPU, mostly `write` calls, not memory per connection, so
the premise below ("Memory is the next ceiling") did not hold. The numbers
are in [README.md](README.md), "Epoll reads: tried, kept off". The reader
stays in the code, tested, and off.

Rebuilt on 2026-12-11 to remove the two costs that trial found (a copy and
a goroutine for each read, and Go's poller watching every socket as well),
plus a third the benchmark showed: on one core each message waited about
100 microseconds. The sections below describe the rebuilt reader. It is
still off by default until a load trial is run again.

## Problem

Writes already go through one shared sender, but every connection still
has a goroutine blocked reading it: its stack and read buffer are most of
the ~25-30 KB each person costs. At 24,000 people on one core the server
peaked at 1,201 MB against a 1,400 MB cap (a 2 GB box), with the CPU at
50% in the hold. Memory is the next ceiling; reads are rare (a line every
few seconds), so they do not need a goroutine each.

## Idea

On Linux, one goroutine waits on an epoll set holding every socket the
shared sender owns. When a socket is readable it reads into one shared
64 KB buffer and parses WebSocket frames there. An idle connection holds
no goroutine and no read buffer, only a small struct.

- **Frames** (`wsread.go`, platform independent): client frames are
  masked; text and binary messages may be fragmented, with control frames
  (ping, pong, close) allowed between fragments; control frames are at
  most 125 bytes and never fragmented. A frame split across reads keeps
  only its own bytes. Messages over the limit close the connection.
- **Compression:** the upgrader only agrees to permessage-deflate with no
  context takeover, so each compressed message inflates on its own, with a
  pooled inflater and the same size limit after inflating.
- **Order and blocking:** the loop never runs a command itself: commands
  take the hub's lock and some touch the database, and one slow command
  would hold up every socket. Ping, pong and close frames cannot block, so
  the loop handles those itself. A message is copied once, into a buffer
  the connection keeps and reuses, and the connection is put on a list
  that a small fixed set of worker goroutines reads (4 per core). Commands
  from one person run in order.
- **Slow commands:** the workers are counted. When the last free worker
  takes a connection and others are still on the list, it starts a helper
  goroutine that serves the list and ends when the list is empty. So
  commands that block (on the database, say) each end up with a goroutine
  of their own, as with a reader goroutine, and nobody waits behind them.
  Quick commands never start a helper. If the list is full (1,024), the
  connection gets a goroutine of its own.
- **A person faster than their commands:** at most 64 messages wait for
  one person (`MaxWaiting`). At that point the loop stops reading that
  socket and keeps the frames it has already read. The kernel's buffer
  then fills and slows the client down, the same as a reader goroutine
  that is busy in a command. When the person's waiting messages are all
  handled, a worker wakes the loop (through an `eventfd` in the epoll
  set), and the loop carries on with the kept frames and then the socket.
  Nobody is closed for a burst: 300 messages in one packet are all
  served, in order. A socket that is held back still ends on an error, a
  hang-up, or the idle check.
- **No garbage per read:** a message that arrives alone costs no
  allocation from socket to command. The wait on the epoll descriptor
  reuses one callback kept on the reader; building it for each wake cost
  three allocations.
- **Buffers:** a whole frame is parsed straight from the loop's one 64 KB
  read buffer. A connection keeps a small buffer of its own (at most 4 KB
  between uses) only for a frame that a read cut in two, for messages
  waiting for a worker, and, while it is held back, for the frames read
  but not yet handed on (at most one read, 64 KB).
- **Go's poller:** with the reader on, the sender takes a copy of the
  socket's descriptor (`Sender.AttachUnpolled`) and closes Go's
  connection, which removes the socket from Go's poller. Only our epoll
  set watches it then, and the sender writes to the copy. The loop does
  not sit in `epoll_wait`: our epoll set is itself one descriptor that
  Go's poller watches, so the loop sleeps like any goroutine waiting for
  a socket. Sitting in `epoll_wait` held the only core's scheduler slot,
  and each message then waited about 100 microseconds for its command to
  start.
- **Ping, pong, close:** a ping is answered through the sender; a close is
  answered and the connection finished. Only a pong counts as alive, the
  same as the read deadline of a reader goroutine: a connection with no
  pong for longer than the pong wait is closed. The loop checks once a
  second.
- **Closing safely:** a socket is removed from the epoll set and the map,
  under the reader's lock, before its descriptor is closed, and every read
  happens under that lock, so a reused descriptor number can never be read
  as the old connection. Only the sender closes the copy of the
  descriptor, after its last write and after the reader has let go.
- **Not the same as a reader goroutine:** a compressed message is also
  refused when it is over the limit after inflating (the library only
  counts the compressed bytes), and the close frame sent for a message
  that is too long carries no status code.

## Fallback

macOS, a server without the shared sender, and sockets the sender could
not take keep today's reader goroutine. The chat code does not change
apart from where messages come from.

## Trade-off

A hand-written frame parser instead of the library's: it gets unit tests
for every rule above and a fuzz test, and the library still does the
handshake.

## Measure

Peak memory and CPU at 24,000, 28,000 and 32,000 people with the 1,400 MB
cap, before and after.
