# Drift: UI state machines

Oct 16, 2026 · @Vedant

## Problem

The client (the app in the browser) tracked a private chat with a loose
`phase` string. Six handlers changed it directly. Nothing stopped a handler
from making a move the product never planned. This caused several problems:

- An incoming knock had only two ways out: reply or block. It came back
  after every reload, and its text was missing.
- An open chat came back empty after a reload. But its messages were saved
  on the device.
- Every message rebuilt the whole chats pane. So the door banner and its
  photo faded out and back in on each send.
- A knock was a four-second toast (a small pop-up message) at the bottom of
  the screen. It covered the room composer (the box where you type). It
  went away before most people read it.

## Constraints

- The server stays the source of truth for doors. The client only models
  what it shows. A `hello` after a reconnect can always bring it back in
  line with the server.
- No build step. We use plain ES modules and one small helper. No library.
- These safety rules hold in every state:
  - A knock is text only.
  - Photos wait until both people get closer.
  - Either person can block at any time.

## Design

Every piece of UI state that changes over time is a machine. A machine is a
table of `state -> event -> next state`. The helper is in `web/core/machine.js`.
The tables `SCREEN`, `CONN`, `CHAT` and `LADDER` are in `web/core/state.js`.

If a move is not in the table, the helper refuses it and reports it. So the
UI can never be in a state that nobody planned. On localhost, a refused
move also shows a toast. This makes the bugs that the simulator finds easy
to see.

### A private chat (one per person)

```mermaid
stateDiagram-v2
    [*] --> none
    none --> outgoing: I knock
    none --> incoming: they knock
    none --> open: an admin writes (no knock)
    declined --> open: an admin writes (no knock)
    outgoing --> open: they reply / door opens
    incoming --> open: I reply / door opens
    incoming --> none: I decline
    outgoing --> declined: they decline
    declined --> incoming: they knock on me
    open --> open: message, marker, ladder step
    none --> gone: they leave
    outgoing --> gone: they leave
    incoming --> gone: they leave
    open --> gone: they leave
    declined --> gone: they leave
    gone --> none: they come back
    open --> none: Leave chat, by either (both stay online)
    note right of gone: kept as a past chat on this device
    [*] --> past: kept from an earlier visit
```

`past` is a chat kept on this device from an earlier visit. It is in the
table, but it has no moves: it is read-only. If they are here, Knock again
starts a new live chat in `none`.

The button for `decline` says Pass. Pass hides the knock from Chats at
once and shows Undo for 30 seconds. Only when that time ends, or the page
closes, does the page send `decline`. The chat stays `incoming` until the
server's `door_closed` moves it to `none`. So the knocker never sees a
pass that was taken back.

After a decline, the one who knocked cannot knock again (the server
refuses it). Only the one who declined can knock, which moves the chat to
`incoming`.

Blocking removes the chat in any state. After Leave and block, the page
keeps the chat in memory for the 10 seconds its Undo shows, and the
server keeps the door for 15. Undo puts the same chat back in the state
it was in. If the server could not keep the door (a page on either side
reconnected, they left, or they blocked back), it sends `door_closed`
(`left`), so the chat that came back moves to `gone`. Their `join`
follows at once only if they are still here and neither of the two
blocks the other; the chat then moves on to `none`. Otherwise it stays
`gone` until their `join` comes later: when they come back, or lift
their block. On the other side the blocker only seems to step away
(`away`) until Undo, or until the 15 seconds end with `door_closed`
(`left`).

After a reconnect, `hello` sends the server's doors again as a `sync`
event. `sync` is the one move allowed from any state.

"They leave" means they left for good. A short absence is not a leave:

- When the other person's connection closes (a reload, a phone changing
  networks), the server keeps the chat for `REJOIN_GRACE` (10 minutes by
  default). Their name waits too, if they were here for at least
  `NAME_HOLD_AFTER` (1 minute): nobody else can sign up with it until
  they come back or the time is up. A shorter visit only keeps a wait
  that was already running, until it would have ended anyway. Leave, a
  kick or a ban free the name at once. A chat that is outgoing,
  incoming or open stays in its state.
  The other side sees them leave the people list, and a small note says
  they stepped away. It is marked `away` in the client.
- If they come back in time, nothing has changed: the knock still waits,
  and the ladder is where it was. Their `hello` rebuilds the chat as usual.
- While they are away, a message to them is refused with "they stepped
  away for a moment". Nothing is kept to send later, so the person who
  wrote it can see at once that it did not go.
- If they do not come back in time, the server sends `door_closed` with
  reason `left`. That is the "they leave" move above.

Someone who is not coming back gets no wait. When they press Leave or
are kicked, the server sends `door_closed` (`left`) at once, with the
usual letter offer between members. A ban sends it at once with no letter
offer, and takes back every letter either side could still write after
an earlier chat. A new password is not a leave: the other tabs it signs
out come straight back, so their chats wait as after a dropped connection.
Nor is turning two-step sign-in on, or an admin's two-step reset: the
staff member signs straight back in with a code, so their chats wait too.

A chat with no door (none, declined, gone) ends at once on a leave, as
before. A decline and the count of repeated lines also wait for the person
to come back, so a reload does not undo a decline or reset the spam count.

| State | Composer | Main panel | List |
| --- | --- | --- | --- |
| none | "Write your knock" | Their card, knock help | Not listed |
| outgoing | Disabled | My knock, "wait for them" | "Knock sent" |
| incoming | "Reply to open the door" | Their knock, Pass, Block | Top of list, "Knocked" |
| open | Messages; media once close | Thread, ladder bar | By last message |
| declined | Replaced by the ended bar, no button | "{name} passed on this chat." | Faded |
| gone | Replaced by the ended bar | Thread, read only | Faded |
| past | Ended bar; Knock again while they are here | Thread, read only | Faded |

### The same person, one chat

- A registered person keeps their account, so their chat is found by
  account.
- A guest who leaves Drift and comes back is a new account. When someone
  arrives whose name has an ended chat under another account, and that
  account is not here, the ended chat moves to the new account
  (`adoptReturned` in `web/room/convos.js`).
- A new knock goes below the old messages, after the line "New chat. Your
  earlier messages are above." Closeness and the photo start over.
- Known limit: a guest name is free again 10 minutes after its owner
  leaves. A stranger who takes it shows under the old messages on my
  device. They cannot read them.

### Where the tab is (tab, pane and open chat)

Three values say where a browser tab is: the tab showing (Lounge,
Tonight or Chats), the pane Tonight and Chats share, and the open chat.
They used to be set by hand in nine places. Now they change in one way
only: `PLACE` in `web/core/place.js`, through `movePlace` in
`web/core/state.js`.

Every tab leads to every tab, so this is a list of moves, not a drawing:

| Move | What it does |
| --- | --- |
| show a tab | That tab shows. Tonight and Chats take the shared pane. The Lounge leaves the pane as it was. A tab that does not exist changes nothing. |
| open a chat | The chat is the open one, on the Chats tab, from any tab. |
| close | No chat is open. With a person named, only if their chat is the open one (a pass, a block, a door closed). |
| rekey | The same person came back under a new id: their open chat stays open. |

Rules that follow from it:

- Switching tabs never closes the open chat. Only Back, Leave chat, a
  pass, a block or the end of the session does.
- The end of the session closes the open chat and drops the way back to
  a profile (below), so the next person to sign in on this page starts
  clean.
- The tab and the open chat are saved for a reload of the same browser
  tab. Another browser tab starts fresh.

### Small states left as plain variables, and why

The click audit (2026-12-13) listed about twenty small states that live in
plain variables, not tables. Each was read for the one thing that goes
wrong with loose state: two places deciding the same thing. Two did, and
are fixed: the tab and the open chat (PLACE, above) and the send sheet's
Send button (one rule, `updateSend`, finding F185). The rest stay as they
are, because each lives inside one function and has one writer for each
value:

- The voice recorder and a voice note: they move one way only
  (recording, listening back, sending; idle, playing, paused, played).
- The pen, the GIF picker, the mention list, the Share buttons, the
  city row, a blocked person's row and the reach bar: open or closed,
  set by their own buttons.
- Pass and Leave and block with their Undo time: a timer each, walked by
  KNOCK-6 and BLOCK-8 to BLOCK-13.
- Rooms joined, with the put-back on a refusal: walked by ROOM-25 and
  ROOM-26.
- Someone away (`c.away`): set only by the server's frames.
- The desk's tab and search, and the enter card's code step: one page
  each.
- A refused call move is quiet on purpose: a second ring while busy is
  normal (`callflow.js`).
- The chat's sync after a reconnect sets the phase to what the server
  says, from any phase. That is the one move a table cannot hold, and
  `syncChat` says so. A block removes the chat, so it has no phase.

### Looking through profiles (Tonight)

One machine per page: `BROWSE` in `web/room/browse.js`, held in
`web/room/people.js`.

```mermaid
stateDiagram-v2
    [*] --> list
    list --> profile: press a card (always, whatever chat or knock there is)
    profile --> profile: Next, Previous, arrow key, swipe up or down
    profile --> profile: another profile opens (a name in a room line)
    profile --> list: Back, Escape, a press outside, Block, Report
    profile --> chat: the white button, or swipe left
    chat --> profile: Back, they are still here
    chat --> list: Back, they left; or another chat was opened; or this chat ended (Leave chat, a pass, a block)
    chat --> profile: their profile opened from the chat's own header
```

Rules that follow from it:

- A card always opens the profile. For a while a card with a chat or a
  knock opened the chat instead, and somebody knocking threw the person
  out of going through Tonight. The card says where things stand
  ("Knocked on you", "Knock sent", "Chatting"), and the profile's white
  button leads to the chat.
- Back from a chat that a profile opened returns to that profile,
  whatever was sent meanwhile, so the next person is one step away.
- A knock that arrives while a profile is open is a note in the island.
  The profile stays, and stepping goes on.
- Someone who leaves while their profile is open stays on screen with
  "Not here now". Next goes to whoever took their place in the list, and
  Previous to the one before (`stepFrom`).
- Nothing here survives a reload: the page comes back on its tab with no
  profile open.

### The reveal ladder (inside open)

```mermaid
stateDiagram-v2
    [*] --> face
    face --> face: a frame with no flags
    face --> asked: I ask
    face --> invited: they ask
    face --> close: we both ask at once
    asked --> asked: the same again
    invited --> invited: the same again
    asked --> close: they ask too
    invited --> close: I ask too
    close --> close: the same again
```

The server sends two flags. The client turns them into a ladder state. It
refuses any move that would go back down the ladder.

An ask cannot be taken back: the server has no command for it. So while
the ladder is `asked`, the bar says "Waiting for {name}. Your ask stays
until they answer." Taking an ask back is a follow-up that needs a server
command.

### Knock notifications

A knock asks the person to decide something. So it must not vanish like a
toast. It waits at the top of Chats, and the red count on the Chats tab
counts it until it is looked at. It stays until the person replies,
passes or blocks, or until the knocker leaves.

When a knock arrives, one toast says who knocked, with See, which opens
the chat. A second knock from the same person replaces that toast
(`web/room/knocks.js`).

Before the Tonight design, knocks sat in a tray under the top bar: at
most three, plus a "+N more" line. The tray was removed so that knocks
have one place to be found (docs/design/tonight/README.md).

### Screen and connection

```mermaid
stateDiagram-v2
    [*] --> boot
    boot --> enter
    boot --> room
    boot --> desk: staff opens a #desk link
    enter --> enter: switch tabs, or an error
    enter --> room: card made / signed in
    enter --> desk: staff signs in on #desk
    room --> room: hello redraws it
    room --> enter: leave, kicked, session ended, another account in another tab
    room --> elsewhere: another tab took over
    room --> desk: staff opens the panel
    desk --> desk: hello or a hash change
    desk --> room
    desk --> enter
    desk --> elsewhere: another tab took over
    elsewhere --> room: use here
    elsewhere --> enter: left, or another account, in the other tab
    elsewhere --> desk: use here, on #desk
```

```mermaid
stateDiagram-v2
    [*] --> idle
    idle --> connecting
    idle --> closed: session ended
    connecting --> live: hello
    connecting --> retrying: socket closed
    live --> retrying: socket closed
    retrying --> reconnecting: backoff elapsed
    reconnecting --> live: hello
    reconnecting --> offline: socket closed again
    offline --> reconnecting: backoff elapsed, or Try now
    connecting --> closed: session ended
    live --> closed
    retrying --> closed
    reconnecting --> closed
    offline --> closed
    closed --> connecting: start again
    closed --> closed: ended again
```

A first drop is a blip: a "Reconnecting..." toast, and most of the time
the next try works. If that try fails too, the server or the network is
down. Then the page shows a calm bar under the top bar: "Offline. Trying
to reconnect...", with Try now. The bar stays until the socket is live
again, or the session ends. Tries keep going on their own, waiting 0.5 s,
then twice as long each time, up to 15 s.

### A view-once photo (one per message, recipient side)

The table is `ONCE` in `web/media/private-image.js`. docs/private-images.md has
the full design. `spent` is the last state; nothing leaves it.

The server decides. Once the server has answered an open with the photo,
the photo is spent on this side. This is true even if drawing the photo
fails.

```mermaid
stateDiagram-v2
    [*] --> sealed
    sealed --> opening: open
    opening --> open: shown
    opening --> spent: gone (410, removed)
    opening --> sealed: failed (no answer, nothing claimed)
    open --> spent: close
    open --> spent: expose (focus lost, tab hidden, PrintScreen, print)
    open --> spent: timeout (10 s)
```

The machine runs only while one tap opens the photo. A bubble is drawn
from the list of spent photos (`state.spent`), so a photo opened in
another tab is simply drawn as spent; it is not a move.

The sender's bubble has two states: `sent` and `opened`. The server's
`viewed` event moves it from one to the other.

### A direct link (one per close chat, only while the server is full)

Decided on 2026-12-12 ([design-direct-chats.md](design-direct-chats.md)).
The table is `LINK` in `web/room/linkflow.js`; `web/room/link.js` sends
the events.

```mermaid
stateDiagram-v2
    [*] --> server
    server --> linking: start
    linking --> direct: opened
    linking --> server: failed
    direct --> server: closed
    server --> server: sync
    linking --> server: sync
    direct --> server: sync
```

| State | A message goes | How the user gets out |
|---|---|---|
| `server` | through the server | nothing to get out of: this is the normal chat |
| `linking` | through the server | by itself: the link opens, fails, or 20 seconds pass |
| `direct` | over the link | by itself: the link closes, the other person goes away, the chat ends, a block, or the server has room again |

- The person never sees these states. The chat looks the same in all
  three.
- A message sent on a link and not confirmed by the other page goes
  through the server when the link ends. In the rare case where the
  message arrived and only its confirmation was lost, the other person
  sees it twice.
- After a reload every chat starts in `server`.

## Server changes

- `decline {user_id}`: the person who got the knock declines it. The server
  removes the door. Both sides get `door_closed {with, reason: "declined"}`.
- The door keeps its knock (id, text, time). `hello` sends it again. So
  after a reload, the person sees the same knock, not an empty panel.
- A person's doors wait `REJOIN_GRACE` after their last connection closes
  (see above). Each wait is one timer, stopped when they come back.
  `hello` marks a door whose other person is away with `away` and their
  card. When the wait ends, each person they were talking to gets
  `door_closed {with, reason: "left"}`.

## Rendering

Some moves stay inside one state, like a new message in an open chat. These
add one bubble and update one list row. Only a change of state redraws the
chat view. The door banner animates only once, when it first appears.

## Trade-off

A table for each machine takes more work than setting a string. But it
gives us one place to read every allowed move. And a refused move points to
the exact bug. A stranger-chat app with knocks, ladders, reconnects and
blocks needs this most.

## Testing

`cmd/simulate` connects scripted guests (bots). They chat in the room,
knock, reply, decline, get closer, leave and come back. Run it against a
local server while you use the app in a browser. You will see every state
from both sides.
