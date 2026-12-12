# Design: private chats go browser to browser when the server is full

Status: design, not built. Decided by the owner on 2026-12-12.

## The problem

Every private message goes through the server: checked, written to the
database, and sent on. When the server is at its limit, the owner wants
private chats to stop using it, so what is left goes to the rooms.

## What the owner decided

| Question | Answer |
|---|---|
| When | Only while the server is over a limit. Never before |
| What moves | Private chat text, photos and voice notes. Rooms stay on the server: a browser-to-browser link joins two people, not a room |
| IP addresses | A direct link, like calls today. Each person can find the other's IP address |
| Safety checks | None on these messages while it lasts. A report still works but carries no message lines |

## What it saves, and what it does not

- A private message is one write. A room message is one write for each
  person in the room. So this moves the smaller part of the load.
- Setting up a link costs about ten small messages through the server
  (offer, answer, network candidates). A chat of three lines costs more
  this way, not less. The saving comes from long chats and from photos.
- Photos and voice notes save the most: no upload, no resize, no store,
  no download.

## Constraints

- **The same rule as calls for who may link.** Today two people can call
  only when both have chosen "closer", because a call shows IP addresses
  (`relayCall`, `internal/chat/voicecall.go`). A direct chat link shows
  the same, so it uses the same rule: an open chat where both are close,
  and calls switched on (`CALLS=on`). Other private chats stay on the
  server even over the limit. This is the one place where this design is
  stricter than "all private chats"; it is one line to loosen.
- **Never lose a message.** If the link is not up, the message goes
  through the server as today. A message goes one way or the other, never
  both.
- **Blocks, bans and leaving still work.** They arrive from the server as
  today and close the link.
- **Off by default.** With the setting off, nothing changes.

## How it works

```mermaid
stateDiagram-v2
    [*] --> server
    server --> linking: direct mode on, chat open and close
    linking --> direct: channel open
    linking --> server: failed, or 20 s passed
    direct --> server: channel closed, peer away, chat ended
    direct --> server: direct mode off
    server --> server: sync (reconnect)
```

One table in the browser for each chat (`LINK`, next to `CALL_FLOW`):

| State | Messages go | Leaves by |
|---|---|---|
| `server` | through the server | the server says direct mode is on, and the chat may link |
| `linking` | through the server | the channel opens; or it fails; or 20 seconds pass |
| `direct` | over the channel | the channel closes; the peer goes away; the chat ends; direct mode goes off |

### The server

1. **A setting:** `DIRECT_CHATS_OVER`, a number of people online. 0 (the
   default) means never.
2. **Direct mode** goes on when the people online pass that number, and
   off when they fall under 90% of it, so it does not flap.
3. **Telling browsers:** a field in `hello` (`direct`), and one small
   frame to everyone when the mode changes: `{"type":"direct","on":true}`.
4. **Signalling:** a new command, `link`, with four steps: `offer`,
   `answer`, `ice`, `end`. The server passes it on under the calls' rule
   (open chat, both close, peer online), and only while direct mode is
   on. It has its own rate limit and does not use up rings.
5. **Nothing else.** The server never sees a direct message, so it does
   not store it, count it, check it or echo it.

### The browser

- **The link** is its own `RTCPeerConnection` with one data channel,
  ordered and reliable. It is separate from a call's connection, so a
  call can start and end without touching the chat.
- **Who offers:** the person with the lower id, as calls do when both
  ring at once.
- **A message** is JSON on the channel: `{"t":"dm","id","content","ts"}`.
  The sender makes the id (`d` + a counter + a random part) and draws its
  own bubble at once; there is no server echo to wait for.
- **Text limits** are applied by the sending page: the same cleaning and
  the same maximum length. The receiving page drops anything longer.
- **Read marks** go over the channel, under the same settings.
- **Kept on the device** as today (7 days, 100 messages a chat).

### Photos and voice notes

- Sent over the channel in 16 KB pieces, after the same shrinking
  (1,280 px) and the same blur step in the browser as today.
- **Watermark:** the sender's page draws the viewer's name, id and time
  on the photo before sending, so no clean copy ever leaves. Today the
  server does this.
- **View once:** the receiving page shows it once and throws it away. A
  changed browser could keep it. Today the server refuses the second
  fetch; that guarantee is lost on a direct link.
- Limits stay: 10 MB a photo, 60 seconds and 640 KB a voice note.

## What is lost while direct mode is on

| Lost | Why |
|---|---|
| Word, link and spam checks on these messages | the server does not see them |
| Message lines in a report | the server has none; the report names the person only |
| A moderator removing a message | same |
| The hard view-once guarantee | the photo is in the other browser |
| Hidden IP addresses | a direct link shows them, as a call does |
| A mute stopping private messages | the muted person's link still works; a ban or a block still cuts it |

## Tests

- Go: the mode goes on and off at the numbers set; `link` passes only
  under the calls' rule and only in direct mode; `hello` carries the
  mode.
- Browser unit test: every move of the `LINK` table.
- End to end, two real browsers (`DIRECT_CHATS_OVER=1`): text goes over
  the channel and the server sees no `dm`; a killed link falls back to
  the server; a block closes the link; a photo and a voice note arrive;
  a view-once photo shows once. Chromium, Firefox and WebKit.

## Build order

1. The `LINK` table and its unit test.
2. Server: setting, mode, `hello` field, mode frame, `link` relay.
3. Browser: link, text, read marks, fallback.
4. Photos and voice notes.
5. End-to-end tests in three browsers.
