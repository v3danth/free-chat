# Drift: test plan

Nov 20, 2026; updated Dec 5, 2026 for the Tonight design.

## Problem

A report showed "internal server error". It was a server bug, and no test
caught it. The tests we had checked pieces: the Go packages, the state
tables as data, and the simulator's bots. Nothing pressed the buttons a
person presses and checked what the person then sees.

So this plan lists every page, screen, sheet and feature. For each one it
draws a state machine: `state -> event -> next state`. Every move gets an
id. The end-to-end suite in `tools/e2e/` names the ids each test walks, and
prints which ids passed, failed or are not covered yet.

## Constraints

- Tests run against a real server and a real database wherever they can.
  Fakes are used only where a real path needs something we may not make in
  a test, like a staff account.
- A test checks the page (the DOM), not screenshots.
- Any console error or page error fails the test. A refused state machine
  move logs a console error, so it fails the test too.
- The tests do not change how the app works.

## How to read this

Each machine has a table. One row is one move: from a state, an event, to
the next state. The id names the move, for example `REPORT-6`.

- "Code" means the table is in the code. The rows here must match it.
- "Doc only" means the screen has no table in the code. The rows here
  describe what the code does today, read from the code.

After each table we ask, for every state: how does the user get out of
here? A state with no exit, or with an exit nobody designed, is a finding.
All findings are listed together at the end.

## Inventory

| # | Machine | Where | Kind | States | Moves |
| --- | --- | --- | --- | --- | --- |
| 1 | SCREEN | web/core/state.js | code | 5 | 17 |
| 2 | CONN | web/core/state.js, web/session/offline.js | code | 7 | 19 |
| 3 | CHAT | web/core/state.js | code | 7 | 20 |
| 4 | LADDER | web/core/state.js | code | 4 | 10 |
| 5 | ONCE | web/media/private-image.js | code | 4 | 8 |
| 6 | ENTRY | web/session/enter.js, app.js | doc only | 5 | 34 |
| 7 | COMPOSER | web/room/shell.js | doc only | 3 | 14 |
| 8 | FEED | web/room/feed.js | doc only | 2 | 9 |
| 9 | MENTION | web/ui/mentions.js | doc only | 2 | 8 |
| 10 | UPLOAD | web/media/media.js | doc only | 5 | 18 |
| 11 | SHARE | web/media/media.js | doc only | 3 | 6 |
| 12 | PHOTO | web/media/shots.js | doc only | 6 | 16 |
| 13 | PEOPLE | web/room/people.js, tonight.js | doc only | 3 | 15 |
| 14 | PERSON | web/room/people.js | doc only | 2 | 13 |
| 15 | KNOCK | web/room/knocks.js, chats.js | doc only | 3 | 6 |
| 16 | CHATS | web/room/chats.js, thread.js | doc only | 3 | 15 |
| 17 | LEAVE | web/room/thread.js | doc only | 2 | 5 |
| 18 | LETTER | web/room/letters.js, thread.js | doc only | 6 | 13 |
| 19 | REACH | web/ui/reach.js | doc only | 2 | 8 |
| 20 | ACCOUNT | web/ui/me.js | doc only | 4 | 9 |
| 21 | CARD | web/ui/me.js | doc only | 4 | 14 |
| 22 | SOUNDS | web/ui/me.js, sounds.js | doc only | 2 | 6 |
| 23 | REPORT | web/ui/report.js | doc only | 5 | 17 |
| 24 | BLOCK | web/room/people.js, web/ui/blocks.js | doc only | 3 | 13 |
| 25 | SESSION | web/session/session.js, app.js | doc only | 4 | 14 |
| 26 | DESK | web/desk/desk.js, overview.js | doc only | 5 | 48 |
| 27 | PUBLIC | internal/site, web/faces.* | doc only | 2 | 14 |
| 28 | PHONE | web/room/layout.js | doc only | 3 | 14 |
| 29 | ROOM | web/room/rooms.js | doc only | 2 | 12 |
| 30 | VOICE | web/media/voice.js | doc only | 5 | 8 |

30 machines, 423 moves. Each move has an id below. The PROMISE and NOTE
machines, the knock tray and the chat menu were cut with the Tonight design
(docs/design/tonight/README.md); REACH and ACCOUNT are new. The GIF picker
was cut from chats too; SHARE (Photo, Voice note) took its place.

---

## 1. SCREEN (code)

Which page shows. The table is `SCREEN` in `web/core/state.js`.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| SCREEN-1 | boot | enter | enter | no saved login, or it was refused |
| SCREEN-2 | boot | room | room | saved login still good |
| SCREEN-3 | boot | desk | desk | staff opens a `#desk` link |
| SCREEN-4 | enter | enter | enter | switching tabs redraws the form |
| SCREEN-5 | enter | room | room | card made or signed in |
| SCREEN-6 | enter | desk | desk | staff signs in on `#desk` |
| SCREEN-7 | room | room | room | `hello` redraws the room |
| SCREEN-8 | room | enter | enter | leave, kicked, banned, session ended |
| SCREEN-9 | room | elsewhere | elsewhere | another tab took the connection |
| SCREEN-10 | room | desk | desk | staff presses Control panel |
| SCREEN-11 | desk | desk | desk | `hello` or a hash change redraws it |
| SCREEN-12 | desk | room | room | Back to chat |
| SCREEN-13 | desk | enter | enter | Leave on the desk |
| SCREEN-14 | elsewhere | room | room | Use here |
| SCREEN-15 | elsewhere | enter | enter | Leave pressed in the other tab |
| SCREEN-16 | elsewhere | desk | desk | Use here, with `#desk` in the address |
| SCREEN-17 | desk | elsewhere | elsewhere | another tab took the connection (added with the F1 fix) |

```mermaid
stateDiagram-v2
    [*] --> boot
    boot --> enter: enter
    boot --> room: room
    boot --> desk: desk
    enter --> room: room
    enter --> desk: desk
    room --> enter: enter
    room --> elsewhere: elsewhere
    room --> desk: desk
    desk --> room: room
    desk --> enter: enter
    elsewhere --> room: room
    elsewhere --> enter: enter
    elsewhere --> desk: desk
    desk --> elsewhere: elsewhere
```

Moves that must be refused: `boot -> elsewhere`, `enter -> elsewhere`.

Exits: every state has one. Before this plan, `desk -> elsewhere` was
refused, and the tab handler only stepped aside on the room. A staff
member with the desk in one tab and the room in another had two tabs
taking the one socket in turn (finding F1, fixed).

## 2. CONN (code)

The socket's life. The table is `CONN` in `web/core/state.js`. The offline
bar (`web/session/offline.js`) follows it: the bar shows on `offline`, and goes on
`live` or `closed`.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| CONN-1 | idle | connect | connecting | the room starts |
| CONN-2 | idle | end | closed | session ends before it connected |
| CONN-3 | connecting | hello | live | server said hello |
| CONN-4 | connecting | drop | retrying | the socket closed before hello |
| CONN-5 | connecting | end | closed | |
| CONN-6 | live | drop | retrying | the socket closed |
| CONN-7 | live | end | closed | leave, kick, another tab |
| CONN-8 | retrying | connect | reconnecting | backoff ended (0.5 s doubling to 15 s) |
| CONN-9 | retrying | end | closed | Leave, or the first socket was refused and /me says 401 or 403 |
| CONN-10 | closed | connect | connecting | Use here, or signed in again |
| CONN-11 | closed | end | closed | |
| CONN-12 | live | send while down | live | "Reconnecting..." toast, frame not sent |
| CONN-13 | reconnecting | hello | live | back; a blip never shows the offline bar |
| CONN-14 | reconnecting | drop | offline | the reconnect failed too: the bar "Offline. Trying to reconnect..." with Try now |
| CONN-15 | offline | connect | reconnecting | backoff ended, or Try now (disabled while it tries) |
| CONN-16 | offline | end | closed | Leave, or the login was refused; the bar goes |
| CONN-17 | reconnecting | end | closed | Leave while a reconnect runs |
| CONN-18 | live | the tab comes back into view | live | the page sends hidden:false and the server answers awake; nothing else happens |
| CONN-19 | live (socket dead without a close, e.g. after hours asleep) | back into view, no awake within 5 s | reconnecting | the page closes the socket; the usual reconnect, and the offline bar if that fails |

`CONN-12` is not in the code table. It is what `send()` does when the
socket is not open. Only the first drop shows the "Reconnecting..." toast;
after that the bar says it.

```mermaid
stateDiagram-v2
    [*] --> idle
    idle --> connecting: connect
    idle --> closed: end
    connecting --> live: hello
    connecting --> retrying: drop
    connecting --> closed: end
    live --> retrying: drop
    live --> closed: end
    retrying --> reconnecting: connect
    retrying --> closed: end
    reconnecting --> live: hello
    reconnecting --> offline: drop
    reconnecting --> closed: end
    offline --> reconnecting: connect / Try now
    offline --> closed: end
    closed --> connecting: connect
    closed --> closed: end
```

Exits: `offline` retries on its own, with the backoff, and Try now skips
the wait. Leave always works. Before the F7 fix, `retrying` retried
forever with a toast at each try, and nothing said "offline".

## 3. CHAT (code)

One private chat per person. The table is `CHAT` in `web/core/state.js`.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| CHAT-1 | none | knockSent | outgoing | I sent a knock |
| CHAT-2 | none | knockIn | incoming | they knocked |
| CHAT-3 | none | left | gone | they left |
| CHAT-4 | outgoing | opened | open | `door` frame |
| CHAT-5 | outgoing | message | open | their reply arrives before `door` |
| CHAT-6 | outgoing | declined | declined | they declined |
| CHAT-7 | outgoing | left | gone | |
| CHAT-8 | incoming | opened | open | |
| CHAT-9 | incoming | message | open | my reply |
| CHAT-10 | incoming | decline | none | I declined; the chat is removed |
| CHAT-11 | incoming | left | gone | the knocker left |
| CHAT-12 | open | opened | open | `door` after the reply |
| CHAT-13 | open | message | open | one bubble added, no redraw |
| CHAT-14 | open | left | gone | "X left. This chat has ended." |
| CHAT-15 | declined | knockIn | incoming | the one who declined knocks on me |
| CHAT-16 | declined | left | gone | |
| CHAT-17 | gone | returned | none | they came back; the old messages stay above a divider (markRestart), and Knock works again |
| CHAT-18 | gone | left | gone | |
| CHAT-19 | any | sync | from server | `hello` after a reload or reconnect |
| CHAT-20 | any | block | removed | blocking deletes the chat; after Leave and block, Undo puts it back in the phase it was in (BLOCK-9) |

`sync` and `block` are not table moves. `syncChat` sets the phase
directly, and `blockPerson` deletes the chat. A kept chat from an earlier
visit starts in `past`, which is in the table with no moves: it is drawn
read-only, and Knock again starts a new live chat in `none` (finding F14,
fixed).

```mermaid
stateDiagram-v2
    [*] --> none
    none --> outgoing: knockSent
    none --> incoming: knockIn
    none --> gone: left
    outgoing --> open: opened / message
    outgoing --> declined: declined
    outgoing --> gone: left
    incoming --> open: opened / message
    incoming --> none: decline
    incoming --> gone: left
    open --> open: opened / message
    open --> gone: left
    declined --> incoming: knockIn
    declined --> gone: left
    gone --> none: returned
    gone --> gone: left
    [*] --> past: kept from an earlier visit
```

Refused on purpose: `none -> message`, `outgoing -> knockSent` (one knock
until they reply), `declined -> knockSent` (the server says "they passed
on this chat").

Exits:
- outgoing: the composer is disabled. The only exits are their answer or
  someone leaving. There is no way to take a knock back.
- declined: the bar has no button. Back to the list is the exit. If they
  knock on me, it moves to `incoming`. docs/chat-states.md now says so
  (finding F3, fixed).
- gone, past: read-only; Knock again shows when they are online.

## 4. LADDER (code)

The reveal ladder inside an open chat. The table is `LADDER` in
`web/core/state.js`.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| LADDER-1 | face | face | face | a frame with no flags |
| LADDER-2 | face | asked | asked | I pressed Get closer |
| LADDER-3 | face | invited | invited | they pressed it |
| LADDER-4 | face | close | close | both pressed at the same time |
| LADDER-5 | asked | asked | asked | |
| LADDER-6 | asked | close | close | they pressed it too |
| LADDER-7 | invited | invited | invited | |
| LADDER-8 | invited | close | close | I pressed Get closer (the bar said they want to) |
| LADDER-9 | close | close | close | |
| LADDER-10 | close | photos | close | profile photos show, Share appears |

`LADDER-10` is not a table move. It is what `close` unlocks: the other
person's `photo_url`, and photos in the composer.

```mermaid
stateDiagram-v2
    [*] --> face
    face --> asked: asked
    face --> invited: invited
    face --> close: close
    asked --> close: close
    invited --> close: close
```

Refused on purpose: any move down the ladder, and `asked <-> invited`.

Exits: `asked` cannot be taken back: the server has no command to
withdraw it. The bar says so plainly: "Waiting for name. Your ask stays
until they answer." You wait, or the chat ends (finding F12).

## 5. ONCE (code)

A view-once photo, recipient side. The table is `ONCE` in
`web/media/private-image.js`. The sender side has two states, `sent` and
`opened`.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| ONCE-1 | sealed | open | opening | tap the bubble |
| ONCE-3 | opening | shown | open | the server gave the photo |
| ONCE-4 | opening | gone | spent | 410 already opened, or removed |
| ONCE-5 | opening | failed | sealed | no answer; nothing was claimed |
| ONCE-6 | open | close | spent | Close |
| ONCE-7 | open | expose | spent | focus lost, tab hidden, screenshot keys, print |
| ONCE-8 | open | timeout | spent | 10 seconds after the tap; nothing to hold |
| ONCE-9 | sent | viewed | opened | sender side: they opened it |

```mermaid
stateDiagram-v2
    [*] --> sealed
    sealed --> opening: open
    sealed --> spent: spent
    opening --> open: shown
    opening --> spent: gone
    opening --> sealed: failed
    open --> spent: close / expose / timeout
    spent --> [*]
```

`spent` is final, on purpose. A reload keeps it (`drift.spent.<id>`).

A bubble opened in another tab is not moved through the machine. It is
drawn as spent from `state.spent`. The machine runs only while one tap
opens the photo (`openOnce`). So `sealed` has no `spent` move (finding
F13, fixed).

## 6. ENTRY (doc only)

The enter screen: one card with Guest, Sign in and Create account tabs.
Members are also made from Me (Save my card, see CARD). The card follows
the FORM machine (editing, invalid, sending, refused, done; see
docs/design/form-states.md) and shows it as `data-state`.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| ENTRY-1 | editing | load | editing | a free name is already filled in; the mask follows it |
| ENTRY-2 | editing | submit, fields empty or wrong | invalid | a red message under each field; cursor on the first; nothing sent |
| ENTRY-3 | editing | switch tabs | editing | Sign in and Create account are tabs; what was typed stays |
| ENTRY-4 | editing | submit (guest) | proving | the button is disabled |
| ENTRY-5 | Sign in tab | submit | sending | |
| ENTRY-6 | proving | proof ready | sending | solved in a worker |
| ENTRY-7 | proving | challenge unreachable | failed | must say it plainly |
| ENTRY-8 | sending | 201 or 200 | done | SCREEN room, on Tonight |
| ENTRY-9 | sending | 400 bad field | failed | the server's words: name, age, email, password |
| ENTRY-10 | sending | 400 reserved name | failed | "that name is reserved" |
| ENTRY-11 | sending | 409 taken | failed | name online, or email registered |
| ENTRY-12 | sending | 401 wrong password | failed | "invalid credentials" |
| ENTRY-13 | sending | 429 | failed | too many sign-ups or sign-ins |
| ENTRY-14 | sending | 5xx | failed | "Something went wrong on our side..." |
| ENTRY-15 | sending | network down | failed | "Could not reach Drift..." |
| ENTRY-16 | failed | fix and submit | proving | a fresh proof is used |
| ENTRY-17 | editing (a member's card kept) | load | Sign in tab | the email is filled in |
| ENTRY-18 | boot | saved login refused | editing | the reason is shown, login dropped |
| ENTRY-19 | boot | network error | editing | the reason is shown, login kept, Try again offered |
| ENTRY-20 | editing | saved card matches | editing | button reads "Continue as name" |
| ENTRY-21 | editing (boot failed) | Try again | room | the saved login resumes |
| ENTRY-22 | editing (boot failed) | Try again, still offline | editing | the reason again, Try again still there |
| ENTRY-23 | editing | read the 18+ box | editing | a new card ticks "I am 18+ and agree to the Terms of Service and Privacy Policy", unticked at first; links to /terms and /privacy |
| ENTRY-24 | Create account tab | submit, private email | refused | "Use an email from Gmail, Outlook, Yahoo, iCloud or AOL." under Email |
| ENTRY-25 | invalid | type in the field | editing | its message goes |
| ENTRY-26 | sending | press a tab | sending | tabs and button locked |
| ENTRY-27 | editing | name with a space | invalid | "No spaces in a name." (server refuses it too) |
| ENTRY-28 | editing | load, any tab, phone (320 and 390 wide) or laptop | editing | the whole card fits without scrolling |
| ENTRY-29 | editing | look at Age | editing | a small box beside Name, not a full-width bar |
| ENTRY-30 | editing | type an own tag | editing | it is added and saved on the card |
| ENTRY-31 | room | look at the top bar | room | the mask and your own name, not "Me", also on a phone (cut with ... if long) |
| ENTRY-32 | Save my card (Me) | submit, private email | refused | the same provider rule as Create account |
| ENTRY-33 | any sheet open | phone back button | sheet closed | stays on Drift; an open chat closes back to the list the same way |
| ENTRY-34 | guest tab | type `#drift_forever`, Enter; then `bad!tag`, Enter; then `night_owl`, Enter | editing | the chip is `drift_forever` (no #); `bad!tag` stays in the box with "Tags use letters, numbers, spaces, _ and -.", also after a card sent half filled in; once `night_owl` goes in, the hint goes (finding F23); the card goes in (seen on a phone: hashtags failed the whole card) |

```mermaid
stateDiagram-v2
    [*] --> editing
    editing --> editing: switch tabs
    editing --> invalid: submit, a field is wrong
    invalid --> editing: type or pick
    editing --> proving: submit (guest, new account)
    editing --> sending: submit (Sign in tab)
    proving --> sending: proof ready
    proving --> failed: challenge unreachable
    sending --> done: 200 / 201
    sending --> failed: 400 / 401 / 409 / 429 / 5xx / offline
    failed --> proving: fix and submit
    done --> [*]
```

Exits: `failed` keeps the form and its words. After `ENTRY-19`, Try again
resumes the saved login (finding F8, fixed); the form for a new card
stays below it.

## 7. COMPOSER (doc only)

The room's message box.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| COMPOSER-1 | empty | submit | empty | nothing is sent |
| COMPOSER-2 | typed | submit, socket live | empty | the line comes back from the server |
| COMPOSER-3 | typed | submit, socket down | typed | must keep the text (finding F5) |
| COMPOSER-4 | typed | submit a 6th line within 5 s (or RATE_LIMITED) | typed | toast "slow down"; the browser holds the line back at the server's pace (`hello.pace`) |
| COMPOSER-5 | sent | same line a 4th time reaches the server (a client without the browser's check) | empty | `muted` notice; later sends say "you are muted"; each mute within a day is longer (10 min, 1 h, 24 h) |
| COMPOSER-6 | sent | RECONSIDER | reconsider | sheet: Edit or Send anyway |
| COMPOSER-7 | reconsider | Edit | typed | the words go back into the box |
| COMPOSER-8 | reconsider | Send anyway | empty | sent again with `confirm` |
| COMPOSER-9 | sent | blocked word | empty | toast |
| COMPOSER-10 | typed | reconnect (`hello`) | typed | must keep the text (finding F6) |
| COMPOSER-11 | typed | a link to another website | typed | the browser keeps it back with a toast; if it reaches the server, the server refuses it with a warning; nobody sees it |
| COMPOSER-12 | sent | a third link within 10 minutes reaches the server | empty | `muted` notice; later sends say "you are muted" |
| COMPOSER-13 | typed | the same line a 4th time in a row | typed | the browser keeps it back: toast "You already sent that" |
| COMPOSER-14 | sent | a line with no words (only emoji, numbers or punctuation), again in a row | empty, or typed on the 4th same one | a different one always goes out; the same one a 4th time, even with an invisible character added, stays in the box with "You already sent that"; sent anyway by a client without that check, the server mutes (as COMPOSER-5) |

```mermaid
stateDiagram-v2
    [*] --> empty
    empty --> typed: type
    typed --> empty: submit (live)
    typed --> typed: submit (down) / reconnect
    empty --> reconsider: RECONSIDER
    reconsider --> typed: Edit
    reconsider --> empty: Send anyway
```

## 8. FEED (doc only)

The room's lines.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| FEED-1 | pinned | line | pinned | scrolls to the new line |
| FEED-2 | pinned | scroll up | reading | |
| FEED-3 | reading | line | reading | "1 new message" button |
| FEED-4 | reading | jump button | pinned | |
| FEED-5 | reading | my own line | pinned | my line always scrolls |
| FEED-6 | any | history | pinned | join or reconnect rebuilds it |
| FEED-7 | any | removed | same | the line disappears |
| FEED-8 | any | line @me, room not showing | same | mention toast and `@n` badge |
| FEED-9 | any | line with a phone number, UPI ID or email | same | shown with `[hidden]` in its place |

```mermaid
stateDiagram-v2
    [*] --> pinned
    pinned --> pinned: line
    pinned --> reading: scroll up
    reading --> reading: line (count grows)
    reading --> pinned: jump / my line / scroll to end
```

## 9. MENTION (doc only)

The "@name" popup in the room box.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| MENTION-1 | closed | type "@" and letters that match | open | |
| MENTION-2 | open | arrow keys | open | moves the pick |
| MENTION-3 | open | Enter, Tab or click | closed | writes "@name " |
| MENTION-4 | open | Escape | closed | |
| MENTION-5 | open | no name matches | closed | |
| MENTION-6 | open | box loses focus | closed | |
| MENTION-7 | closed | someone writes @me | closed | the line is marked for me |
| MENTION-8 | closed | Mention on a card | closed | "@name " goes into the box |

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> open: "@" + match
    open --> open: arrows
    open --> closed: pick / Escape / no match / blur
```

## 10. UPLOAD (doc only)

Photo in the Share sheet, and the send sheet. Every photo the app sends
in a private chat is view once.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| UPLOAD-1 | idle | pick a file | uploading | |
| UPLOAD-2 | uploading | 201 | preview | the send sheet shows the photo |
| UPLOAD-3 | uploading | 415 not an image | idle | toast, server words |
| UPLOAD-4 | uploading | 413, 403, 429 | idle | toast, server words |
| UPLOAD-5 | uploading | 5xx or network | idle | toast, plain words |
| UPLOAD-6 | preview | Send photo | idle | frame sent, view once |
| UPLOAD-7 | preview | Cancel, x or outside | idle | nothing sent |
| UPLOAD-8 | preview | Blur faces on | blurring | |
| UPLOAD-9 | blurring | the detector is done (in the browser) | blurred | "n faces blurred", or "No faces found." |
| UPLOAD-10 | blurring | the browser cannot run the detector, or it fails | preview | switch turns off, says why |
| UPLOAD-11 | blurred | Blur the whole photo | blurring | |
| UPLOAD-12 | blurred | Blur faces off | preview | the original again |
| UPLOAD-13 | preview | look at the sheet | preview | an Open once switch, on by default (the choice is remembered); on, the line says it opens once for 10 seconds; off, that it stays blurred in the chat and shows while held |
| UPLOAD-14 | preview (GIF) | Blur faces | preview | the switch is disabled |
| UPLOAD-15 | uploading | an iPhone HEIC photo | idle | toast: "HEIC photos are not supported yet. Choose a JPEG or PNG." |
| UPLOAD-16 | preview | the send sheet opens, then Blur faces | blurring | the detector loads and runs in a worker (/blur-worker.js): the page keeps drawing frames (a 12 MP photo froze it 83 ms on a laptop, 2-3 s on an iPhone 12); the status pulses; turning blur off or on again redraws from memory, no download |
| UPLOAD-17 | idle | pick a photo | uploading | the sheet opens at once with the photo drawn from the file and a pulsing "Uploading..."; Send waits; the photo is shrunk to 1280 px on the phone first (a 3-5 MB camera photo uploads as a few hundred KB); a refused upload closes the sheet with the server's words |
| UPLOAD-18 | preview | Blur by hand, paint, Done | blurred | the photo blurs only where painted (a pixel far from the stroke is unchanged), on top of any face blur; the copy is stored; Send waits while painting; Undo stroke and Cancel |

```mermaid
stateDiagram-v2
    [*] --> idle
    idle --> uploading: pick
    uploading --> preview: 201
    uploading --> idle: error
    preview --> idle: send / cancel
    preview --> blurring: blur on
    blurring --> blurred: faces
    blurring --> preview: fails
    blurred --> blurring: whole
    blurred --> preview: blur off
```

## 11. SHARE (doc only)

One word button beside a close chat's message box (web/media/media.js).

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| SHARE-1 | closed | Share | open | Photo, Voice note (where the browser can record), Cancel; no Share before getting closer |
| SHARE-2 | open | Cancel | closed | nothing sent |
| SHARE-3 | open | Voice note | recorder | VOICE-1 |
| SHARE-4 | open | Photo, pick a file | uploading | UPLOAD-1; a failed upload keeps the sheet |
| SHARE-5 | close chat | look at the message box | close chat | Share is drawn, inside the window and not covered, on a laptop and a phone, and after a reload (a laptop once showed a close chat without it) |
| SHARE-6 | close chat, they leave and come back | knock again, reply, both Get closer | close chat | no Share until both get closer again; then Share is visible on both sides |

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> open: Share
    open --> closed: Cancel
    open --> recorder: Voice note
    open --> uploading: Photo
```

## 12. PHOTO (doc only)

A photo in a private chat, and the full-screen viewer. (Rooms take no
photos since the Tonight design; old room lines that hold one still draw
it veiled until tapped, so that code stays, untested here.)

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| PHOTO-3 | mine | tap | viewer | never veiled |
| PHOTO-4 | viewer | Close | closed | the canvas is wiped |
| PHOTO-5 | viewer | Report | report sheet | reports the message |
| PHOTO-6 | viewer | load fails | closed | toast |
| PHOTO-7 | thumbnail | load fails | broken | a placeholder |
| PHOTO-8 | held | tap | viewer (hold) | a private photo that is not view once (only a raw frame sends one now) |
| PHOTO-9 | viewer (hold) | press | shown | |
| PHOTO-10 | shown | release | viewer (hold) | |
| PHOTO-11 | viewer (hold) | expose | closed | screenshot keys also tell the sender |
| PHOTO-12 | sender | captured | sender | toast "may have taken a screenshot" |
| PHOTO-13 | viewer | click beside or below the photo | closed | the empty part of the viewer |
| PHOTO-14 | viewer | click the dark backdrop | closed | |
| PHOTO-15 | viewer (hold) | press on the photo, slide off, release | viewer (hold) | must stay open: it was a hold, not a click outside |
| PHOTO-16 | viewer (hold) | Enter on Close after a hold | closed | a keyboard click always counts |
| PHOTO-17 | viewer | click on the photo | viewer | a click on the photo never closes it |
| PHOTO-18 | mine | the same photo (one upload) sent a 4th time in a row by a client without the app's Share sheet | muted | notice "You sent the same message over and over"; the 4th never reaches them; the app uploads afresh for every photo, so it cannot trip this |

```mermaid
stateDiagram-v2
    [*] --> viewer: mine, tap
    viewer --> closed: close / report / load fails / click outside
    viewer --> viewer: click on the photo
    held --> holdViewer: tap
    holdViewer --> shown: press
    shown --> holdViewer: release (also when it slid off the photo)
    holdViewer --> closed: expose / close / click outside / Enter on Close
```

## 13. PEOPLE (doc only)

Tonight, the home tab: the people in my city (the country below when the
city is quiet, everyone when both are empty), newest first, people who
turn me away last (web/room/tonight.js; unit tests in tools/e2e/unit).

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| PEOPLE-1 | empty | someone joins | list | the pane is rebuilt with its first card |
| PEOPLE-2 | list | join | list | card added at the top of its section (newest first) |
| PEOPLE-3 | list | leave | list | card removed |
| PEOPLE-4 | list | last one leaves | empty | "Nobody else is up right now..." |
| PEOPLE-5 | list | update | list | that card is redrawn |
| PEOPLE-6 | hidden | changes | stale | redrawn once it shows again |
| PEOPLE-7 | list | tap a face | person sheet | |
| PEOPLE-8 | list | Knock or Open chat | chat | |
| PEOPLE-10 | list | they set "Nobody right now" | list | they leave my Tonight (staff still see them) |
| PEOPLE-11 | list | they take members' knocks, I am a guest | list | Knock is off and reads "Takes knocks from members". A member sees Knock |
| PEOPLE-12 | list | they change who can knock | list | that card's Knock turns on or off with them |
| PEOPLE-13 | list | they take women's knocks, I am a man | list | Knock is off and reads "Takes knocks from women"; a woman sees Knock |
| PEOPLE-18 | list | read the heading | list | "Tonight" (or "Tonight in place") and "n here now", me included |
| PEOPLE-19 | list | hello has busy | list | "London is busiest from 9 PM to 1 AM." in my own time; no line without a week of real counts |
| PEOPLE-20 | lounge (Tonight built, hidden) | someone joins, then Tonight tab | list | the same pane, not rebuilt; the newcomer is already on it (a rebuild cost 290 ms in WebKit at 5,000 online) |

```mermaid
stateDiagram-v2
    [*] --> empty
    empty --> list: join
    list --> list: join / leave / update
    list --> empty: last leaves
    list --> hidden: Lounge or Chats tab
    hidden --> list: Tonight tab
```

## 14. PERSON (doc only)

Someone's card in a sheet: one white Knock, Block and Report quiet below.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| PERSON-1 | closed | open, they are here | open | |
| PERSON-2 | closed | open, they left | closed | toast "X left." |
| PERSON-3 | open | Report X | report sheet | target: the person |
| PERSON-4 | open | Block X | closed | BLOCK. Also after they left, when Knock reads "Not here now" and we had no chat: Me, Blocked people lists them by name, not "?" (finding F38) |
| PERSON-6 | open | Knock or Open chat | closed | the chat |
| PERSON-7 | open | Close or outside | closed | |
| PERSON-8 | open (staff) | Kick, Mute, Ban | closed | Ban asks first |
| PERSON-9 | open | they turn me away | open | Knock is off and says why, as on the card |
| PERSON-10 | open, close | Report photo | report sheet | target: their profile photo |
| PERSON-11 | card sheet | Add nickname, type, Save | list | the nickname shows first with the real name quieter beside it, on Tonight, Chats and the chat header; only this browser keeps it (never sent to the server or the person); a reload keeps it; Remove brings back the real name alone |
| PERSON-12 | open (staff), they are muted | Unmute | closed | the sheet asks the server who is muted each time it opens (a mute given elsewhere shows too) and shows "Muted until" with Unmute in place of Mute; Mute stays off until the answer; toast "can write again"; the next open offers Mute; if the list fails, a toast says so and Mute shows (finding F25) |
| PERSON-13 | open | they change who can knock, leave, come back, or knock on me | open | Knock changes in place, as on their Tonight card: off with the reason ("Not here now" once they leave), on again when they open up or come back, "Open chat" once they knock; the sheet stays open, with Block and Report (finding F26) |
| PERSON-14 | open | my connection drops and comes back | open | after the hello, Knock follows who is here now: someone who left while I was away reads "Not here now" (finding F26) |

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> open: tap (here)
    closed --> closed: tap (left)
    open --> closed: report / block / knock / close
    open --> open: they change, leave, come back or knock; a reconnect
```

## 15. KNOCK (doc only)

A knock for me: one toast with See, and the Chats list with knocks first
and the red count on the Chats tab. (The knock tray was cut with the
Tonight design.)

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| KNOCK-1 | any | knock in, chat not on screen | toast | "X knocked" with See |
| KNOCK-2 | toast | See | chat | the knock opens, with Pass and Block |
| KNOCK-3 | any | knock in | any | the Chats tab counts it; the list shows it first |
| KNOCK-4 | incoming | Pass | removed | the knocker's chat says they passed |
| KNOCK-5 | incoming | the knocker leaves | gone | the row says they left |
| KNOCK-6 | incoming knock | Pass, then Undo within 30 s | incoming | the knock leaves Chats at once with "You passed on X. 30s to undo.", counting down; Undo brings it back and the knocker never sees a pass; without Undo the pass is sent after 30 s (or at once if the page closes) |

```mermaid
stateDiagram-v2
    [*] --> quiet
    quiet --> toast: knock
    toast --> chat: See
    toast --> quiet: times out (the knock waits in Chats)
```

## 16. CHATS (doc only)

The Chats tab and one chat on screen. The chat's phase is CHAT; this
table is what each phase lets the user do.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| CHATS-1 | empty | open the tab | empty | "No chats yet..." and Go to Tonight |
| CHATS-2 | none | send a knock | outgoing | text only |
| CHATS-3 | none | knock refused | none | toast: takes no knocks, members only, women or men only. Only when they change it after the chat opened; before that Knock is off |
| CHATS-4 | none | 7th knock in 10 min | none | toast, RATE_LIMITED |
| CHATS-5 | outgoing | type | outgoing | the box is disabled |
| CHATS-6 | incoming | reply | open | |
| CHATS-7 | incoming | Pass in the chat | removed | |
| CHATS-8 | open | message in, chat not on screen | open | unread count on the row and the Chats tab |
| CHATS-9 | open | open the chat | open | unread cleared |
| CHATS-10 | open | they leave | gone | ended bar, row faded |
| CHATS-11 | any | Back | list | |
| CHATS-12 | past | reload | past | the kept chat reads back, read-only |
| CHATS-13 | open chat on screen | reload | the same chat | the page comes back on Chats with that chat open; after Back, a reload shows the list (sessionStorage, this browser tab only) |
| CHATS-14 | ended chat, they came back | knock again | outgoing | the first chat's messages stay, under a "New chat. Your earlier messages are above." divider; before, they were cleared |
| CHATS-15 | open chat on a phone | swipe right across a third of the screen (not from the very edge) | list | the chat follows the finger and closes; a short swipe springs back; up-down drags still scroll; the very left edge is left to the browser's own Back |

```mermaid
stateDiagram-v2
    [*] --> empty
    empty --> list: knock
    list --> chat: open
    chat --> list: back
```

## 17. LEAVE (doc only)

The Leave sheet behind the Leave word in a chat's header. (The "more"
menu and the one-tap panic button were cut with the Tonight design.)

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| LEAVE-1 | closed | Leave | open | "Leave and block X", Report X, Cancel; Write a letter for two members in an open chat |
| LEAVE-2 | open | Leave and block X | closed | blocked at once, the chat is gone; toast with Undo, which brings the chat back for 10 seconds (BLOCK-9) |
| LEAVE-3 | open | Report X | report sheet | target: the person |
| LEAVE-4 | open | Write a letter | letter sheet | open chat, both members |
| LEAVE-5 | open | Cancel or outside | closed | nothing changes |

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> open: Leave
    open --> closed: any item
```

## 18. LETTER (doc only)

Letters between members.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| LETTER-1 | closed | Write a letter | writing | |
| LETTER-2 | writing | Send, empty | writing | stays open |
| LETTER-3 | writing | Send letter | waiting | toast "on its way... around 14:05" |
| LETTER-4 | waiting | write a second one | writing | the sheet waits for the server, stays open with the words, and says "Not sent. Your last letter to them has not arrived yet." |
| LETTER-5 | waiting | time comes, they are here | arrived | toast "A letter from X arrived" |
| LETTER-6 | arrived | Letters row | read | badge clears |
| LETTER-7 | Leave sheet | a guest in the chat | no item | members only |
| LETTER-8 | writing | RECONSIDER | reconsider | Edit opens the letter again |
| LETTER-9 | writing | Close | closed | |
| LETTER-10 | open chat between members | they do not come back (door_closed left, letter_until) | ended, may write | "Write a letter" in the ended bar |
| LETTER-11 | ended, may write | reload | past, may write | hello.letter_to keeps the offer on the kept chat |
| LETTER-12 | past, may write | Write a letter, Send | waiting | the server allows one letter within 24 hours |
| LETTER-13 | waiting | the writer is banned (by staff, or automatically by device) | closed | the server deletes the letter, so it never arrives; a letter sent while the ban lands is refused. Go tests: TestBannedWritersLetters (internal/letters), TestBanDropsLettersOnTheirWay (internal/moderation) |

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> writing: write
    writing --> writing: send empty
    writing --> waiting: send
    writing --> writing: refused (one already waiting)
    writing --> closed: close
    waiting --> arrived: delivered
    waiting --> closed: writer banned (letter deleted)
    arrived --> read: open Letters
    ended --> writing: Write a letter (24 hours)
```

## 19. REACH (doc only)

Who can knock on you: the bar on top of Tonight and the same choices in
Me. Five choices; a tap saves at once.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| REACH-1 | closed | read the bar | closed | the setting as a sentence: "Anyone can knock on you." |
| REACH-2 | closed | Change | open | five choices, the saved one checked |
| REACH-3 | open | pick one | closed | saved; toast "Saved"; the sentence follows |
| REACH-4 | open | save fails | open | the old choice is back; "Not saved..." |
| REACH-5 | open | Close | closed | nothing changes |
| REACH-6 | Me | Who can knock | panel | the same five choices |
| REACH-7 | Only women | a man knocks (raw frame) | refused | FORBIDDEN "they only take knocks from women" |
| REACH-8 | open | the Tonight pane is built again (a reconnect, the last card leaving a section, the first one arriving) | open | the choices stay open, so a tap still lands. Found 2026-12-07: a test's tap on "Only members" waited 8 s while people from other tests came and went |

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> open: Change
    open --> closed: pick (saved) / close
    open --> open: save fails
    open --> open: pane built again
```

## 20. ACCOUNT (doc only)

Me: the list, Save my card for a guest, Account for a member, and Leave
Drift.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| ACCOUNT-1 | closed | Me | open | My card, Who can knock, Sounds, Blocked people, Save my card or Account, Moderators' desk (staff), Leave Drift |
| ACCOUNT-2 | guest | Save my card, good email and password | member | same name, card and chats; Me now shows Account |
| ACCOUNT-3 | member | Change password | member | a new login; the socket reconnects; the old token stops working |
| ACCOUNT-4 | change password | wrong current password | open | "your current password is not right" |
| ACCOUNT-5 | member or guest | Delete my account, wrong name | open | "type your name exactly..." |
| ACCOUNT-6 | member or guest | Delete my account, the name typed | enter | "Your account is deleted."; the name is free again |
| ACCOUNT-7 | open | Leave Drift | asking | one question: Cancel or Leave Drift |
| ACCOUNT-8 | asking | Cancel | room | nothing changes |
| ACCOUNT-9 | Save my card open, a slow device | tap the password box before the sheet finished opening, type | open | the typing stays in the password box. The first box is focused inside showModal (autofocus), never by a late timer. Found 2026-12-07: under load a late focus() moved the password into the email box, "a valid email is required" |

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> open: Me
    open --> member: save my card
    open --> asking: leave drift
    asking --> closed: cancel
    asking --> enter: leave
    open --> enter: delete (name typed)
```

## 21. CARD (doc only)

My card, from Me. The two switches save at once; about, tags and the photo
save with Save.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| CARD-1 | closed | Me, My card | open | |
| CARD-4 | open | hide my gender | saving | |
| CARD-5 | saving | 200 | open | toast "Saved" |
| CARD-6 | saving | error | open | "Not saved. ... Your old choice is back."; the switch shows the saved value |
| CARD-7 | open (member) | Change photo | uploading | |
| CARD-8 | uploading | 201 | open | the preview shows the photo |
| CARD-9 | uploading | error | open | error in words |
| CARD-10 | open (member) | Remove photo | open | face shown; saved on Save |
| CARD-11 | open (guest) | photo | open | no buttons; "Save your card to add your own photo" |
| CARD-12 | open | Save | closed | toast "Saved" |
| CARD-13 | open | Save fails | open | error in words, nothing lost |
| CARD-14 | open | Close | closed | unsaved tags and about are dropped |
| CARD-15 | other people | my settings | changed | gender hidden on my card |
| CARD-16 | open | hide my city | saving | my city leaves my card |

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> open: Me, My card
    open --> saving: a switch
    saving --> open: 200 / error
    open --> uploading: change photo
    uploading --> open: 201 / error
    open --> closed: save / close
```

## 22. SOUNDS (doc only)

Sounds, from Me: two switches.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| SOUNDS-1 | closed | Me, Sounds | open | |
| SOUNDS-2 | open | sounds off | open | saved |
| SOUNDS-3 | open | sounds on | open | |
| SOUNDS-4 | open | Vibrate | open | saved (only where the phone can vibrate) |
| SOUNDS-6 | open | Close | closed | |
| SOUNDS-7 | any | reload | same | settings kept on this device |

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> open: Me, Sounds
    open --> open: switch
    open --> closed: close
```

## 23. REPORT (doc only)

The report sheet. This is where the user's bug was.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| REPORT-1 | closed | flag or Report | choosing | message, person or photo |
| REPORT-2 | choosing | Send, no reason | choosing | "Pick a reason." |
| REPORT-3 | choosing | pick a reason | ready | |
| REPORT-4 | ready | Send report | sending | the button is disabled |
| REPORT-5 | sending | 204 | closed | toast "Thanks. A moderator will look at it." |
| REPORT-6 | sending | 5xx | failed | "Your report was not sent. Something went wrong on our side..." |
| REPORT-7 | sending | network down | failed | "...Could not reach Drift..." |
| REPORT-8 | sending | 409 | failed | "You already reported this." |
| REPORT-9 | sending | 429 | failed | "Too many reports, try again later." |
| REPORT-10 | sending | 404 not visible | failed | "Message not found." |
| REPORT-11 | failed | Send report again | sending | reason and note are kept |
| REPORT-12 | any | Close, outside, Escape | closed | nothing sent |
| REPORT-13 | closed | 3 open reports from members on a message | closed | everyone's line disappears |
| REPORT-15 | closed | 3 open reports from guests made minutes ago | closed | the line stays; only members and guests over 30 minutes old count |
| REPORT-14 | closed | staff acted | closed | toast "A moderator acted on your report" |
| REPORT-16 | closed | Report photo in the viewer | choosing | target: the photo (`media`, its id). A frame with no `media_id` reports the message |
| REPORT-17 | closed | Report photo on their sheet, once close | choosing | target: their profile photo (`media`, `photo_id`) |

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> choosing: open
    choosing --> choosing: send without reason
    choosing --> ready: pick reason
    ready --> sending: send
    sending --> closed: 204
    sending --> failed: 5xx / offline / 409 / 429 / 404
    failed --> sending: send again
    choosing --> closed: close
    failed --> closed: close
```

## 24. BLOCK (doc only)

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| BLOCK-1 | visible | Block X (card sheet, knock) | blocked | chat and card removed, toast |
| BLOCK-2 | blocked | other side | blocked | they see "X left"; the chat ends. After Leave and block they first see "X stepped away", and "X left" 15 seconds later |
| BLOCK-3 | blocked | they write | blocked | their message is refused |
| BLOCK-4 | blocked | they post in the room | blocked | I do not see it |
| BLOCK-5 | blocked | Me, Blocked people | blocked | the name, kept on this device, with Unblock |
| BLOCK-6 | blocked | Unblock | unblocked | at once, no confirm; the row says "name is unblocked." with Undo; their card is back |
| BLOCK-7 | unblocked | Undo | blocked | the row has Unblock again; their card goes |
| BLOCK-8 | visible, in their chat | Leave, then Leave and block X | blocked | blocked at once; the chat and its kept copy gone from the screen and the device; toast with Undo for 10 seconds; they only see "X stepped away" |
| BLOCK-9 | blocked from the Leave sheet | Undo in the toast | unblocked | the chat is back as it was on both sides: open, the same messages and closeness; their card is back |
| BLOCK-10 | blocked from the Leave sheet | 10 seconds pass without Undo | blocked | the toast goes; nothing of the chat is kept on this device; their chat ends ("X left") 15 seconds after the block |
| BLOCK-11 | blocked from the Leave sheet, then either page reloaded, or they left | Undo | unblocked | the chat comes back ended, with its messages; Knock again works once they are here. Their join comes at once only if they are online and neither blocks the other; after they left it comes when they are back, and after they blocked back it does not come. Go test: TestUndoThatCannotKeepTheChatSendsAJoinOnlyIfTheyAreHere (internal/chat) |
| BLOCK-12 | two people blocked from the Leave sheet, within 10 seconds | Undo in the first toast | first unblocked | the first chat is back; the second toast stays, with its own Undo |
| BLOCK-13 | blocked from the Leave sheet, then Leave Drift, and someone else signs in on that page within 10 seconds | Undo in the old toast | blocked | nothing happens: the toast goes, no chat comes back for the new person, and no block is lifted |

The server never lists blocks, so this device keeps the names
(`drift.blocked.<id>`). A block made on another device is not listed.

```mermaid
stateDiagram-v2
    [*] --> visible
    visible --> blocked: block
    blocked --> unblocked: Unblock (Me, Blocked people)
    unblocked --> blocked: Undo
    blocked --> unblocked: Undo after Leave and block, the chat back (10 s)
```

## 25. SESSION (doc only)

How a session in a tab ends, or moves to another tab.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| SESSION-1 | room | Me, Leave Drift, confirm | enter | "You left the room."; the device forgets the card |
| SESSION-2 | room | kicked or banned | enter | the server's words; the card stays ("Continue as"); after a kick, Continue as takes the same name back at once, because a kick holds no name (SESSION-13) |
| SESSION-3 | room | muted | room | toast |
| SESSION-4 | away | REJOIN_GRACE ends, someone takes my guest name, I reload | enter | "someone took your name while you were away" |
| SESSION-5 | room (tab A) | tab B opens | elsewhere | "Drift is open in another tab." |
| SESSION-6 | elsewhere | Use here | room | the other tab steps aside |
| SESSION-7 | elsewhere (tab A) | Leave Drift in tab B | enter | "You left the room." in both tabs |
| SESSION-8 | desk (tab A) | tab B opens | elsewhere | today it keeps the socket (finding F1) |
| SESSION-9 | room | socket drops | room | reconnects; chats and the feed come back |
| SESSION-10 | room | reload | room | open chats and a waiting knock come back |
| SESSION-11 | room, an open chat | a moderator bans you | enter card | "You have been banned." on the card, never a blank page; the other side's chat ends; a reload and a new sign-in are refused |
| SESSION-12 | away | someone asks for my name (any case) before REJOIN_GRACE ends, then I come back | room | they get "someone here is using that name"; my session and name are as I left them. The name waits only after a visit of `NAME_HOLD_AFTER` (a minute); a shorter one keeps only a wait already running, until its old end (finding F35). Go tests: TestNameWaitsForItsOwnerThroughTheGrace, TestNameIsFreeOnceTheGraceEnds, TestOnlyARealVisitHoldsTheName (internal/chat) |
| SESSION-13 | room | Leave Drift, then someone enters with my name | enter | the name is free at once: only a dropped connection holds it, never Leave, a new password, a deleted account, a kick or a ban. Go test: TestLeavingOnPurposeHoldsNoName (internal/chat) |
| SESSION-14 | room; this browser also keeps notes from an older build and the chats and blocked list of an earlier guest visit | Me, Leave Drift, confirm | enter | every account's chats, letters, nicknames, blocked people and opened view-once photos go, with the keys older builds left and the tab's saved place; only the device number and the sound and photo settings stay (finding F29) |

```mermaid
stateDiagram-v2
    [*] --> room
    room --> enter: leave / kicked
    room --> elsewhere: other tab
    elsewhere --> room: use here
    room --> room: drop / reload
    room --> away: connection stays down
    away --> room: back within REJOIN_GRACE, name kept
    away --> enter: back too late, name taken
```

## 26. DESK (doc only)

The control panel for staff. Every page loads the same way.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| DESK-1 | room | #desk, staff | overview | |
| DESK-2 | room | #desk, not staff | room | no permission |
| DESK-3 | any page | Back to chat | room | |
| DESK-4 | loading | ok | ready | |
| DESK-5 | loading | ok, empty | empty | reports, words, audit say why |
| DESK-6 | loading | error | failed | the error in words, Try again |
| DESK-7 | failed | Try again | loading | |
| DESK-8 | overview | refresh fails | overview | "Could not refresh. Showing numbers from..." |
| DESK-9 | reports | Remove message | reports | reloaded, toast |
| DESK-10 | reports | Dismiss | reports | reloaded, toast |
| DESK-11 | reports | Ban | confirm | asks first |
| DESK-12 | confirm | Cancel | reports | nothing sent |
| DESK-13 | confirm | Ban | reports | reloaded |
| DESK-14 | any | action fails | same | toast, page kept |
| DESK-15 | people | search | people | "Nobody online has a name with..." when none |
| DESK-16 | people | Kick | people | they leave the list |
| DESK-17 | words | add, empty or a phrase as mask | words | local error, nothing sent |
| DESK-18 | words | add a word already there | words | the server's words |
| DESK-19 | words | add or remove | words | reloaded |
| DESK-20 | staff | moderator | hidden | admin only |
| DESK-21 | staff | change role | confirm | |
| DESK-22 | audit | Unban | audit | reloaded |
| DESK-23 | people | Mute 30 min | people | the row says "Muted until" and offers Unmute |
| DESK-24 | people (muted) | Unmute | people | toast "can write again", Mute is back |
| DESK-25 | rooms | moderator | hidden | admin only |
| DESK-26 | rooms | Open room | rooms | reloaded, toast; everyone gets the new list |
| DESK-27 | rooms | open a name that is taken or not allowed | rooms | the server's words in the form |
| DESK-28 | rooms | Rename | sheet | a refused name keeps the sheet open and says why |
| DESK-29 | rooms | Close | confirm | says who moves to the main room; the main room has no Close |
| DESK-30 | confirm | Close room | rooms | reloaded, toast; the room leaves every picker |
| DESK-31 | people | possible ban evasion listed | people | a box above the list names each account and the banned one, "Same browser" (strong) or "Similar device" (weak); the row of anyone online is marked |
| DESK-32 | any page | a socket connects | same | it carries this browser's random id (kept across reloads) and a hash of coarse traits, for the evasion signal |
| DESK-33 | people | trust scores loaded | people | each row shows "Karma N · band" (low and trusted coloured); its title lists why, largest first |
| DESK-34 | staff, two-step off | any staff tool (desk page or /admin call) | refused | 403 with code two_step_needed: "turn on two-step sign-in first: open Me, then Two-step sign-in"; a password alone reaches nothing |
| DESK-35 | Me | Two-step sign-in | setup sheet | the key in groups of four, an "Add to authenticator app" otpauth link, and a code box |
| DESK-36 | setup sheet | wrong code | refused | "That code is wrong or already used" under the form; still off |
| DESK-37 | setup sheet | right code | enter card | every session signed out (the old token gets 401); the note says to sign in again with a code |
| DESK-38 | sign-in, staff with two-step on | right password | code asked | a code box appears in place; the password stays typed |
| DESK-39 | code box | wrong or reused code | refused | the message is under the code box; a code works only once |
| DESK-40 | code box | right code | room | signed in; the control panel loads |
| DESK-41 | Switches page | Pause | paused | toast, the row says "Paused" with an icon (not colour alone), an audit row; the paused way in answers 503 with a plain "paused for a short while" |
| DESK-42 | Switches page, paused | Turn back on | on | toast, the row says "On"; sign-ups work again |
| DESK-43 | Staff page (admin) | Reset two-step | confirm, then reset | the person is signed out and must set up a new code; an audit row |
| DESK-44 | Me, two-step on | Two-step sign-in | info panel | says it is on and to ask the admin after losing the phone; no new secret is made |
| DESK-45 | any page | a JavaScript error | overview | the overview's "Page errors" lists it with its count and script path (no query string, no extension errors, nothing anyone typed); each kind once per page load, five at most |
| DESK-46 | any page | taps on counted buttons, then the tab hides | overview | the page sends only `{events: {name: count}}` (no id, nothing typed); the overview's "Taps, last 24 hours" goes up |
| DESK-47 | reports | the queue loads | reports | sorted by the most urgent reason (under 18, nudity, violence, hate, harassment, scam, spam, other), then the longest waiting; each card says how long it waited, in red with words past the 1 hour target |
| DESK-48 | people | an account Drift banned by itself on a similar device | people | listed in the evasion box with "banned automatically until" its end (at most 7 days); when the ban it matched lasts longer, "Same ban as X" asks first, then gives X's ban (permanent when X's is, else to the minute) and the row leaves the box |

```mermaid
stateDiagram-v2
    [*] --> loading
    loading --> ready: ok
    loading --> empty: ok, empty
    loading --> failed: error
    failed --> loading: try again
    ready --> ready: action
    ready --> confirm: ban / role
    confirm --> ready: cancel / confirm
```

## 27. PUBLIC (doc only)

Pages anyone can open without a card.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| PUBLIC-1 | / | load | enter screen | the landing form, no errors |
| PUBLIC-2 | /chat-with-strangers | load | page | title, h1, canonical |
| PUBLIC-3 | /anonymous-chat | load | page | |
| PUBLIC-4 | /talk-to-strangers | load | page | |
| PUBLIC-5 | /random-chat | load | page | |
| PUBLIC-6 | /terms | load | page | |
| PUBLIC-7 | /privacy | load | page | "Stored in your browser" names everything the browser keeps (past chats with their caps, letters, nicknames, blocked people, opened view-once photos, settings, the tab's place, the device number) and says Leave removes it, earlier visits too. Go test: TestPrivacyNamesWhatTheBrowserKeeps (internal/site) |
| PUBLIC-8 | /robots.txt | load | text | keeps crawlers out of /admin, /media, /ws |
| PUBLIC-9 | /sitemap.xml | load | xml | lists every page; with no `PUBLIC_URL` there is none (404) and robots.txt names none |
| PUBLIC-10 | /faces | load | faces | a face for the default name |
| PUBLIC-11 | /faces | type a name | faces | the face changes |
| PUBLIC-12 | /faces | pick a gender | faces | the face changes |
| PUBLIC-13 | /faces | New names | faces | the wall changes |
| PUBLIC-14 | /faces | Use this name | enter screen | the name is filled in |

```mermaid
stateDiagram-v2
    [*] --> loading
    loading --> page: 200
```

## 28. PHONE (doc only)

On a phone (960 px wide or less) Tonight, Lounge and Chats are tabs along
the bottom; a wide screen has the same three in the top bar.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| PHONE-1 | any | Tonight tab | tonight | |
| PHONE-2 | any | Chats tab | chats | |
| PHONE-3 | any | Lounge tab | lounge | mentions badge clears |
| PHONE-4 | tonight | Knock | chats | that chat open |
| PHONE-5 | chats | Back | chats | the list |
| PHONE-6 | not lounge | @me in the Lounge | same | "@1" badge on Lounge |
| PHONE-7 | not chats | message in | same | count on Chats |
| PHONE-8 | any | layout | same | no sideways scroll at 375 px |
| PHONE-9 | enter | layout | enter | the card fits |
| PHONE-10 | lounge | knock in | lounge | the toast does not cover the box |
| PHONE-11 | any screen | a 100-letter word in a message, About or tag | same | it wraps inside its box; nothing scrolls sideways at 375 px |
| PHONE-12 | any screen | Arabic or Hebrew text in a message, About, letter or knock | same | it reads right to left from its own first letter, punctuation in place (CSS unicode-bidi: plaintext) |
| PHONE-13 | any screen | tap a text box | same | no zoom: every text box is 16 px or more (iPhone Safari zooms in under 16 px; seen on an iPhone 12, iOS 27) |
| PHONE-14 | lounge | a line from staff with a long name (32 characters) | same | the name is cut with "..." and the staff badge stays whole beside it: on the line, in the @ list, in the chat header and in the chat list; the chat stays as wide as the screen, with Leave on it; the person sheet shows the whole name (finding F24) |

```mermaid
stateDiagram-v2
    [*] --> tonight
    tonight --> lounge: tab
    tonight --> chats: knock / tab
    lounge --> tonight: tab
    lounge --> chats: tab
    chats --> tonight: tab
```

---

## 29. ROOM (doc only)

Which public room the Lounge shows. The server puts everyone in the main
room, their country's and city's rooms and a room for each tag on their
card, all at once, and names the room to show first: the most specific
place room with 5 people in it, else the main room. The Lounge shows that
one room, with no picker (the Tonight design). Admins still open and
close rooms on the desk. The Lounge is text only.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| ROOM-1 | any | hello | lounge | the room the server names first, titled "Lounge" (main) or "Place lounge" |
| ROOM-5 | in a room that closes | room closes | main | back in the main room, toast "X closed. You are back in Y." |
| ROOM-10 | any | hello from a place or with tags | lounge | in the main, country, city and tag rooms at once; lines from rooms not shown stay quiet |
| ROOM-11 | lounge | a photo sent anyway (raw frame) | refused | UNSUPPORTED "rooms are text only; send photos in a private chat" |
| ROOM-12 | lounge | look at the composer | lounge | no Share, file input or microphone |
| ROOM-13 | lounge | tap the room title | rooms sheet | your rooms first (Lounge, places, tags), then rooms you could join; the room on screen says Showing |
| ROOM-14 | rooms sheet | tap another room | lounge | that room is on screen, titled with its name; its lines show |
| ROOM-15 | rooms sheet | Leave a room | rooms sheet | it moves to More rooms; its lines stop; leaving the room on screen goes back to the main room |
| ROOM-16 | rooms sheet | Join a room | rooms sheet | it moves to Your rooms; its history arrives |
| ROOM-17 | rooms sheet | look at the main room | rooms sheet | no Leave: the main room is always there |
| ROOM-18 | lounge | lines in a room not on screen | lounge | quiet; the sheet shows "N new" on that room |
| ROOM-19 | lounge | Leave or Join a room, then the socket reconnects | lounge | the choice stays: a left room is still under More rooms and sends no lines; a joined one is still yours (kept in server memory until a restart) |

```mermaid
stateDiagram-v2
    [*] --> lounge
    lounge --> main: its room closes
```

## 30. VOICE (doc only)

A voice note, from Share, Voice note to someone playing it
(web/media/voice.js). Share shows only in private chats once both chose
to get closer (the Lounge is text only). The server re-encodes each note with
ffmpeg and measures it.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| VOICE-1 | idle | Share, Voice note | recording | the browser asks for the microphone; refused: toast, stay idle |
| VOICE-2 | recording | Cancel or close | idle | nothing is sent; the microphone is let go |
| VOICE-3 | recording | Stop, or 60 seconds | listening | the sender hears it back; under 0.7 s: "too short", nothing to send |
| VOICE-4 | listening | Send voice note | sent | uploads, then sends `media_id`; a refusal stays in the sheet |
| VOICE-5 | open chat, not close | look for Share | none | no button; a note sent anyway is refused by the server |
| VOICE-6 | received | tap play | playing | fetched with the token on the first tap, shown with its length before |
| VOICE-7 | received, play once | tap play | played | plays one time; "Played", the button goes off |
| VOICE-8 | played | tap again | played | nothing; the server answers 410 to a second open |

```mermaid
stateDiagram-v2
    [*] --> idle
    idle --> recording: Share, Voice note
    recording --> idle: cancel
    recording --> listening: stop or 60 s
    listening --> sent: send
    sent --> playing: tap play
    playing --> played: ends (play once)
```

---

## Coverage list

Every row above is one (state, event) pair. Its id is the first column.
The suite reads the ids from this file, so this file is the one list. A
test names the ids it walks:

```js
test('report a room message', ['REPORT-1', 'REPORT-2', 'REPORT-3', 'REPORT-4', 'REPORT-5'], async (t) => { ... });
```

At the end the runner prints every id with one of:

- **passed**: a test walked it and saw the next state on the page.
- **passed (fake server)**: walked against canned `/admin/*` answers,
  because there is no staff account to test with.
- **passed (fake frame)**: the page got a frame the real server only sends
  after a staff action (kick, ban), given to it by the test.
- **failed**: a test walked it and the page was wrong.
- **not covered**: no test yet, with the reason.

## Findings from walking the models

States with no exit, exits nobody designed, places where the code and the
old doc disagree, and bugs the suite found when it ran. "Fixed" means the
fix was small, and a test failed before it and passes after it.

| id | Finding | Where | Severity | Status |
| --- | --- | --- | --- | --- |
| B1 | A reload, or any dropped socket, ends every private chat and drops every waiting knock. The hub deletes a person's doors as soon as their socket closes, so the other side sees "X left" and the chat is gone. docs/chat-states.md says a reload keeps them, and the client is built for that (`syncChat`). Repro: open a chat between A and B, reload A. | internal/chat/lifecycle.go `unregister` | 3 | fixed: chats wait `REJOIN_GRACE` (45 s) for the person to come back; test `chats: a reload keeps...` |
| B2 | Sending a photo again from Recent breaks its Recent tile: the new entry is saved without a thumbnail (`rememberRecent` reads `thumb_url`, a recent has `thumb`). The next picker asks for `/undefined`, logs a 404, and the tile disappears. Repro: send a photo, open the picker, tap it in Recent, open the picker again. | web/media/media.js | 2 | fixed: `rememberRecent` takes either field; test `images: the picker's Recent tab: send again` |
| F1 | A staff member's desk tab never stepped aside. Opening the room in a second tab made both tabs take the one socket in turn. `SCREEN` had no `desk -> elsewhere` move, and app.js only stepped aside on the room. | app.js, state.js | 3 | fixed |
| F2 | docs/chat-states.md draws `CONN` and `SCREEN` without some moves the code has: `boot -> desk`, `enter -> desk`, `elsewhere -> desk`, `idle -> closed`, `closed -> closed`, and the self moves (`room -> room`, `desk -> desk`). Its `LADDER` has no `face -> close` and no self moves. | docs/chat-states.md | 1 | fixed |
| F3 | docs/chat-states.md says `declined -> outgoing: I knock again`, and its panel table says "Knock again". The code has `declined -> incoming` (they knock on me) and no button; the server refuses a second knock. The code is right; the old doc is wrong. | docs/chat-states.md | 1 | fixed |
| F4 | There is no way to unblock. The server has `unblock`, but no screen sends it. A block made by mistake lasts for good. Now my card lists the people I blocked on this device, with Unblock and Undo. | blocks.js, me.js | 2 | fixed |
| F5 | A message typed while the socket was down was lost: `send()` showed "Reconnecting..." and dropped it, but the box was cleared anyway. The same for a knock, a reply and a letter. | controls.js, socket.js, room/letters.js | 3 | fixed |
| F6 | A reconnect wiped the half-typed room message: `hello` redraws the whole room. | room/shell.js | 2 | fixed |
| F7 | When the server stays down, the client retries forever with a toast each time. Nothing on the page says "offline". Now `CONN` has `reconnecting` and `offline`; the offline bar shows once a reconnect fails too, with Try now. | socket.js, state.js, offline.js | 2 | fixed |
| F8 | If the saved login cannot be checked at boot (network error), the enter screen shows the error and a form for a new card. There is no "Try again" for the saved login; a reload is the only way back. Now Try again resumes it. | app.js, enter.js | 2 | fixed |
| F9 | A letter the server refuses (one already waiting, CONFLICT) is lost: the sheet closes before the answer comes. Now the sheet waits for the answer and keeps the words. | room/letters.js, socket.js, controls.js | 2 | fixed |
| F10 | When saving an aura, "who can knock" or "hide my gender" fails, the sheet keeps showing the new choice, though it was not saved. Now the control goes back to the saved value. | me.js | 2 | fixed |
| F11 | Reports of a photo by its media id (`target_type: media`) exist in the server, but no screen sends one. The client never learns a media id: images come as ticket URLs, and the `Revealed` card has no photo id. A photo is reported through its message; the viewer's button now reads "Report photo". A profile photo seen after getting closer can only be reported through the person. Needs the server to send media ids. | server, shots.js | 1 | fixed: images carry `media_id` and the close card `photo_id`; Report photo sends `target_type: media` from the viewer and from the sheet; test `report: a room photo and a profile photo...` |
| F12 | `asked` on the ladder cannot be taken back. The server has no command to withdraw it, so the bar now says "Your ask stays until they answer." Withdrawing is a follow-up that needs the server. | room/thread.js | 1 | open; the UI says it plainly |
| F13 | `ONCE` has `sealed -> spent`, but no code sends it; `markSpent` redraws the bubble directly. The table and the code disagree on who moves the bubble. The doc no longer draws it; the table line in private-image.js should go. | private-image.js | 1 | fixed: the move is gone from the table |
| F14 | A chat's `past` phase (a kept chat from an earlier visit) is set outside the `CHAT` table and is not in the old doc. Now `past` is a state of the table with no moves, and both docs draw it. | state.js | 1 | fixed |
| F15 | The proof of work showed the browser's own "Failed to fetch" when the challenge could not be fetched at all. | pow.js | 2 | fixed |
| F16 | "Knock" shows on everyone's card, even people who take no knocks or only members' knocks. You learn it only after writing the knock. A card does not carry `knocks_from`, so the client cannot know before it tries. Needs the server to add it to the Card. | server, room/people.js | 1 | fixed: a Card has `knocks_from` (left out for anyone); Knock is off with the reason on the card and the sheet; test `chats: Knock is off...` |
| F17 | A muted person gets a toast once. The box keeps taking messages, and each one comes back "you are muted for now". There is no muted state with an end time. | frames.js | 1 | open |
| F18 | Knock times are whole seconds. With two knocks in the same second, "Answer newest" opens the older one. Now the tray orders knocks by message id. | room/knocks.js | 1 | moot: the tray was cut with the Tonight design (Dec 5, 2026) |
| F19 | A kept chat did not offer "Knock again" when the other person came back: a presence join did not redraw a past chat. | frames.js | 2 | fixed |
| F20 | A member sent back to the enter screen (kicked, or the login ran out) did not get the sign-in sheet: the check read a draft field set only at page load, so it was empty after signing in on that page. Now it reads the card kept on the device, and fills in its email. | session/enter.js | 2 | fixed; test `entry: a guest saves the card...` |
| F21 | The sign-in, Save my card and account forms let the browser check the email field first, so a bad email showed the browser's own bubble and never the server's words ("a valid email is required"). The forms now leave checking to the server, like the enter card. | session/enter.js, ui/me.js | 1 | fixed |
| F22 | On a Tonight that was built empty, people who joined later never appeared: the empty pane had no strip for them, and the join was dropped instead of rebuilding the pane. | room/people.js | 3 | fixed (before this plan update); test `room: Tonight fills and empties...` |
| F23 | The tag hint on the enter card ("Tags use letters, numbers, spaces, _ and -.") stayed on screen after the refused tag was fixed: the red message style beat the `hidden` attribute. And sending a half-filled card removed the hint for good, so the next refused tag stayed in the box with no reason given. Now `hidden` hides it, and the card clears only its own field messages. | style.css, session/enter.js | 2 | fixed; test `entry: hashtags are taken...` (ENTRY-34) |
| F24 | On a phone a long staff name broke apart: the staff badge fell to a row of its own under the name on a room line and in the @ list, and the chat list and chat header hid it. The person sheet's name ran off the sheet, and a long name in a waiting knock made the chat wider than the screen, with Leave off it. Now a long name is cut with "..." and the badge stays whole beside it, the sheet wraps the name, and the phone's chat column stays as wide as the screen. | ui/person.js, style.css | 2 | fixed; test `phone: a long staff name is cut, never its badge` (PHONE-14) |
| F25 | Staff could mute someone from their card sheet but not unmute them; only the desk's people list had Unmute. The sheet knew nothing about mutes, so Mute on someone muted for 24 hours for spam would cut the mute to 30 minutes. Now the sheet asks the server who is muted each time it opens (one loader, shared with the desk) and shows "Muted until" with Unmute in place of Mute; Mute stays off until the answer comes. | room/people.js, desk/moderation.js | 2 | fixed; test `card sheet: staff see Unmute in place of Mute on someone muted` (PERSON-12). Still open: that test uses the fake desk, and the real `GET /admin/mutes` query (`admin.Service.Mutes`) has no Go test yet |
| F26 | An open card sheet kept the Knock it was opened with. When they took knocks from members only, Knock stayed on and the knock bounced; when they opened up, it stayed off; when they left, it led to an empty Chats tab; when they knocked on me, it still said Knock. A sheet left open over a dropped connection stayed wrong too. Now the Knock is drawn again from state on every change to that person, on any tab, and after each hello; once they leave it reads "Not here now". | room/people.js, session/frames.js | 2 | fixed; tests `card sheet: Knock follows their setting...` (PERSON-13) and `card sheet: Knock is right after my connection drops...` (PERSON-14) |
| F27 | The inventory at the top of this file is out of date. On Dec 7 the machine tables held 409 id rows, but the Moves column added up to 347 and the line under it said 357. 19 machines were off: DESK says 30 and has 47 rows, ENTRY says 23 and has 34, ROOM says 5 and has 12. Found while adding LETTER-13. Count the rows of each table again once the Dec 7 fixes are all in. | docs/test-plan.md | 1 | fixed: counted again on Dec 7 with every row of that batch in. Each machine's Moves is its number of id rows, 423 in all, as the line under the table now says. The States column was not changed |
| F28 | The browser's repeat check gave every line without letters the same key, so four different emoji in a row got "You already sent that", while the server did not count such lines at all. Now a line with no letters is its exact text in the browser and on the server, so different emoji go out, and the same one a 4th time is held back, even with an invisible character added (the server drops those before it compares). | web/room/sendguard.js | 2 | fixed; test `room: lines without words count by their exact text` (COMPOSER-14) |
| F29 | Leave left things in the browser. When nicknames came (d22ec9b), their key took the old notes key's place in the list of keys Leave removes, so notes from older builds stayed. The tab's saved place (the open chat) stayed after the session ended. And Leave removed only the account signed in, but a guest who comes back after the 24-hour login is a new account, so earlier visits' chats, nicknames and blocked lists stayed for good. Now Leave removes every Drift key except the device number and the sound and photo settings, so no key can be left out again, and every session end clears the place. | web/session/session.js, web/core/keys.js | 2 | fixed; test `entry: a guest saves the card, leaves, and signs in` (SESSION-14), unit test tools/e2e/unit/keys.test.mjs |
| F30 | An automatic ban on a similar device (the same screen, time zone, languages, cores and platform, from the banned account's address) copied the first ban's end, which can be forever. Phones of one model share those traits and many people share one address, so a stranger could be banned for good with nobody looking: the desk's evasion box left out every banned account. Now only the same browser copies the whole ban. A similar device gets at most 7 days, like a network ban, and the box lists it with "banned automatically until" and "Same ban as X". | internal/moderation, internal/device, web/desk | 3 | fixed (review note 9); Go tests `TestAutoBanCopiesTheWholeBanOnlyForTheSameBrowser`, `TestSuspectsListsAnAutomaticBanOnASimilarDevice`, `TestUpgradeAddsMatchedUser`, and the browser test `desk: an automatic ban on a similar device is listed and can get the full ban` (DESK-48). Still open: review note 31 |
| F31 | Two Leave and blocks within the Undo time shared one toast. The second took the first one's place, so the first block could no longer be undone, and the Undo left on screen unblocked only the second person. Now each Leave and block has its own toast, and its own chat kept for Undo. | web/room/people.js | 2 | fixed (review note 7); test `closeness: two Leave and blocks in a row each keep their own Undo` (BLOCK-12) |
| F32 | Toasts stay on screen after Leave Drift. So after a Leave and block, Leave Drift, and someone else signing in on the same page within 10 seconds, the old toast's Undo unblocked that person for the new account, lifting a block of their own if they had one. Once Undo brings the chat back, it would also have shown the old account's chat, with its messages, to the new person. Now Undo works only for the account that left the chat. | web/room/people.js | 2 | fixed (review note 7); test `closeness: an Undo left by someone who left Drift does nothing for the next person` (BLOCK-13) |
| F33 | A moderator's ban did not always take an automatic ban on a similar device off the desk's evasion box. The automatic ban copies every browser the account was seen on, one maybe 6 days before. Once the janitor forgot that browser (7 days after it was last seen), only the banned list still had it, and a later ban reached only the browsers still recorded. So that row kept naming the first ban: the box went on showing "banned automatically until" for a moderator's permanent ban, or offered "Same ban as" again after a shorter one, and the row could outlive a shorter ban. Now a ban gives its terms to every row the account has on the list, in one transaction, and the box counts an automatic ban's mark only while that ban runs. | internal/device | 2 | fixed (review note 9); Go tests `TestModeratorBanReachesBrowsersNoLongerRecorded`, `TestSuspectsIgnoresTheMarkOfAnEndedAutomaticBan` |
| F34 | When deleting a banned person's letters failed (for example, the database stayed busy for 5 seconds), a ban stopped right after the kick: no karma, no reports closed, no audit row. An automatic ban on the same browser can last for good, is not in the evasion box, and nothing runs it again, so nobody could find it or lift it from the desk. The letters still arrived too. Now the ban finishes and answers as a success; the server logs the failed delete, since an error would only get the ban sent again and counted twice. No letter from someone banned is delivered while the ban runs, and the next janitor sweep (every 10 minutes) deletes the letters, so they do not arrive when the ban ends either. | internal/moderation, internal/letters, internal/janitor | 2 | fixed (review notes 10 and 41); Go tests `TestBanKicksEvenWhenLettersFail`, `TestAutoBanIsLoggedEvenWhenLettersFail` (internal/moderation), `TestDueHoldsBackABannedWritersLetters`, `TestDropPendingFromBanned` (internal/letters), `TestSweep` (internal/janitor). Only a ban that ends, or is lifted, before the next sweep still lets the letters through |
| F35 | The name hold could keep names from everyone. Every closed socket held its name for 10 minutes, however short the visit, and each reconnect started the 10 minutes again. A script that connected for a moment every few minutes kept a name for as long as it liked, while never being seen in the room, so nobody could report it and staff could not find it. Now only a visit of a minute (`NAME_HOLD_AFTER`) holds the name. A shorter visit keeps only a hold that was already running, until its old end, and a new socket that takes over from a live one goes on with the same visit. | internal/chat | 3 | fixed (review notes 8 and 24); Go tests `TestOnlyARealVisitHoldsTheName` (internal/chat) and `TestNameHoldAfter` (internal/config). The browser name tests (SESSION-2, SESSION-4, SESSION-12, SESSION-13) first wait out the suite's 1 second (`stayForNameHold`), so they still test a held name |
| F36 | Leave and deleting an account left a face for everyone the person saw in the browser's cache, for up to a year, with each person's name in its web address. On a shared computer the next person could read who the first one saw on Drift. The privacy page said Leave removes everything Drift keeps in the browser. Now every answer to Leave, and the answer to a delete that worked, carry `Clear-Site-Data: "cache"`, so the browser empties Drift's cache where it can, and the privacy page lists the faces. A delete refused for a mistyped name leaves the cache alone, since the person is still signed in. | internal/auth, internal/httpx, internal/site | 2 | fixed (review note 12); Go tests `TestLogoutRevokesEveryToken`, `TestDeleteAccount` (internal/auth), `TestClearSiteCache` (internal/httpx), `TestPrivacyNamesWhatTheBrowserKeeps` (internal/site) |
| F37 | The privacy page, dated 2026-12-07, said face blurring runs on Drift's server and that fonts come from Google Fonts. Faces are blurred in the browser, with a face detector Drift serves itself, and the fonts are Drift's own. The page now says so and no longer names Google. | internal/site | 1 | fixed (review note 12); Go test `TestPrivacyNamesOnlyTheOtherServicesUsed` |
| F38 | Block on a card sheet saved the person as "?" in Me, Blocked people when they had left while the sheet was open and there was no chat with them. Since F26 the sheet stays open after a leave, with Block and Report, but Block looked for the name only among the people online and the chats, and they were in neither. Blocked people is the only way back from a block, and a "?" row does not say whom it would unblock. Now the sheet passes on the name it shows. | web/room/people.js | 2 | fixed (review note 16); test `card sheet: Knock is right after my connection drops and comes back, and Block keeps their name` (PERSON-14, PERSON-4) |
| F39 | CHAT-17 said the old messages are cleared when they come back. Since d22ec9b they stay, above a divider (markRestart), and BLOCK-11 said so, so the plan said two opposite things. The test that claimed CHAT-17 never walks it: after its reload the chat is `past`, and Knock again starts a new one. | docs/test-plan.md, tools/e2e | 1 | fixed; CHAT-17 now says what the code does, and `closeness: Undo after the other side reloaded brings the chat back ended` claims it: it sees the old message and the divider, then knocks again |

Severity: 1 cosmetic or doc, 2 minor, 3 major, 4 blocker.

Two server rules changed while this plan was written, and the plan follows
them: only members, and guests older than 30 minutes, count toward hiding
a reported line (`REPORT-13`, `REPORT-15`); and with no `PUBLIC_URL` there
is no sitemap (`PUBLIC-9`). SPEC.md section 7 says so too.
