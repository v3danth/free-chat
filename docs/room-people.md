# Who is in each room (room_people)

Written 2026-12-07. Code: `internal/chat/roompeople.go`,
`web/core/roompeople.js`. Frames: SPEC.md, `room_people` and `places`.

## Problem

When you type "@" in a room, the list should offer only the people in that
room. It offered everyone online, in every room. A name in a line was also
drawn as a mention when its owner was online anywhere, so it looked as if
they were reached, though they never got the line.

This was right when there was one room. Since place and tag rooms came
(2026-12-05), it is wrong everywhere but the main room. The page could not
do better: the server told nobody who was in which room.

## Constraints

- 16,000 people online on one core with a 2 GB box today
  (docs/perf/README.md). About three quarters of the CPU is the write
  system calls, so nothing may add a write.
- A person must not learn the rooms of someone outside those rooms. A
  city room tells others where you are.
- Blocks are silent: the two people must not see each other anywhere.

## Options

| Option | What it does | Cost | Privacy |
|---|---|---|---|
| A. Guess from cards | The page guesses who is in a place or tag room from the city and tags on cards | none | nothing new is sent |
| B. Rooms on every card | Each card lists the rooms its owner is in | about +12% bytes; no CPU worth measuring | bad: everyone online sees everyone's rooms, including who left their city room |
| C. Lists for each room's people (chosen) | The people in a room get its list when they join, then who came in and who went out, once a second | about +17% bytes at 16,000 people; 0.7% of a core (+18% and 0.3% at 8,900) | good: only the people in a room learn who is in it |
| D. Ask the server on each "@" | The page asks "who in this room starts with ab?" | none while idle | good, but the list waits for a round trip and the write window (up to 200 ms), and it cannot mark names in lines |

A is wrong for the people who left a room, joined one by hand, or are in
an admin room. It is a stopgap, not a fix. B shows everyone's rooms to
everyone. D is slow and does only half the job.

## Why C

- It is exact for every kind of room, and for each Leave and Join.
- Nobody outside a room learns anything. The people in a room already see
  each other's lines there. One thing is new: someone in a room who never
  writes is now seen by the others in it.
- The cost is measured (docs/perf/README.md, "Who is in each room"). On
  the shared sender a room's message is one publish, whatever the room's
  size, and it rides in the write each listener already gets each second.

## How it works

- On joining a room, the server sends its list (`ids`) just before its
  history, so the page knows who is there when it draws the history's
  mentions. Joiners who block nobody share one list, built once and kept
  until the room's next changes go out. Someone with blocks gets their own
  copy without the people on either side of a block. So a list is who was
  in the room when it was built: it may leave out the joiner, and others
  who came in the same second. They come in the next message's `in`.
- Joins and leaves are noted per room, the later one winning, so a
  reconnect within a second is no change. Each second, right after the
  presence batch, each room that changed gets one message (`in`, `out`)
  in its own log. A change about someone with blocks goes alone and skips
  both sides of the block, as their lines do.
- Lifting a block sends each side an `in` for the rooms they share. The
  page drops someone from every list on a presence `leave`, which also
  covers a block.
- The main room has no list: everyone online is in it.

## Who may be in a room

A list shows everyone in a room, also people who never write there. So
the server keeps people out of rooms that are not theirs:

- A join refuses a place or tag room that is not yours (room ids are small
  counting numbers, so a script could join any city's room and, with
  lists, see who is in it).
- Turning on "Hide my city" takes you out of your city's room at once.
  Taking a tag off your card takes you out of that tag's room at once.
  Either way the room stops being yours, and the server sends your page
  your own rooms again (the `places` frame, with `places` and
  `tag_rooms`). The server keeps the city room's id, each tag room's tag,
  and the names of all your rooms, from when you connected. So this works
  even when the room is closed at that moment: a closed room opens again
  with the same id, and you cannot join it then. The frame also lists
  your other rooms that are closed at that moment, since they are still
  yours. A tag you add, or a city you show again, gets its room at the
  next connect.
- Only your current connection can join a room. When a second tab
  replaces the first, the first one's joins may still be on their way.
  Let in, the closed connection stayed in the room, and when it ended it
  told the room you went out, while your live connection was still there.
- A leave is remembered for your next visit only when it took you out of a
  room. A leave for a made-up room id costs nothing.

## How to test it

**Automatic.** `make ci` and every push on GitHub run these. To run them
alone:

| What | Command |
|---|---|
| The server's lists, joins and leaves | `go test -race -run 'RoomPeople\|ReplacedSocket\|JoinRefuses\|StartRooms\|TagRooms\|RemovingATag\|PlacesFrame' ./internal/chat/` |
| The @ list in a browser (moves MENTION-9 to 12, ROOM-20 to 22) | `node tools/e2e/run.mjs --only 'rooms: @ offers'` |
| The cost of the lists | `go test -run '^$' -bench 'FlushRoomPeople' -benchmem ./internal/chat/` |

**By hand** on the dev server. Use three windows: a normal one and two
private ones, or two browsers.

1. Make three people: Rua, Sid and Tia. Give Rua and Sid the same tag on
   their cards (Me, then the card), for example `stars`. Reload both
   windows, so each joins the room `#stars`.
2. In Rua's window, open `#stars` from the room switch. Type `@`: Sid is
   offered, Tia is not.
3. Send `@Sid @Tia hello`. Sid is marked in the line and gets a toast
   ("Rua mentioned you in #stars"). Tia is not marked and hears nothing.
4. Go back to the Lounge and type `@`: everyone online is offered, Tia
   too.
5. In Sid's window, open the room switch and press Leave on `#stars`. In
   Rua's window, `@` in `#stars` no longer offers Sid.
6. Take the tag off Sid's card. His room switch no longer lists `#stars`,
   at once, without a reload.
