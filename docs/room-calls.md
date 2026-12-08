# Calling the room (@any, @all)

Written 2026-12-07. Code: `internal/chat/calls.go`, `web/ui/mentions.js`,
`web/room/feed.js`, `web/session/frames.js`. Rules: SPEC.md, "Calling the
room". Tests: docs/test-plan.md, MENTION-13 to MENTION-21 and ENTRY-35.

## Problem

In a room you can reach one person with "@name". There was no way to ask
the whole room something ("is anyone up for a walk?") that stands out
from the chatter. And staff had no way to tell everyone in a room
something at once, such as "the room closes in five minutes".

## What the owner decided

- `@any`, for anyone: the line is highlighted for everyone in the room.
  It is quiet: no sound, no badge, no toast.
- `@all`, for moderators and admins only: everyone in the room is called,
  as if each was mentioned: the mention chime (as their sound settings
  allow), the red @ badge and a toast that names the room.
- Limits for `@any`: once every 10 minutes for each person, and at most
  one highlighted line a minute in each room. Over a limit the line still
  goes out, as a plain line, and the sender gets a short notice. Staff
  have no limit.
- `@all` from anyone else is a plain line.
- The words that call a room cannot be names.
- Private chats are not touched.

## Constraints

- A call must not be faked. A changed page could draw any line as a
  call, or skip the limits, if the page decided.
- Every room line pays for the check, calls or not. 16,000 people online
  on one core with a 2 GB box (docs/perf/README.md): a line without a
  call must cost what it cost before.
- Nothing about a call may be kept on disk that is not already kept: the
  limits are fine in memory.

## How it works

- The server reads each room line for "@any" and "@all" (`callsIn`). The
  word may be in any case. It must start the line or follow a space or
  sign, and end at a space, a sign or the end. A "." or "-" may follow
  only if no letter or digit comes after them, because names may hold
  "." and "-": `@all.night` is a person, `@all.` is a call.
- The server decides what the line gets (`markCall`) and marks it:
  `call` is `any` or `all` in the room line, and in the room's history.
  The page draws a call only from that mark, never from the words.
- Staff get what they ask for: `@all` when the line has it, else `@any`,
  with no limit. Their call still takes the room's minute, so nobody's
  `@any` lands right on top of a staff call.
- "Staff" here means a connection that may use staff powers, by the same
  rule as every staff route (`auth.IsStaffReady`): the person is staff
  and, while `STAFF_TWO_STEP` is on, has turned two-step sign-in on.
  Without it, a stolen staff password alone could call every room. Staff
  whose two-step is not on yet are like anyone else: `@all` is a plain
  line and `@any` has the limits. The server works this out once, when
  the socket connects, and tells the page in `hello` (`staff_ready`).
  Turning two-step on signs out every session, so it counts from the next
  connect. A role taken away counts at once; a role given counts from the
  next connect.
- Anyone else gets `@any` if both limits allow it. Both are checked and
  spent together under one lock, so two tabs of one person cannot both
  get one, and an `@any` held back by its room does not cost its writer
  their 10 minutes. A line held back goes out plain, and the sender gets
  a `notice` (`any_plain`) that says which limit held it back and when
  it opens again.
- The page: a marked line gets a white rule down its left side for
  everyone. An `@all` line reaching you also counts as a line aimed at
  you, so it gets the red rule, the chime, the badge and the toast, the
  same way and in the same places as a mention of you. History shows the
  marks without any sound or badge.
- The @ list offers `@any` first while what you typed could still become
  it. It offers `@all` only when `hello` said `staff_ready`, only once the
  whole word "all" is typed, and after the people whose names match. So
  "@al" with an Alex in the room offers Alex first, and Tab writes
  "@Alex ", never a call to the whole room.
- Names: any, all, anyone, anybody, everyone, everybody, here, channel and
  room are refused as a whole name, also with look-alike letters (`4ll`,
  `Every.one`). A capital I, a lower-case l and a 1 look alike, so each
  of them may stand for an i or an l, in each place on its own: `AII`,
  `ALI` and `channeI` are refused too. "Sally", "Ali", "anya" and
  "all.night" stay free.

## Choices made along the way

- The notice goes only to the sender of a held-back `@any`. `@all` from
  someone who may not use it (not staff, or staff whose two-step sign-in
  is not on yet) gets no notice: the @ list never offers it to them, so
  they wrote it by hand.
- `@any` plays the normal room sound for people who turned room sounds
  on (it is off unless chosen). It is still a room line; it adds no sound
  of its own.
- A staff call in a room that is not on your screen chimes and toasts,
  but adds no badge: the @ badge counts only the room the Lounge shows,
  as for a mention.
- The marks are kept in the room's history in memory but not in the
  database, like the `filtered` mark. After a restart the history comes
  back from the database, so its calls come back plain. Keeping them
  would need a new column; not worth it for lines that are gone from
  view within minutes in a busy room.

## Cost

Measured with `BenchmarkRoomLineCalls` and `BenchmarkCallsIn`
(internal/chat/calls_test.go); numbers in docs/perf/README.md, "Room
calls". A line without a call costs the same bytes and allocations as
before. The check is one search for "@" (4 ns), and makes nothing for
the garbage collector. Only lines with a call pay for the limits and the
mark.

## How to test it

**Automatic.** `make ci` and every push on GitHub run these. To run them
alone:

| What | Command |
|---|---|
| Who may call, and the limits | `go test -race -run 'TestCallsIn\|TestAny\|TestAll\|TestAStaffCall' ./internal/chat/` |
| Names that look like a call or a staff word | `go test -run TestProfileInputParse ./internal/user/` |
| @any in a browser (moves MENTION-13 to 19) | `node tools/e2e/run.mjs --only 'rooms: @any'` |
| @all from staff in a browser | `node tools/e2e/run.mjs --only 'staff: @all'` |
| The cost on every room line | `go test -run '^$' -bench 'RoomLineCalls\|CallsIn' -benchmem ./internal/chat/` |

**By hand** on the dev server. Use three windows: a normal one and two
private ones, or two browsers.

1. Make three people with the same tag on their cards, for example
   `calls`, and reload. Open `#calls` in each window.
2. In the first window type `@a`: `@any` comes first, with "Highlight for
   everyone here". Press Enter, write a line and send it. The line is
   highlighted in every window, with no chime, badge or toast.
3. Send `@any` again from the same window: the line goes out plain, and a
   toast says "You can use @any once every 10 minutes".
4. Send `@any` from the second window within the minute: plain again, and
   the toast says "This room had one less than a minute ago".
5. Send `@all hello` from someone who is not staff: a plain line, no
   chime.
6. Sign in as staff with two-step sign-in on, in one of the rooms. Type
   `@all`, then a line. Everyone in that room hears the chime, sees the @
   badge and gets a toast. With `STAFF_TWO_STEP` on (the default), staff
   who have not turned on two-step sign-in cannot call `@all`.
7. Try to sign up as `AII` or `Offic1aI`: the name is refused. `Ali` and
   `admLn` are allowed.
