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
  A fake is used only where a test needs a set starting point, like a desk
  that already holds known reports, banned words and log rows
  (`tools/e2e/lib/fake-desk.mjs`). The suite's server makes a fresh admin
  each run, so staff sign-in is tested against the real server
  (`tools/e2e/tests/13-staff.mjs`).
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
| 1 | SCREEN | web/core/state.js | code | 5 | 18 |
| 2 | CONN | web/core/state.js, web/session/offline.js | code | 7 | 21 |
| 3 | CHAT | web/core/state.js | code | 7 | 23 |
| 4 | LADDER | web/core/state.js | code | 4 | 11 |
| 5 | ONCE | web/media/private-image.js | code | 4 | 8 |
| 6 | ENTRY | web/session/enter.js, app.js | doc only | 5 | 50 |
| 7 | COMPOSER | web/room/shell.js | doc only | 3 | 16 |
| 8 | FEED | web/room/feed.js | doc only | 2 | 12 |
| 9 | MENTION | web/ui/mentions.js, web/core/roompeople.js | doc only | 2 | 24 |
| 10 | UPLOAD | web/media/media.js | doc only | 5 | 25 |
| 11 | SHARE | web/media/media.js | doc only | 3 | 7 |
| 12 | PHOTO | web/media/shots.js | doc only | 6 | 22 |
| 13 | PEOPLE | web/room/people.js, tonight.js | doc only | 3 | 17 |
| 14 | PERSON | web/room/people.js | doc only | 2 | 25 |
| 15 | KNOCK | web/room/knocks.js, chats.js | doc only | 3 | 6 |
| 16 | CHATS | web/room/chats.js, thread.js | doc only | 3 | 18 |
| 17 | LEAVE | web/room/thread.js | doc only | 2 | 7 |
| 18 | LETTER | web/room/letters.js, thread.js | doc only | 6 | 14 |
| 19 | REACH | web/ui/reach.js | doc only | 2 | 8 |
| 20 | ACCOUNT | web/ui/me.js | doc only | 4 | 16 |
| 21 | CARD | web/ui/me.js | doc only | 4 | 27 |
| 22 | SOUNDS | web/ui/me.js, sounds.js | doc only | 2 | 6 |
| 23 | REPORT | web/ui/report.js | doc only | 5 | 20 |
| 24 | BLOCK | web/room/people.js, web/ui/blocks.js | doc only | 3 | 13 |
| 25 | SESSION | web/session/session.js, app.js | doc only | 4 | 23 |
| 26 | DESK | web/desk/desk.js, overview.js | doc only | 5 | 68 |
| 27 | PUBLIC | internal/site, web/faces.* | doc only | 2 | 18 |
| 28 | PHONE | web/room/layout.js | doc only | 3 | 19 |
| 29 | ROOM | web/room/rooms.js | doc only | 2 | 21 |
| 30 | VOICE | web/media/voice.js | doc only | 5 | 10 |
| 31 | CALL | web/room/call.js, callflow.js, link.js, linkflow.js | code | 5 | 31 |
| 32 | RECEIPT | web/room/receipts.js | doc only | 2 | 3 |

32 machines, 607 moves (counted 2026-12-13). Each move has an id below. Three small sets of rows sit inside a bigger table and are counted with it: AWAY and NOTE with CONN, CITY with CARD, DIRECT with CALL. Two more tables in the code have no rows here because they are pure and tested without a page: BROWSE (web/room/browse.js, the order profiles are looked through) and PLACE (web/core/place.js, the tab and the open chat); both are drawn in docs/chat-states.md. The PROMISE and NOTE
machines, the knock tray and the chat menu were cut with the Tonight design
(docs/design/tonight/README.md); REACH and ACCOUNT are new. SHARE offers Photo, Voice note and GIF.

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
| SCREEN-18 | elsewhere | elsewhere | elsewhere | the address hash changes: the screen stays; no room is drawn without a connection |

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
| CONN-20 | reconnecting, waiting for the device signals | the login changes (a new password) | live | the socket opens with the new login; the wait never ends the reconnect |
| AWAY-1 | open chat, the other side's connection drops (a locked phone) | presence leave | away | no toast on any screen; the chat header and the Chats list say "Away, chat stays open" and the green online dot goes; it comes back with them |
| NOTE-1 | any screen, 320 to 1280 px wide | a note shows: short, a 32-character name with See or Undo, a long error, a word with no break, two at once; also when my own name is 32 characters | same | the first note is inside the top bar (an error starts in the bar and may grow down, since it shows all its words), in the middle of the screen, clear of the brand, the tabs and Me; no note runs off the screen; a second note sits under the first and off Me; the page never scrolls sideways |
| NOTE-2 | a note is up | it closes (its time is over, its close button, or the reason is gone) | gone | the note is gone at once; a copy in its place shrinks back into the bar in 0.2 s, the opening animation in reverse. The copy takes no taps, is not read out, and has no key |
| NOTE-3 | a note has just closed | a new note under the same key | the new note | the new one is a note of its own and stays; the copy of the old one still goes |
| NOTE-4 | a note is up, the device asks for less motion | it closes | gone | at once, with no copy and no animation |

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
| CHAT-21 | none, declined | opened, message | open | an admin's first line opens the chat with no knock; the server sends the line and the door, in that order |
| CHAT-22 | none | knockSent, to an admin | outgoing | everyone, staff too, still knocks on the admin |
| CHAT-23 | open, outgoing, incoming | left, then returned, while they are online | none | Leave chat: the door closes and both are still here, so the chat is ready for a new knock at once |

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
| LADDER-11 | invited (them) | tap on the "wants to get closer" note | invited | that chat opens with its closer bar (F126) |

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
| ONCE-3 | opening | shown | open | the server gave the photo; the viewer says "Marked with your name", but not on a moving GIF, which carries no name (F86) |
| ONCE-4 | opening | gone | spent | 410 already opened, or removed; the toast is the server's words as a sentence: "Already opened. View-once photos and play-once voice notes open one time." (F85) |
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
| ENTRY-35 | sending | 400 reserved name: a word that calls a room ("Everyone", "any", "here", "4ll") | failed | "that name is reserved", as for a staff word; "Sally", "anya" and "all.night" are taken |
| ENTRY-36 | Sign in tab | right password for an account its owner deleted | failed | a grey note, not a red error: "You deleted this account on <date>." with Keep my account; nothing comes back until it is pressed. With `DELETED_ACCOUNT_DAYS` set the note goes on: "It is erased for good on <date>." A wrong password still says only "Wrong email or password." |
| ENTRY-37 | deleted-account note | Keep my account | room | signs in again and asks to keep it (`restore`); the account is back with its name, card and settings; the audit log says "Brought account back" |
| ENTRY-38 | deleted-account note, staff with two-step on | Keep my account | code asked | the code just used is emptied (each code works once) and the note asks for the next one; signing in with it brings the account back, and back onto the staff list |
| ENTRY-39 | guest tab | read the line under the tabs | editing | "No email needed. If you stop visiting, your card is deleted." It names no time, as `DATA_RETENTION` can be as short as an hour; the privacy page gives it. It once said "Your card is gone when you leave", but Leave Drift only signs the device out, and the server deletes a guest card that long after the last visit (finding F80) |
| ENTRY-40 | load, in a browser that blocks site data | fill the guest tab, submit | room | the card shows and the guest walks in, though even reading `localStorage` or `sessionStorage` throws there. Nothing can be kept, so a reload shows the card again. The page once stayed blank (finding F94) |
| ENTRY-41 | a guest whose chats, nicknames and blocked list are kept in the browser | the 24-hour login runs out; make a new card | room | the new card is a new account, and nobody can be the old guest again, so what the old guest kept in this browser is removed. A member's keys stay, as the member can sign in again, and so does the device number. Before, each day's guest left its chats until Leave, until the browser's storage was full (finding F97) |
| ENTRY-42 | a person who signed in here | Leave Drift, then reload | enter | the guest card is filled in with the name, age, gender and tags last used here, so coming back is one tap; the email is never kept after Leave (the owner's choice, finding F119) |
| ENTRY-43 | enter, a card with something wrong | submit | invalid | besides the line under each field, the island in the top bar says the first problem ("Enter your age.") and counts the rest ("And 2 more below."); it goes when the last field is fixed. A refusal from the server (wrong password, too many tries) shows there too. Mockup: `docs/design/tonight/enter-errors.html` |
| ENTRY-44 | enter, the Guest tab | type a Bio line (optional, 140 characters) | room | the line is on my card for others, on my profile, and in My card under Bio. A new account and a 320 wide phone have no Bio line on the front page, so Enter stays on screen; it is in My card |
| ENTRY-45 | editing | pick an "I am" chip | editing | the face changes colour; a gender error goes |
| ENTRY-46 | editing | type a tag, then a comma | editing | the tag becomes a chip, as with Enter; the comma is not kept |
| ENTRY-47 | editing, tags added, the box empty | Backspace | editing | the last chip goes |
| ENTRY-48 | editing | the x on a tag chip | editing | that chip goes; with three tags, the box takes text again |
| ENTRY-49 | editing | tap a suggested tag | editing | it becomes a chip and leaves the ideas; at three tags the ideas are off |
| ENTRY-50 | enter | tap a footer link (Faces, Terms, Privacy, a public page) | public page | that page loads; Back returns to the front page |
| ENTRY-51 | editing, someone online is called Bill4521 | enter as BiII4521 (capital I's), then as Bi114521 | editing, then in | "Someone here is using that name" under the name: names whose letters look alike are one name (F186); a different digit makes a different name |
| ENTRY-52 | enter, in a browser driven by a program (headless Chrome, Selenium, Playwright), server with `BLOCK_AUTOMATED` on | fill the card and press the button | refused | "the human check failed, reload and try again"; no card is made and no login is kept |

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
    failed --> sending: Keep my account (deleted account)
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
| COMPOSER-15 | typed | the minute limit is used up (RATE_LIMITED with retry_in) | typed | toast "you can send again in N seconds"; a line typed meanwhile stays in the box (F134) |
| COMPOSER-16 | typed | send with 3 or fewer messages left this minute | idle | a quiet toast "N messages left this minute" (F134; unit sendpace.test.mjs) |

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
| FEED-10 | reading | another room on screen | pinned | the jump button goes; its count was zeroed before the redraw and it stayed (F126) |
| FEED-11 | reading | scroll down to the last line by hand | pinned | the "n new" button goes |
| FEED-12 | staff, any | the bin on a room line | same | the line goes for everyone; a note; an audit row |

```mermaid
stateDiagram-v2
    [*] --> pinned
    pinned --> pinned: line
    pinned --> reading: scroll up
    reading --> reading: line (count grows)
    reading --> pinned: jump / my line / scroll to end
```

## 9. MENTION (doc only)

The "@name" popup in the room box. It offers the people in the room on
screen: everyone online in the main room, and only that room's people
elsewhere, from the lists the server sends each room's people
(`room_people`, docs/room-people.md). A line marks a name as a mention
only when its owner is in the line's room. A line can also call the whole
room: "@any" (anyone, with limits) highlights it for everyone, and "@all"
(staff only, with two-step sign-in on when the server asks for it) calls
everyone like a mention (docs/room-calls.md). The server decides and
marks the line; the page draws only the mark.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| MENTION-1 | closed | type "@" and letters that match | open | the people in the room on screen |
| MENTION-2 | open | arrow keys | open | moves the pick |
| MENTION-3 | open | Enter, Tab or click | closed | writes "@name " |
| MENTION-4 | open | Escape | closed | |
| MENTION-5 | open | no name matches | closed | |
| MENTION-6 | open | box loses focus | closed | |
| MENTION-7 | closed | someone writes @me | closed | the line is marked for me |
| MENTION-9 | closed | "@" and the name of someone online but not in the room on screen | closed | not offered; the main room offers everyone online |
| MENTION-10 | closed | someone leaves the room on screen (Leave, or leaves Drift), then "@" and their name | closed | not offered any more |
| MENTION-11 | closed | a line names someone who is not in its room | closed | the name is not marked as a mention |
| MENTION-12 | closed | someone writes @me in a room not on screen | closed | chime, and a toast that names the room: "X mentioned you in #music" |
| MENTION-13 | closed | type "@" and the start of "any" (staff: or the whole word "all") | open | "@any", for everyone, comes first and says what it does. "@all" shows only for the whole word "all", so "@al" offers the people and not @all, and only for moderators and admins whose connection may use it (MENTION-21); someone who is not staff never gets it |
| MENTION-14 | closed | someone writes "@any" in the room | closed | the line gets a white rule for everyone in the room and "@any" is marked; no chime, badge or toast |
| MENTION-15 | closed | I write "@any" again within 10 minutes | closed | it goes out as a plain line, and a notice says "You can use @any once every 10 minutes" |
| MENTION-16 | closed | I write "@any" less than a minute after a highlighted line in the same room | closed | it goes out as a plain line, and a notice says the room had one less than a minute ago; my 10 minutes are not spent |
| MENTION-17 | closed | a moderator or admin writes "@all" (with two-step sign-in on, when the server asks for it) | closed | everyone in the room: the mention chime and the red rule; someone not looking at the room also gets the toast "X called everyone in Lounge" and @1 on the Lounge tab. No limit for staff |
| MENTION-18 | closed | someone who is not staff writes "@all" | closed | a plain line: no mark, no sound, no notice. The same for staff whose two-step sign-in is not on, while the server asks for it; their "@any" has the limits too |
| MENTION-19 | closed | a room's history arrives (a reload, or the room put on screen) | closed | calls keep their marks, with no chime, badge or toast |
| MENTION-20 | closed | staff type "@al", and someone in the room has a name that starts with "al" | open | the people come first and "@all" is not offered, so Enter or Tab writes "@Alex ", never "@all " |
| MENTION-21 | closed | staff whose two-step sign-in is not on, while the server asks for it, type "@all" | closed | "@all" is not offered (hello has no `staff_ready`) |
| MENTION-22 | open | focus leaves the box and comes back before the list closes | open | the list stays. Leaving set up its close a moment later; coming back cancels it, so it never shuts a list opened again (F79) |
| MENTION-23 | closed | staff whose role an admin just took away type "@all" | closed | "@all" is not offered (finding F111) |
| MENTION-24 | closed, on Tonight or Chats | someone writes @me in the room on screen; tap anywhere on the note | closed | the Lounge, at that line, with a ring around it for a moment; the @ badge goes. The tap never reaches what is under the note: on a phone the first chat row once got it, and its chat opened (finding F118) |
| MENTION-25 | closed | someone writes @me in a room not on screen; click anywhere on the note "X mentioned you in #music" | closed | that room in the Lounge, at that line. If the line is no longer kept, or I left the room since, the note says "That message is no longer here." instead (finding F118) |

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
| UPLOAD-3 | uploading | 415 not an image | idle | toast, the server's words as a sentence (F85) |
| UPLOAD-4 | uploading | 413, 403, 429 | idle | toast, the server's words as a sentence (F85) |
| UPLOAD-5 | uploading | 5xx or network | idle | toast, plain words |
| UPLOAD-6 | preview | Send photo | idle | frame sent, view once |
| UPLOAD-7 | preview | Cancel, x or outside | idle | nothing sent |
| UPLOAD-8 | preview | Blur faces on | blurring | |
| UPLOAD-9 | blurring | the detector is done (in the browser) | blurred | "n faces blurred", or "No faces found." |
| UPLOAD-10 | blurring | the browser cannot run the detector, or it fails | preview | switch turns off; the sheet's red box says why (F88) |
| UPLOAD-11 | blurred | Blur the whole photo | blurring | |
| UPLOAD-12 | blurred | Blur faces off | preview | the original again |
| UPLOAD-13 | preview | look at the sheet | preview | an Open once switch, on by default (the choice is remembered); on, the line says it opens once for 10 seconds; off, that it stays blurred in the chat and shows while held. Then, for a still photo, that every copy carries their name; for a moving GIF, that it does not (F86) |
| UPLOAD-14 | preview (GIF) | Blur faces | preview | the switch is disabled |
| UPLOAD-15 | uploading | an iPhone HEIC photo | idle | toast: "HEIC photos are not supported yet. Choose a JPEG or PNG." |
| UPLOAD-16 | preview | the send sheet opens, then Blur faces | blurring | the detector loads and runs in a worker (/blur-worker.js): the page keeps drawing frames (a 12 MP photo froze it 83 ms on a laptop, 2-3 s on an iPhone 12); the status pulses; turning blur off or on again redraws from memory, no download |
| UPLOAD-17 | idle | pick a photo | uploading | the sheet opens at once with the photo drawn from the file and a pulsing "Uploading..."; Send waits; the photo is shrunk to 1280 px on the phone first (a 3-5 MB camera photo uploads as a few hundred KB); a refused upload closes the sheet with the server's words |
| UPLOAD-18 | preview | Blur by hand, paint, Done | blurred | the photo blurs only where painted (a pixel far from the stroke is unchanged), on top of any face blur; the copy is stored; Send waits while painting; Undo stroke and Cancel. A refused copy says why in the sheet's red box, not in a toast hidden under the sheet (F88) |
| UPLOAD-19 | idle | Share, GIF | picking | the GIF picker opens on trending GIFs, with "Powered by GIPHY" in view (docs/design/tonight/gifs.html) |
| UPLOAD-20 | picking | type a word | picking | after a pause in typing, one search for that word; arrows move between tiles |
| UPLOAD-21 | picking | tap a GIF | idle | it is copied to Drift (POST /gifs/import) and sent; the picker closes and the other side gets it |
| UPLOAD-22 | picking | the server has no GIF library (404) | idle | the picker says GIFs are not set up yet, and Share leaves GIF out from then on |
| UPLOAD-23 | picking, "GIFs are down" | Try again | picking | the grid loads again |
| UPLOAD-24 | picking | Close, a press outside, or Escape | idle | nothing sent; a slow search answer is dropped |
| UPLOAD-25 | picking | scroll to the end of the grid | picking | more GIFs are added below; none twice |
| UPLOAD-26 | blurring faces, Blur by hand open | the face blur finishes | blurred, pen open | Send stays off until the pen is closed (Done or Discard) |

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

Photo, Voice note and GIF beside a close chat's message box
(web/media/media.js `attachButtons`). A phone folds them behind a plus.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| SHARE-1 | close chat | look beside the message box | close chat | Photo, Voice note and GIF are three buttons, each with its name; there is no Share button and no sheet; none of them before getting closer |
| SHARE-2 | close chat | pick a file that is not a picture | close chat | nothing sent; the note says why |
| SHARE-3 | close chat | Voice note | recorder | VOICE-1 |
| SHARE-4 | close chat | Photo, pick a file | uploading | UPLOAD-1; a failed upload sends nothing |
| SHARE-5 | close chat | look at the message box | close chat | the first button (Photo on a laptop, the plus on a phone) is drawn, inside the window and not covered, and after a reload (a laptop once showed a close chat without it) |
| SHARE-6 | close chat, they leave and come back | knock again, reply, both Get closer | close chat | no buttons until both get closer again; then they are visible on both sides |
| SHARE-7 | close chat | laptop: look; phone: press the plus, then tap the message box | close chat | a laptop always shows the three and no plus; a phone shows only a plus, which opens the three with Send still on screen, and a tap in the message box folds them again |

```mermaid
stateDiagram-v2
    [*] --> folded: phone
    [*] --> shown: laptop
    folded --> shown: plus
    shown --> folded: plus, or a tap in the message box (phone)
    shown --> recorder: Voice note
    shown --> uploading: Photo
    shown --> picker: GIF
```

## 12. PHOTO (doc only)

A photo in a private chat, and the full-screen viewer. (Rooms take no
photos since the Tonight design; old room lines that hold one still draw
it veiled until tapped, so that code stays, untested here.)

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| PHOTO-3 | mine | tap | viewer | never veiled; no "Marked with your name", as the server sends the owner the photo as it is (F86) |
| PHOTO-4 | viewer | Close | closed | the canvas is wiped |
| PHOTO-5 | viewer | Report | report sheet | reports the message |
| PHOTO-6 | viewer | load fails | closed | toast, the server's words as a sentence ("Image not found.", F85) |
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
| PHOTO-19 | sender | tap the note "may have taken a screenshot" | chat | the chat with that person opens |
| PHOTO-20 | veiled thumbnail | tap | thumbnail | the picture shows in the line; a second tap opens the viewer |
| PHOTO-21 | a GIF they sent | tap | viewer | the GIF plays large, with no name mark |
| PHOTO-22 | viewer, a GIF playing | Pause | viewer, still | the frame holds; the button reads Play |
| PHOTO-23 | viewer (hold to see) | hold Space or Enter | shown | the photo shows while the key is down; letting go hides it |
| PHOTO-24 | any photo | right-click, long press, or drag | same | no menu, no drag picture, nothing selected |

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
| PEOPLE-22 | list | looking at a card | list | a card has no button. A press anywhere on it opens the profile, always. A card with a chat says where it stands: "Knocked on you", "Knock sent" or "Chatting". A card I may not knock on says why |
| PEOPLE-23 | list | a section below the first | list | a line above it, its name ("Also up in India", "Rest of the world") and how many are in it; the count follows people coming and going without building the list again |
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
| PERSON-1 | closed | open, they are here | open | The facts line says where they are: "Lagos, Nigeria" for someone abroad, the country alone when their city is hidden, the city alone for someone in my country (`placeLine`, unit test) |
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
| PERSON-15 | list | a press on a card | profile | the profile opens: a dialog on a laptop, the whole page on a phone. It says where I am in Tonight's order ("3 of 24"), with Back, the face, the facts, the bio, the tags and one Knock |
| PERSON-16 | profile | Next, Previous, or an arrow key | profile | the next or the earlier person in the order Tonight shows, without closing. The ends stop. Someone who left or whom I blocked is skipped |
| PERSON-17 | profile (phone) | swipe up, swipe down | profile | the next person, the one before. A short drag does nothing. The first profile of a visit says how: "Swipe up for the next person. Swipe left to say hi." |
| PERSON-18 | profile | swipe left, or the white button | chat | the chat opens: the box for a first knock, their knock to answer, or the talk under way. Nothing is sent until Send. Back returns to the profile, whatever was sent, if they are still here; if they left, to Tonight |
| PERSON-19 | profile | someone knocks on me | profile | a note says so; the profile stays open and Next and Previous go on working. Their card says "Knocked on you", and it still opens their profile, whose button reads "Open chat" |
| PERSON-20 | profile | the person shown leaves | profile | the profile stays with "Not here now"; Next goes to whoever took their place in the list and Previous to the one before |
| PERSON-21 | chat, opened from a profile | another chat is opened (a note's See, the chat list) | list | the way back to the profile is forgotten; Back from the new chat leads to the chat list |
| PERSON-22 | chat, opened from a profile | Leave chat, Pass, or a block | list | the chat closes to the chat list, not to their profile, and a later Back from a chat with them leads to the list |
| PERSON-23 | lounge | tap a name on a room line | profile | their profile opens, with no "n of m" if Tonight does not list them; my own name does nothing; someone gone gives "X left." |
| PERSON-24 | nickname sheet | Cancel | list | no change; the profile is not opened again |
| PERSON-25 | chat open | tap the face or name in the header | profile | their profile opens over the chat; Back returns to the chat; an ended chat gives "X left." |
| PERSON-26 | lounge | someone joins and writes a line within the same second; I tap their name on it | profile | their profile opens: the server sends a newcomer's join ahead of their first line, so the page never shows a line from someone it has not heard of |
| PERSON-27 | chat opened from a profile | the session ends (Leave Drift, a kick, a login that ran out) | list | the way back to that profile is dropped: after the next sign-in on this page, Back from any chat leads to the list |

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
| CHATS-16 | chat ended (they left) | the same person comes back and knocks | one chat | the knock lands in the chat I already have with them, below a line "New chat. Your earlier messages are above." Chats lists their name once. A registered person keeps their account, so this goes by account. A guest who left Drift comes back as a new account, so it goes by name: the ended chat moves to the new account. Closeness and the photo start over |
| CHATS-17 | empty | Go to Tonight | tonight | the Tonight tab shows |
| CHATS-18 | open chat | the mouse leaves the window, or the window loses focus | curtained | the messages hide behind a line of words; they come back with the mouse or the focus |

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
| LEAVE-1 | closed | Leave | open | "Leave chat" while the server holds a chat or a knock, "Remove chat" once it has ended; then "Leave and block X", Report X, Cancel; Write a letter for two members in an open chat |
| LEAVE-2 | open | Leave and block X | closed | blocked at once, the chat is gone; toast with Undo, which brings the chat back for 10 seconds (BLOCK-9) |
| LEAVE-3 | open | Report X | report sheet | target: the person |
| LEAVE-4 | open | Write a letter | letter sheet | open chat, both members |
| LEAVE-5 | open | Cancel or outside | closed | nothing changes |
| LEAVE-6 | open | Leave chat | closed | the chat ends for both and closes here; nobody is blocked; a note says "You left the chat with X." |
| LEAVE-7 | closed, the other side | they pressed Leave chat | closed | a note says "X left the chat."; their card stays on Tonight; a new knock starts a new chat below the old messages |
| LEAVE-8 | open, the chat has ended | Remove chat | closed | the chat goes off my list and this device; nobody is blocked |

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
| LETTER-14 | a letter arrived | tap the note "A letter from X arrived" | read | the Letters sheet opens; the badge clears |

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
| ACCOUNT-5 | member | Delete my account, wrong name | open | "type your name exactly..." |
| ACCOUNT-6 | member | Delete my account, the name typed | enter | the sheet first says the account is switched off at once, that its photos, voice notes and letters are deleted but a photo or voice note a report still needs is kept, hidden, for the moderators, that signing in with the email and password brings it back, and that a forgotten password means it cannot come back; then "Your account is switched off. Sign in with your email and password to bring it back." and the browser forgets it. With `DELETED_ACCOUNT_DAYS` set, both also name the days (ACCOUNT-12). A guest has no Delete: after Leave Drift a guest cannot come back to the card, and the server deletes it `DATA_RETENTION` after the last visit |
| ACCOUNT-7 | open | Leave Drift | asking | one question: Cancel or Leave Drift. It says "Your chats end for everyone. A guest can't come back to this card, and Drift deletes it later." (F87) |
| ACCOUNT-8 | asking | Cancel | room | nothing changes |
| ACCOUNT-9 | Save my card open, a slow device | tap the password box before the sheet finished opening, type | open | the typing stays in the password box. The first box is focused inside showModal (autofocus), never by a late timer. Found 2026-12-07: under load a late focus() moved the password into the email box, "a valid email is required" |
| ACCOUNT-10 | member in an open chat | Delete my account, the name typed | enter | the other side's chat ends at once, as a leave, with no wait for a rejoin and no letter either way; knocks and a Leave and block waiting for Undo end too. Its photos, voice notes and letters (both ways) are deleted, except an image an open report still needs, which is kept, taken down (F62), and its room lines leave the history, also after a restart |
| ACCOUNT-11 | enter, after a delete | Create account or Save my card with its email | failed | "this email belongs to an account that was deleted. Sign in with it to bring the account back." under Email; its name stays taken for new accounts too ("that name belongs to a member") |
| ACCOUNT-12 | member, `DELETED_ACCOUNT_DAYS` set (365 for the browser tests) | Delete my account, the name typed | enter | the sheet says to sign in with the email and password "within 365 days. After that it is erased for good."; the note after says "Your account is switched off. Sign in with your email and password within 365 days to bring it back. After that it is erased for good."; signing in adds "It is erased for good on <date>." (ENTRY-36). At 0 none of them names a limit (tools/e2e/unit/words.test.mjs) |
| ACCOUNT-13 | Me list open | Close | closed | nothing changes |
| ACCOUNT-14 | a form refused (Save my card, Change password, Delete account, Two-step) | type in a field | editing | the form can be sent again |
| ACCOUNT-15 | a form open | Cancel, a press outside, or Escape | closed | nothing is sent; nothing changes |
| ACCOUNT-16 | Account sheet | Close | closed | nothing changes |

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
| CARD-8 | uploading | 201 | open | the preview shows the photo; the refusal of an earlier file goes (F84) |
| CARD-9 | uploading | error | open | the red box says why, the server's words as a sentence (F85) |
| CARD-10 | open (member) | Remove photo | open | face shown; saved on Save |
| CARD-11 | open (guest) | photo | open | no buttons; "Save your card to add your own photo" |
| CARD-12 | open | Save | closed | toast "Saved" |
| CARD-13 | open | Save fails | open | error in words, nothing lost |
| CARD-14 | open | Close | closed | unsaved tags and about are dropped |
| CARD-15 | other people | my settings | changed | gender hidden on my card |
| CARD-16 | open | hide my city | saving | my city leaves my card |
| CARD-17 | open, a save on its way | Save again | saving | nothing more is sent; one save, one "Saved" |
| CARD-18 | open | Read receipts off | saving, then open | "Saved"; Seen lines stop both ways; a failed save puts the switch back |
| CARD-19 | open | Voice calls off | saving, then open | "Saved"; the phone leaves my chat headers at once |

### My city

A person may pick their own city on My card, only from the country their
address is in. The server lists and checks the cities (`GET /cities`,
`internal/cities`); the country is never a choice. A picked city holds
only in its own country. Mockup: `docs/design/tonight/my-city.html`.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| CITY-1 | My card open, country known | look at City | closed row | the city and "Guessed from your network", or "You picked this"; with no guess, "No city" |
| CITY-2 | closed row | Change | searching | the biggest cities of my country, then matches as I type |
| CITY-3 | searching | type a city abroad | searching | "No city in India is called that."; nothing to tap |
| CITY-4 | any | PATCH /me with a city abroad (raw request) | refused | 400, nothing stored |
| CITY-5 | searching | tap a city | closed row | saved at once, toast "Saved"; the socket reconnects and Tonight, my lounge and my card move to that city |
| CITY-6 | other people | my pick | changed | my card shows the picked city |
| CITY-7 | searching, city picked | Use the guess | closed row | back to the guessed city |
| CITY-8 | My card open, no country | look for City | none | no row; a raw PATCH is refused |
| CITY-9 | city picked | I connect from another country | closed row | the guess there, and "Your city was Pune. You are in another country now, so it went back to the guess."; back home the pick holds again |
| CITY-10 | searching | Cancel | closed row | nothing saved; the old city shows |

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
| REPORT-18 | closed | looking at an admin: their line in a room, their card, their private messages, the Leave sheet | closed | no Report is offered. The server refuses one sent anyway: "An admin cannot be reported." (F165) |
| REPORT-19 | chat over a direct link | the flag on their message | choosing | the report is about the person: the server has no copy of the line |
| REPORT-20 | closed | the flag on a voice note | choosing | the report is about that voice note |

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
| SESSION-8 | desk (tab A) | tab B opens | elsewhere | tab A steps aside and says Drift is open in another tab; Use here takes it back (finding F1, fixed) |
| SESSION-9 | room | socket drops | room | reconnects; chats and the feed come back |
| SESSION-10 | room | reload | room | open chats and a waiting knock come back |
| SESSION-11 | room, an open chat | a moderator bans you | enter card | "You have been banned." on the card, never a blank page; the other side's chat ends; a reload and a new sign-in are refused |
| SESSION-12 | away | someone asks for my name (any case) before REJOIN_GRACE ends, then I come back | room | they get "someone here is using that name"; my session and name are as I left them. The name waits only after a visit of `NAME_HOLD_AFTER` (a minute); a shorter one keeps only a wait already running, until its old end (finding F35). Go tests: TestNameWaitsForItsOwnerThroughTheGrace, TestNameIsFreeOnceTheGraceEnds, TestOnlyARealVisitHoldsTheName (internal/chat) |
| SESSION-13 | room | Leave Drift, then someone enters with my name | enter | the name is free at once: only a dropped connection holds it, never Leave, a new password, a deleted account, a kick or a ban. Go test: TestLeavingOnPurposeHoldsNoName (internal/chat) |
| SESSION-14 | room; this browser also keeps notes from an older build and the chats and blocked list of an earlier guest visit | Me, Leave Drift, confirm | enter | every account's chats, letters, nicknames, blocked people and opened view-once photos go, with the keys older builds left and the tab's saved place; only the device number and the sound and photo settings stay (finding F29) |
| SESSION-15 | room, an open chat; I am staff and my two-step sign-in is not on yet | turn two-step on | enter card | I am signed out to sign in again with a code, but the other side's chat waits for me ("stepped away") as after a dropped connection, and ends only if I do not come back within REJOIN_GRACE; only Leave and a kick end chats at once (finding F102) |
| SESSION-16 | room, an open chat; I am staff | an admin resets my two-step sign-in | enter card | as SESSION-15: signed out, and the other side's chat waits for me (finding F102) |
| SESSION-17 | room, elsewhere or desk as one account (tab A) | another account signs in, or makes a card, in tab B | enter | "Another tab is now using a different account."; tab A ends its session and writes nothing of its account back; the login tab B saved stays, so a reload of tab B walks straight back in (findings F112 and F113) |
| SESSION-18 | room as an earlier guest, in a browser without tab messages (no `BroadcastChannel`) | another account signs in in tab B; tab A is hidden, then kicked | room, then enter | tab A never hears of it and stays in, but writes nothing of the earlier guest back, since the saved card is no longer its own; when its session ends, the login tab B saved stays (findings F110 and F113) |
| SESSION-19 | room as a guest | the server refuses the network (`403`: a VPN, a banned network) on a reconnect, or on a reload | enter, with Try again | the reason and Try again, and the login is kept: a guest has no password, so dropping it ended that guest for good. From a network that is let in, Try again walks straight back in as the same guest. Only a refused login (`401`) drops it (finding F114) |
| SESSION-20 | enter, with Try again, as a guest (the network failed at boot) | another tab makes a new card; then Try again | room | Try again comes back as the login saved now, the new card, as a reload would; not as the earlier guest, whose chats the new card removed (finding F116) |
| SESSION-21 | room, a note showing | Leave Drift | enter | the note goes with the session (F126) |
| SESSION-22 | room, a sheet open | kicked, banned, or Leave in another tab | enter | the sheet closes with the session; nothing stays over the front page |
| SESSION-23 | room | go to another site, then Back (the page comes from the browser's cache) | room | the connection closes on the way out and opens at once on return; chats come back |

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
| DESK-49 | reports | a report about an account its owner deleted | reports | "Deleted by its owner on <date>. They can sign in to bring it back, so what you do here still counts. Mute and Kick are not offered: they do nothing while it is switched off."; Remove message, Remove photo or voice note (the server keeps what a report needs, F62), Ban 24h and Ban 24h + network stay, so it stays out if it comes back; no Mute or Kick |
| DESK-50 | Audit log, Staff page | an account deleted, then brought back | audit | the rows say "Deleted account" and "Brought account back", by the owner; a deleted staff member leaves the Staff page until they come back |
| DESK-51 | reports | a report about an account erased for good (a guest the sweep removed, or a deleted account whose time ran out) | reports | "This account no longer exists, so only the report can be closed."; only Dismiss: no Remove, since its lines and images went with it, and no Mute, Kick or Ban |
| DESK-52 | any page, staff with two-step on | an admin takes my staff role away | the same page, as a user | Me no longer offers the control panel, at once, with no reload: my own card brings the new role, which counts once two-step is on (finding F111) |
| DESK-53 | a browser connected once | zoom the page; reload | same | the print is the same: page zoom changes the pixel ratio in Chrome and Firefox, so it is not one of the traits (finding F120) |
| DESK-54 | a browser with its device id | clear the id from local storage, or from local storage and the cookie; reload | same | the id comes back from the places left (local storage, IndexedDB, a cookie), so clearing one does not make a new browser; clearing all site data still does (finding F121) |
| DESK-55 | an account shares two of the print's three parts with a banned one | open People online | same | the evasion box says "Partly similar device to banned X", with no ban button: a weak hint only (finding F122) |
| DESK-56 | a browser connected once | look at the socket | same | it sends the print's three parts (screen, locale, hardware) as three hashes beside the print, the same across a reload and page zoom (finding F122) |
| DESK-57 | a browser connected once | the taskbar or dock grows; reload | same | the screen part changes and the other two parts and the print stay: the extra traits (taskbar space, calendar and number system, maths rounding) go into the parts only (finding F124) |
| DESK-58 | any | the socket opens | same | its parts end with the render print (canvas, WebGL, audio, fonts); it stays the same across a reload, and another way of drawing changes it alone (F129) |
| DESK-59 | desk open | the evasion list has a render-print match | same | "Draws like the device of banned X", with no ban button: alone it is a hint (F129) |
| DESK-60 | two-step setup sheet | tap "Add to authenticator app" | setup sheet | the authenticator app opens with the key; the sheet is still there on return |
| DESK-61 | any desk page | press another tab (Overview, Reports, People online, Words, Rooms, Staff, Switches, Audit) | that page | the tab is marked; the page loads and starts at the top |
| DESK-62 | People online | See messages | messages sheet | their recent lines, each marked Private or Room; words say so when there are none; Close |
| DESK-63 | People online | Ban 24h on a row | confirm | asks first; on confirm they leave the list |
| DESK-64 | Staff | fill the form, Create staff account | Staff | a note says so and the new person is in the list; a refusal shows the reason and keeps the form |
| DESK-65 | Staff | pick a Gender or Role chip on that form | Staff | the account is made with that gender and role |
| DESK-66 | Reports | Show the photo, or Play the voice note | Reports | the evidence shows in the card; the audit log records the look; a failure says why |
| DESK-67 | Reports | Remove photo, or Remove voice note | Reports | it is gone from the chat; a note says so; the page loads again |
| DESK-68 | Reports | Mute 30 min, or Kick, on a report | Reports | a note says so; the report stays until dismissed |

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
| PUBLIC-9 | /sitemap.xml | load | xml | lists every page; with no `PUBLIC_URL` there is none (404) and robots.txt names none. Every page it lists says it is for adults (`<meta name="rating" content="adult">`). Go test: TestEverySitemapPageSaysItIsForAdults (internal/site, finding F82) |
| PUBLIC-10 | /faces | load | faces | a face for the default name |
| PUBLIC-11 | /faces | type a name | faces | the face changes |
| PUBLIC-12 | /faces | pick a gender | faces | the face changes |
| PUBLIC-13 | /faces | New names | faces | the wall changes |
| PUBLIC-14 | /faces | Use this name | enter screen | the name is filled in |
| PUBLIC-15 | /faces | tap a face on the wall | /faces | the name box and the big face take that name; the page scrolls up |
| PUBLIC-16 | /faces | Copy link | /faces | "Link copied."; if the browser refuses, the note shows the address |
| PUBLIC-17 | /faces | Save image | /faces | a picture of the face downloads |
| PUBLIC-18 | /faces | Drift, or Start chatting | enter screen | the front page, with its own suggested name; the name from the faces page is not carried over (Use this name does that) |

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
| PHONE-15 | any tab | tap a note that has no button | same | the note closes, and the tap never reaches what is under it (a chat row, Get closer, a staff button). A note with Undo still lets taps through but for its button, so a stray tap never undoes (finding F118) |
| PHONE-16 | any | tap on the words of a note with a button | same | nothing under it opens; the note closes from its own close button (F126) |
| PHONE-17 | sheet open | a note shows, then a tap on it | sheet open | the note shows over the sheet and the sheet stays open (F126) |
| PHONE-18 | tab hidden, a mention or a message arrived | come back to the tab | same | the badge and the count in the title clear for what is now on screen |
| PHONE-19 | any tab | someone joins, knocks or leaves while I press a tab | that tab | the press is not lost: the tab buttons stay in place and only their marks and counts change |
| PHONE-20 | Tonight or Chats on screen | others join, knock, write and leave while my finger is down | same | the card, row or button under the finger is not built again, so the press lands |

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
| ROOM-11 | lounge | a photo sent anyway (raw frame) | refused | UNSUPPORTED "rooms take words and GIFs from the GIF search; send photos in a private chat" |
| ROOM-12 | lounge | look at the composer | lounge | no Share, file input or microphone |
| ROOM-13 | lounge | tap the room title | rooms sheet | your rooms first (Lounge, places, tags), then rooms you could join; the room on screen says Showing |
| ROOM-14 | rooms sheet | tap another room | lounge | that room is on screen, titled with its name; its lines show |
| ROOM-15 | rooms sheet | Leave a room | rooms sheet | it moves to More rooms; its lines stop; leaving the room on screen goes back to the main room. Focus stays on that room's button, which now says Join, and is scrolled into view (F83) |
| ROOM-16 | rooms sheet | Join a room | rooms sheet | it moves to Your rooms; its history arrives |
| ROOM-17 | rooms sheet | look at the main room | rooms sheet | no Leave: the main room is always there |
| ROOM-18 | lounge | lines in a room not on screen | lounge | quiet; the sheet shows "N new" on that room |
| ROOM-19 | lounge | Leave or Join a room, then the socket reconnects | lounge | the choice stays: a left room is still under More rooms and sends no lines; a joined one is still yours (kept in server memory until a restart) |
| ROOM-20 | lounge | turn on Hide my city | lounge | the server takes me out of my city lounge at once (the `places` frame); the Rooms sheet drops it, and if it was on screen the main room shows, with no toast |
| ROOM-21 | any | a join for a place or tag room that is not mine (raw frame) | refused | NOT_FOUND "that room does not exist", as for a closed room |
| ROOM-22 | lounge | take a tag off my card | lounge | the server takes me out of that tag's room at once (the `places` frame, whose `tag_rooms` no longer has it); the Rooms sheet drops it, and if it was on screen the main room shows, with no toast. A tag I add gets its room at the next connect |
| ROOM-23 | rooms sheet | a line comes to a room I am in but not looking at, while the sheet is open | rooms sheet | its row says "N new" at once, with no need to open the sheet again; focus stays where it was (F83) |
| ROOM-24 | rooms sheet | the rooms change while the sheet is open: an admin opens or closes one, my places or tags change, or the socket reconnects | rooms sheet | the open sheet is drawn again at once, so a closed room cannot be picked and the counts are the ones the page now has. Focus stays on the same button; if that button's room is gone, it moves to the room on screen. A held Enter on Leave or Join turns the room over once (F83) |
| ROOM-25 | rooms sheet, a room counting "1 new" | that line is removed | same | the count goes; it named a line that was gone (note 70) |
| ROOM-26 | rooms sheet | the server refuses a Leave or a Join | same | the room goes back to where the server has it (note 71) |
| ROOM-27 | a note shows | the window is pulled narrow or wide (a phone turned, a laptop window resized) | a note shows | the note keeps to the free space of the top bar at the new size: on screen and wide enough to read (F168) |
| ROOM-28 | rooms sheet | hold Enter on Leave or Join | rooms sheet | it acts once; it does not flip between Leave and Join |
| ROOM-29 | lounge | GIF beside the room box | picking | the GIF search opens and asks the server for room GIFs (`room=1`); its foot says "For the room. Milder GIFs only." |
| ROOM-30 | picking | a GIF the library does not rate mild, or a person's own GIF, is sent | lounge | refused, with the words of ROOM-11; nothing is shown to the room |
| ROOM-31 | lounge | a GIF line arrives | lounge | it plays at 180 by 120 at most, with Reply and Report beside it; one GIF per person every 30 seconds, never two in a row from one person (the server) |
| ROOM-32 | lounge, "Play GIFs in rooms" off in My card | a GIF line arrives | lounge | it stays blurred and still until tapped; the setting is kept on the device |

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
| VOICE-3 | recording | Stop, or 60 seconds | listening | the sender hears it back; under 0.7 s the red box says "That was too short to send. Close and try again.", and there is nothing to send (F88) |
| VOICE-4 | listening | Send voice note | sent | uploads, then sends `media_id`; a refusal stays in the sheet: the red box says why, as a sentence, and Send works again (F88) |
| VOICE-5 | open chat, not close | look for Share | none | no button; a note sent anyway is refused by the server |
| VOICE-6 | received | tap play | playing | fetched with the token on the first tap, shown with its length before |
| VOICE-7 | received, play once | tap play | played | plays one time; "Played", the button goes off |
| VOICE-8 | played | tap again | played | nothing; the server answers 410 to a second open |
| VOICE-9 | listening | Play once on, then Send | sent | the other side can play it one time |
| VOICE-10 | playing | tap again | paused | it stops where it is; another tap carries on; a play-once note is not spent twice |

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

## 31. CALL (doc only)

A voice call between two people who both chose to get closer
(web/room/call.js, web/room/callflow.js, internal/chat/voicecall.go).
Calls show only when the server has them on (CALLS=on). The browsers send
the audio to each other (peer to peer); the server passes the setup steps
and refuses them unless the chat is open and close.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| CALL-1 | idle, close chat | tap the phone in the header | calling | the microphone is asked for; refused: toast "Calls need your microphone", idle |
| CALL-2 | idle | their ring arrives | ringing | the ring shows in the island in the top bar, where every note shows: their face and name, "Voice call", Decline and Answer; my ringtone repeats until I answer, decline or 30 seconds pass. The page stays usable and the ring takes no keys from someone typing. Mockup: `docs/design/tonight/call-ring.html` |
| CALL-3 | ringing | Answer | connecting, then live | both see the call bar "On a call m:ss" with Mute and Hang up; the chat stays usable |
| CALL-4 | live | Hang up, either side | idle | both chats get "Voice call, N min" |
| CALL-5 | ringing | Decline | idle | the caller's chat says "NAME could not take the call" |
| CALL-6 | calling or ringing | 30 seconds pass | idle | "NAME did not answer" for the caller, "Missed call from NAME" for the callee |
| CALL-7 | any call | they leave, block, or go away | idle | the call ends at once |
| CALL-8 | open chat, not close | look for the phone | none | no button; a call step sent anyway is refused by the server |
| CALL-10 | connecting | the first try does not connect (20 s, or ICE failed) | connecting | one automatic ICE restart: the caller sends a new offer (`restart`), or the callee asks for one (`retry`); only a second failure ends the call |
| CALL-11 | either side has Voice calls off (My card) | ring | idle | no phone for whoever turned it off; a ring to them is refused ("They do not take calls.") and the caller's ringing screen closes at once |
| CALL-12 | live, with one person | a third person rings me | live | the ring is turned away with no sound or screen, and my call goes on; the caller reads "X could not take the call" (it does not say I am on another call); my chat with them gets "Missed call from X" |
| CALL-13 | live | the arrow beside Mute | live, sound menu open | Microphone and Speaker lists, the device in use marked in each; a long name wraps to two lines, then is cut; Escape or a tap outside closes it. Mockup: `docs/design/tonight/call-sound.html` |
| CALL-14 | live, sound menu open | tap a microphone or a speaker | live | switches inside the call with nothing set up again; the other side still hears me; if the device cannot be used, a note says so and nothing changes |
| CALL-15 | idle, a device picked before | a new call | live | starts on the microphone and speaker kept in this browser; one that is gone since falls back to the system's own |
| CALL-16 | live | my microphone is unplugged | live | the call carries on with the system's own microphone: "Your microphone was disconnected. Using X." |
| CALL-17 | live, Safari or an iPhone | the arrow beside Mute | live, sound menu open | microphones only, and "Your phone picks the speaker. Use its own sound controls to change it." |
| CALL-18 | idle | Me, Sounds, tap a ringtone | idle | three ringtones (Drift, Bell, Pulse); a tap picks one, plays it once and keeps it in this browser. Sounds off: a ring is silent |
| CALL-19 | calling | I wait for an answer | calling | the same island with "Ringing..." and Cancel; a quiet ringing hum repeats every 4 seconds and stops the moment they answer or the call ends |
| CALL-20 | live | Mute | live, muted | they stop hearing me; the button shows a crossed microphone and keeps the focus; again to unmute |
| CALL-21 | calling | Cancel on my ring | idle | their ring stops |
| CALL-22 | ringing | Escape or Enter with the focus in the ring | idle or connecting | Escape is Decline; Enter answers; neither acts while I type in a box |
| CALL-23 | live, the sound menu open | resize the window or turn the phone | live | the menu closes |
| CALL-9 | connecting | the networks block a direct call | idle | toast "The call could not connect"; the server logs result=failed (counted to decide on a relay) |

```mermaid
stateDiagram-v2
    [*] --> idle
    idle --> calling: dial
    idle --> ringing: ring
    calling --> connecting: answered
    ringing --> connecting: accept
    connecting --> live: connected
    calling --> idle: end
    ringing --> idle: end
    connecting --> idle: end
    live --> idle: end
```

### A direct link

A private chat sent browser to browser while the server is over
`DIRECT_CHATS_OVER` people (web/room/link.js, web/room/linkflow.js,
internal/chat/direct.go, docs/design-direct-chats.md). Only between two
close people, and only with calls on. The person sees no difference.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| DIRECT-1 | server, close chat | the server goes over its limit | linking, then direct | every page gets `direct`; the lower id offers; no visible change |
| DIRECT-2 | direct | send a message | direct | it goes over the link; the server sends no `dm`; my bubble shows at once |
| DIRECT-3 | direct | they read my message | direct | "Seen" shows, sent over the link |
| DIRECT-4 | direct | the link closes | server | the next message goes through the server |
| DIRECT-5 | direct | the server has room again (under nine tenths of the limit) | server | every page gets `direct` off; links close |
| DIRECT-6 | server, chat open but not close | the server goes over its limit | server | no link: a link would show IP addresses; a step sent anyway is refused |
| DIRECT-7 | direct | block, leave, or they go away | server | the link closes at once |
| DIRECT-8 | direct | the link ends with a message not confirmed | server | the message is sent again through the server |


---

## 32. RECEIPT (doc only)

Read receipts (web/room/receipts.js, internal/chat/receipts.go): one
"Seen" line under the newest of my messages the other person has read.
The server passes a `seen` only between close people who both have
receipts on, and drops the rest silently.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| RECEIPT-1 | open chat, not close, or a knock | they read my message | none | no Seen line and one tick; the server drops the step |
| RECEIPT-2 | close chat, both on | they read my message with the chat on screen and the tab in front | seen | "Seen HH:MM" under that message; two ticks on it and on my messages before it |
| RECEIPT-3 | either side has Read receipts off (My card) | they read my message | none | neither side sends or sees Seen; messages stay at one tick |

## 33. OFFLINE

The offline page (web/sw.js, web/offline.html, web/offline.js). The
service worker keeps one page and the files it needs, and shows it when
Drift is opened with no signal. Losing the signal while Drift is open is
CONN (the "Offline. Trying to reconnect..." bar), not this table.
Playwright cannot cut a Firefox service worker off the network, so
Firefox checks OFFLINE-1 and OFFLINE-3 only.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| OFFLINE-1 | first visit | the app has loaded | kept | sw.js installs and keeps exactly the offline page, its script, the two stylesheets and the two fonts; nothing personal |
| OFFLINE-2 | kept, no signal | Drift is opened | offline page | "You are offline", the Drift name with its dot, Try again |
| OFFLINE-3 | offline page, no signal | Try again | offline page | "Trying...", then "Still no internet." |
| OFFLINE-4 | offline page | the signal comes back | Drift | the page reloads the address that was asked for, by itself, within about 5 seconds |

---

## 34. REPLY

Answering one message (web/room/reply.js, docs/design/tonight/reply.html).
A reply carries the number of the message it answers, never its words:
each page draws the quote from the messages it holds. The server only
checks that the number is an earlier message (internal/chat/protocol.go,
`answeredID`).

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| REPLY-1 | open chat | Reply beside a message | replying | "Replying to X" and the message sit over the box; the cursor is in the box |
| REPLY-2 | replying | the X, or Escape in the box | open chat | the bar goes; the words typed stay |
| REPLY-3 | replying | send | open chat | the message shows the quote on both pages; the bar goes |
| REPLY-4 | a reply on screen | the message answered is mine | none | the rule beside the quote is red and the name is "You"; someone else's is grey |
| REPLY-5 | a reply on screen | tap the quote | none | the chat jumps to the message, which is lit for a moment |
| REPLY-6 | a reply on screen | this page does not hold the message | none | "A message that is no longer here", and nothing to tap |
| REPLY-7 | Lounge | Reply beside a line, then send | Lounge | the line shows the quote for everyone in the room |
| REPLY-8 | Lounge | someone answers my line | Lounge | their line is marked like a mention of me |
| REPLY-9 | Lounge, replying | switch to another room | that room | the bar goes: a reply never follows me into another room |
| REPLY-10 | a knock, or a chat that has ended | look at a message | none | no Reply: only an open chat can be written in |

---

## 35. RESEND

Sending a photo of mine again (web/media/resend.js,
docs/design/tonight/resend-photo.html). Two ways. "Send to someone else"
sends the same stored file again: the server checks it is mine on every
send (`media.Service.Attach`), so nothing is uploaded. My gallery
(web/media/gallery.js) is the photos I sent, kept in this browser
(IndexedDB), 24 at most for each account; a pick from it is uploaded
again from the device. Every row runs at laptop size and at phone size.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| RESEND-1 | close chat, a photo of mine in it | look at the photo | same | "Send to someone else" sits beside it, on the screen at both sizes; not on a voice note or a GIF from the GIF search |
| RESEND-2 | close chat | Send to someone else | picking people | my other close chats with a box to tick (5 at most); open chats that are not close are greyed with the reason; Open once starts where the send sheet left it |
| RESEND-3 | picking people | tick someone, Send | close chat | each person gets a photo message of their own; "Photo sent to X." |
| RESEND-4 | close chat, a photo in my gallery | Photo, Send this one | close chat | the newest photo is chosen; it is sent to this chat; the gallery does not keep it twice |
| RESEND-5 | choosing | Choose a new photo | the phone's picker | as Photo did before; with an empty gallery Photo opens the picker at once |
| RESEND-6 | close chat, a photo they sent me | look at the photo | same | no "Send to someone else", and it never enters my gallery: a photo someone sent me is never passed on |
| RESEND-7 | close chat | send a photo | close chat | the photo, exactly as sent (blurred stays blurred), is kept in this browser |
| RESEND-8 | a photo in my gallery | load the page again | same | the gallery is still there; the sheet says photos are kept on this device only |
| RESEND-9 | choosing | Remove from this device | choosing | the chosen photo leaves the gallery; with none left the picker opens |
| RESEND-10 | any | Leave Drift | entry | every account's gallery is removed from this device, like their chats |

---

## 36. ACCESS

Using Drift without sight, without a mouse, or with assistive technology
(docs/design/accessibility.md, docs/research/accessibility.md). A screen
reader hears new messages from one calm voice (web/core/announce.js), not
from the lists themselves.

| id | state | event | next | notes |
| --- | --- | --- | --- | --- |
| ACCESS-1 | any main screen, laptop and phone | run the accessibility checker (axe-core, WCAG 2.2 A and AA, best practice) | same | no rule fails: the front page, the Lounge, Tonight, a profile, a private chat, the Leave sheet, the Chats list, Me |
| ACCESS-2 | open chat on screen | they send a message | same | a screen reader hears "name: words"; each bubble says who wrote it and when; the chat is a log named after them |
| ACCESS-3 | Lounge on screen, focus not in a private chat | someone says a line | same | read as "name: words"; a line to me as "name, to you: words"; more than 3 within 1.5 seconds are summed up as "N new messages in the room" |
| ACCESS-4 | another chat or tab on screen | a message from someone else | same | "New message from X", at most once in 10 seconds per person; their words are not read |
| ACCESS-5 | a sheet opened from a button | Escape | the page | the sheet had a spoken name (its heading); focus goes back to the button |
| ACCESS-6 | typing @ in the box | arrows, Escape | list, then box | the box is a combobox pointing at the picked row; Escape closes only the list, a reply being written stays |
| ACCESS-7 | private chat, window lost focus | press a key in the page | chat shows | the curtain lifts; the mouse leaving the window no longer hides the chat |
| ACCESS-8 | a held photo open | another window takes focus | same | the photo stays open; only a hidden tab, the capture keys or printing close it |
| ACCESS-9 | Me, Accessibility | Read new room messages aloud: Off | Lounge | room lines are no longer read; Only to me reads lines to me only; private chats are always read |
| ACCESS-10 | Me, Accessibility | Easier reading on | every screen | 18 px text, line height 1.8, wider letter and word gaps, off-white on #121212; kept after a reload |
| ACCESS-11 | Me, Accessibility, Tap to show on | open a held photo, tap, tap | viewer | the first tap shows it, the second hides it; the button says "Tap to show" and is pressed while shown |
| ACCESS-12 | signed in | first Tab | skip link | "Skip to message box" shows at the top left; Enter puts the cursor in the box on screen |
| ACCESS-13 | any | an error note | same | it stays, with all its words, until closed or its form is fixed; calm notes still go by themselves |
| ACCESS-14 | phone, a profile | look | same | Previous and Next show as well as swipe |
| ACCESS-15 | Windows high contrast | a switch on and one off | same | they look different, in the person's own colours |

---

## 37. PRIDE

Gender words, orientation and flag faces (docs/design/gender-and-pride.md).

| ID | State | Move | Ends in | Check |
|---|---|---|---|---|
| PRIDE-1 | front page | look at I am, press Other, search, pick | card | three chips: Woman, Man, Other; Other opens the grouped list; search hides rows and empty groups; the picked word shows on the Other chip, is saved with its group, and others read it ("Trans woman, 25") |
| PRIDE-2 | the list | write my own word | card | it needs a filter group (Women, Men, Non-binary people) before it is used; saved as written in that group |
| PRIDE-3 | My card | pick orientation words | same | up to 3; a fourth says "Up to 3."; saved but not on the profile others see |
| PRIDE-4 | My card | Show on my card | profile | others see "Lesbian, Queer, Bisexual" on the profile |
| PRIDE-5 | My card | Wear a flag on my face, pick Trans | every face | my face and the face others see is /avatar/v3/flag-trans/..., drawn in the trans flag's colours |
| PRIDE-6 | in a country where being LGBTQ is a crime | open My card; others look | same | My card says why instead of the switches; others see no gender word, orientation or flag, even when they were saved |

## Coverage list

Every row above is one (state, event) pair. Its id is the first column.
The suite reads the ids from this file, so this file is the one list. A
test names the ids it walks:

```js
test('report a room message', ['REPORT-1', 'REPORT-2', 'REPORT-3', 'REPORT-4', 'REPORT-5'], async (t) => { ... });
```

At the end the runner prints every id with one of:

- **passed**: a test walked it and saw the next state on the page.
- **passed (fake server)**: walked against canned `/admin/*` answers
  (`tools/e2e/lib/fake-desk.mjs`), so the desk starts with known reports,
  words and log rows. Real staff sign-in is tested against the real
  server (`tools/e2e/tests/13-staff.mjs`).
- **passed (fake frame)**: the page got a frame the real server only sends
  after a staff action (kick, ban), given to it by the test.
- **failed**: a test walked it and the page was wrong.
- **not covered**: no test yet, with the reason.

## Fuzz runs

The tests above walk the paths someone thought of. The fuzzer walks the
rest: one browser does random things to the real page (press, type ugly
text, keys, swipe, resize, back, reload, go offline, hide the tab) while
bots knock, write and leave from the other side.

Run it with `node tools/e2e/fuzz.mjs --seed N [--steps N] [--phone]`. The
seed decides the whole run, so the same seed shows the same finding
again. It exits 1 when it found something, and writes a report and
screenshots to `--out`.

After every step it checks rules that must always hold:

- the page is not blank and does not scroll sideways;
- the app's own words never show `undefined`, `NaN`, `[object Object]`
  or an unfilled `{placeholder}`;
- an open dialog and every note are inside the screen;
- the focus is not behind an open dialog;
- no page error, no refused state-machine move, no server 5xx.

A run stops early when its own random steps end the session (Leave).

| date | build | runs | result |
| --- | --- | --- | --- |
| 2026-12-12 | profile browsing, before the fix for F168 | laptop seeds 1, 2, 3; phone seeds 1, 2; 400 steps each | one real finding, F168 (seeds 2 and 3 on a laptop). Phone seed 2 saw a 3px sideways scroll in the middle of a spring-back; the fuzzer now looks again after 350 ms before it notes anything |
| 2026-12-13 | with F168 fixed and the three message-box buttons (F169) | laptop seeds 2 (59 steps, then it left Drift), 3, 4, 5; phone seeds 2, 3, 4 (380 steps) | 0 findings |

Seen and not fixed: one letter with 40 stacked accent marks draws over
the lines above it in the Lounge. It is cosmetic and stays inside the
feed.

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
| F30 | An automatic ban on a similar device (the same screen, time zone, languages, cores and platform, from the banned account's address) copied the first ban's end, which can be forever. Phones of one model share those traits and many people share one address, so a stranger could be banned for good with nobody looking: the desk's evasion box left out every banned account. Now only the same browser copies the whole ban. A similar device gets at most 7 days, like a network ban, and the box lists it with "banned automatically until" and "Same ban as X". | internal/moderation, internal/device, web/desk | 3 | fixed (review note 9); Go tests `TestAutoBanCopiesTheWholeBanOnlyForTheSameBrowser`, `TestSuspectsListsAnAutomaticBanOnASimilarDevice`, `TestUpgradeAddsMatchedUser`, and the browser test `desk: an automatic ban on a similar device is listed and can get the full ban` (DESK-48). Review note 31 is fixed too (F98, F99) |
| F31 | Two Leave and blocks within the Undo time shared one toast. The second took the first one's place, so the first block could no longer be undone, and the Undo left on screen unblocked only the second person. Now each Leave and block has its own toast, and its own chat kept for Undo. | web/room/people.js | 2 | fixed (review note 7); test `closeness: two Leave and blocks in a row each keep their own Undo` (BLOCK-12) |
| F32 | Toasts stay on screen after Leave Drift. So after a Leave and block, Leave Drift, and someone else signing in on the same page within 10 seconds, the old toast's Undo unblocked that person for the new account, lifting a block of their own if they had one. Once Undo brings the chat back, it would also have shown the old account's chat, with its messages, to the new person. Now Undo works only for the account that left the chat. | web/room/people.js | 2 | fixed (review note 7); test `closeness: an Undo left by someone who left Drift does nothing for the next person` (BLOCK-13) |
| F33 | A moderator's ban did not always take an automatic ban on a similar device off the desk's evasion box. The automatic ban copies every browser the account was seen on, one maybe 6 days before. Once the janitor forgot that browser (7 days after it was last seen), only the banned list still had it, and a later ban reached only the browsers still recorded. So that row kept naming the first ban: the box went on showing "banned automatically until" for a moderator's permanent ban, or offered "Same ban as" again after a shorter one, and the row could outlive a shorter ban. Now a ban gives its terms to every row the account has on the list, in one transaction, and the box counts an automatic ban's mark only while that ban runs. | internal/device | 2 | fixed (review note 9); Go tests `TestModeratorBanReachesBrowsersNoLongerRecorded`, `TestSuspectsIgnoresTheMarkOfAnEndedAutomaticBan` |
| F34 | When deleting a banned person's letters failed (for example, the database stayed busy for 5 seconds), a ban stopped right after the kick: no karma, no reports closed, no audit row. An automatic ban on the same browser can last for good, is not in the evasion box, and nothing runs it again, so nobody could find it or lift it from the desk. The letters still arrived too. Now the ban finishes and answers as a success; the server logs the failed delete, since an error would only get the ban sent again and counted twice. No letter from someone banned is delivered while the ban runs, and the next janitor sweep (every 10 minutes) deletes the letters, so they do not arrive when the ban ends either. | internal/moderation, internal/letters, internal/janitor | 2 | fixed (review notes 10 and 41); Go tests `TestBanKicksEvenWhenLettersFail`, `TestAutoBanIsLoggedEvenWhenLettersFail` (internal/moderation), `TestDueHoldsBackABannedWritersLetters`, `TestDropPendingFromBanned` (internal/letters), `TestSweep` (internal/janitor). Only a ban that ends, or is lifted, before the next sweep still lets the letters through |
| F35 | The name hold could keep names from everyone. Every closed socket held its name for 10 minutes, however short the visit, and each reconnect started the 10 minutes again. A script that connected for a moment every few minutes kept a name for as long as it liked, while never being seen in the room, so nobody could report it and staff could not find it. Now only a visit of a minute (`NAME_HOLD_AFTER`) holds the name. A shorter visit keeps only a hold that was already running, until its old end, and a new socket that takes over from a live one goes on with the same visit. | internal/chat | 3 | fixed (review notes 8 and 24); Go tests `TestOnlyARealVisitHoldsTheName` (internal/chat) and `TestNameHoldAfter` (internal/config). The browser name tests (SESSION-2, SESSION-4, SESSION-12, SESSION-13) first wait out the suite's 1 second (`stayForNameHold`), so they still test a held name |
| F36 | Leave and deleting an account left a face for everyone the person saw in the browser's cache, for up to a year, with each person's name in its web address. On a shared computer the next person could read who the first one saw on Drift. The privacy page said Leave removes everything Drift keeps in the browser. Now every answer to Leave, and the answer to a delete that worked, carry `Clear-Site-Data: "cache"`, so the browser empties Drift's cache where it can, and the privacy page lists the faces. A delete refused for a mistyped name leaves the cache alone, since the person is still signed in. | internal/auth, internal/httpx, internal/site | 2 | fixed (review note 12); Go tests `TestLogoutRevokesEveryToken`, `TestDeleteAccount` (internal/auth), `TestClearSiteCache` (internal/httpx), `TestPrivacyNamesWhatTheBrowserKeeps` (internal/site) |
| F37 | The privacy page, dated 2026-12-07, said face blurring runs on Drift's server and that fonts come from Google Fonts. Faces are blurred in the browser, with a face detector Drift serves itself, and the fonts are Drift's own. The page now says so and no longer names Google. | internal/site | 1 | fixed (review note 12); Go test `TestPrivacyNamesOnlyTheOtherServicesUsed` |
| F38 | Block on a card sheet saved the person as "?" in Me, Blocked people when they had left while the sheet was open and there was no chat with them. Since F26 the sheet stays open after a leave, with Block and Report, but Block looked for the name only among the people online and the chats, and they were in neither. Blocked people is the only way back from a block, and a "?" row does not say whom it would unblock. Now the sheet passes on the name it shows. | web/room/people.js | 2 | fixed (review note 16); test `card sheet: Knock is right after my connection drops and comes back, and Block keeps their name` (PERSON-14, PERSON-4) |
| F39 | CHAT-17 said the old messages are cleared when they come back. Since d22ec9b they stay, above a divider (markRestart), and BLOCK-11 said so, so the plan said two opposite things. The test that claimed CHAT-17 never walks it: after its reload the chat is `past`, and Knock again starts a new one. | docs/test-plan.md, tools/e2e | 1 | fixed; CHAT-17 now says what the code does, and `closeness: Undo after the other side reloaded brings the chat back ended` claims it: it sees the old message and the divider, then knocks again |
| F40 | The @ list and the mention marks used everyone online, in every room. Since place and tag rooms came (Dec 5), "@" in a city or tag room offered people who were not in it, and a name there was drawn as a mention, so it looked as if they were reached, though they never got the line. The server told nobody who was in a room. Now each room's people get its list from the server (`room_people`), and the page offers and marks only them; the main room still offers everyone online. | web/ui/mentions.js, internal/chat | 2 | fixed; Go tests `TestRoomPeopleGoOnlyToThePeopleInTheRoom`, `TestRoomPeopleHideBlockedPeople`, `TestFlushRoomPeopleMerges`, `TestFlushRoomPeopleSkipsBothSidesOfABlock`, `TestRoomPeopleListIsSharedUntilTheNextFlush`; browser tests `rooms: @ offers and marks only the people in the room on screen` (MENTION-9 to MENTION-12) and `rooms: @ offers the people the server lists for the room...`; unit test tools/e2e/unit/roompeople.test.mjs |
| F41 | A join took any open room's id. Room ids are small counting numbers, so a hand-made client could join any city's or tag's room and read its lines, and with room lists it would also see who is in it. Now a place or tag room is only for the people from there or with that tag, and a join for another one answers "that room does not exist", as for a closed room. A room joined on an earlier visit that is no longer one's own is left out of the next visit too. | internal/chat/rooms.go, choices.go | 3 | fixed; Go tests `TestJoinRefusesSomeoneElsesPlaceRoom`, `TestStartRoomsKeepOnlyRoomsOneMayPick`; browser test `rooms: @ offers and marks only the people in the room on screen` (ROOM-21) |
| F42 | Turning on Hide my city took the city off the card but left the person in their city's room until they reconnected, so their lines there, and now its list, still placed them in that city. Now the server takes them out of the city room at once and sends their places without it. The page drops the city lounge and, if it was on screen, shows the main room. | internal/chat/places.go, web/room/rooms.js | 2 | fixed; Go test `TestHidingTheCityLeavesTheCityRoom`; browser test `rooms: @ offers the people the server lists for the room; hiding the city or taking off a tag leaves its room` (ROOM-20) |
| F43 | A leave for a room one was not in still restarted that room's idle time when it was empty, so a script could keep any place room open by leaving it again and again. Now such a leave changes nothing. | internal/chat/lifecycle.go | 1 | fixed; Go test `TestLeavingARoomOneIsNotInChangesNothing` |
| F44 | The toast for a mention in a room not on screen said "in the room", not which room, and the Rooms sheet only counted "1 new" there. Now it names the room: "X mentioned you in #music". | web/session/frames.js | 1 | fixed; browser tests `rooms: @ offers and marks only the people in the room on screen` (MENTION-12) and `rooms: in the place and tag rooms at once...` (ROOM-10) |
| F45 | MENTION-8 (Mention on a card) and a test that claimed it outlived the button, removed on Dec 6 (f144bcc); the function behind it had no caller. SPEC.md still said the app is in one room at a time. | docs/test-plan.md, web/room/layout.js, SPEC.md | 1 | fixed: the row, the claim and `mentionInRoom` are gone, and SPEC.md says the page is in several rooms at once |
| F46 | The fake desk's socket never answered the page's "back in view" check (`hidden` false, answered by `awake`), so 5 seconds after it opened the page took it for dead and closed it. Every frame a fake-desk test handed the page after that was dropped without a word, so a longer fake-desk test could not pass. | tools/e2e/lib/fake-desk.mjs | 1 | fixed: the fake answers `awake` as the hub does; found by `rooms: @ offers the people the server lists for the room; hiding the city or taking off a tag leaves its room`, which failed before it |
| F47 | Once a deleted account's row was kept (switched off, not removed), letters still went through: one could be sent to it, and one it wrote before the delete could still arrive. Now a letter to or from a deleted account is refused with "this person is not available", letters from one are held back, and the delete removes every letter to and from it. | internal/letters/letters.go | 2 | fixed; Go test `TestLettersAndDeletedAccounts` failed before it ("a letter to a deleted account: <nil>") |
| F48 | The karma recorder writes its events in one insert, so one event for an account erased since it was queued (a guest the sweep removed, a deleted account whose time ran out) failed the whole batch, and every other person's events in it were lost. Now a batch that fails on a constraint is written one event at a time, and only the bad event is lost, as the message writer does. | internal/karma/store.go | 2 | fixed; Go test `TestRecorderKeepsABatchWithOneBadEvent` failed before it ("stored 0") |
| F49 | ACCOUNT-5 and ACCOUNT-6 said "member or guest", but Me shows Delete my account to members only (a guest has Save my card and Leave Drift), and ACCOUNT-6 said the name is free again, which a kept account no longer does. | docs/test-plan.md | 1 | fixed: the rows say member, and ACCOUNT-6 says what the delete now does |
| F50 | `TestFirstRoomNeedsFivePeople` failed about one run in 20 with `-race` (also at 21b2d40). The test harness keeps its peers in `harness.peers` so the garbage collector does not close their sockets, but nothing kept the harness itself: once a test stopped naming it, the harness and all its peers could be collected at once, and the server rightly saw the five people in the city room leave just before the sixth reconnected. Now the harness's cleanup closes its peers' sockets at the end, which keeps the harness until then. The server was right. The same bug hit `TestSamePhotoOverAndOverMutes` once in a review's `-race` run: asha, who gets the photos, is not named after the loop, so her socket was collected; the fourth photo then found her away and got an error, not the mute, and the test waited 3 seconds for a notice that never came. `peer.expect` now names the frames it skipped when it times out (`skipped [presence leave error FORBIDDEN]`), so the next such failure says what came instead. | internal/chat/hub_test.go | 1 | fixed; 0 failures in 600 runs with `-race` (16 to 18 in 300 before) |
| F51 | When one person opened two sockets at the same moment (two tabs restored together, or a double reconnect), the first one could join its rooms after the second had replaced it. The server registers a socket and then puts it in its rooms, and the second socket registered in between. The closed socket then sat in each room, and when it ended it told everyone there that the person went out, while their live socket was still in the room. Their lists of that room dropped the person, so the @ list stopped offering them there. It happened in 6 to 16 of 100 tries. Now only a person's current socket can join a room. | internal/chat/rooms.go | 2 | fixed; Go test `TestReplacedSocketCannotJoin` failed before it ("the room heard in [], out [10]") |
| F52 | Turning on Hide my city missed the city room when it was closed at that moment. The sweep closes a room nobody is in, and the next person from that city opens it again with the same id. The server looked for the city room only among the open rooms, so it sent no `places` and kept the room as one the person may pick: the page kept the lounge, and a join once it opened again was let in, which told everyone there, through `room_people`, that the person is from that city. Now the server keeps the city room's id from the connect, so hiding the city drops it and sends `places` either way. | internal/chat/places.go | 2 | fixed; Go test `TestHidingTheCityLeavesTheCityRoom` failed before it (no `places` came: `waiting for "places", skipped [presence update]: ... i/o timeout`) |
| F53 | Taking a tag off the card left the person in that tag's room until they reconnected, listed to everyone there through `room_people`, and they could join it again. On an 18+ app a tag such as "married" can be as private as a city. Now the server takes them out of the room at once, and the room stops being theirs, also when it was closed at the time and opens again later (the server keeps each tag room's tag from the connect). The page gets its tag rooms in the `places` frame (new: `tag_rooms`) and drops the room; if it was on screen, the main room shows. A tag added during the visit still gets its room at the next connect (review note 45). | internal/chat/places.go, presence.go, web/room/rooms.js | 2 | fixed; Go test `TestRemovingATagLeavesItsRoom` failed before it (no `out` for the tag's room: `waiting for "room_people": ... i/o timeout`); browser test `rooms: @ offers the people the server lists for the room; hiding the city or taking off a tag leaves its room` (ROOM-22) failed before the page change ("never got back in the main room") |
| F54 | A leave was remembered for any room id (review note 44). A leave for a made-up id, or for a room the person was not in, went into their list of left rooms: in memory, with no limit, and the whole list was copied under the hub's lock on every leave. A script could add 172,800 ids a day. Now a leave is remembered, and saved, only when it took the person out of a room. | internal/chat/hub.go, lifecycle.go | 2 | fixed; Go test `TestLeavesOfRoomsOneIsNotInAreNotRemembered` failed before it ("kept {left:[5 999 1099511627776] joined:[]} and saved [...]") |
| F55 | SPEC.md said a room's `ids` list has everyone in it, you included. Joiners share one list until the room's next batch, so it is who was in the room when it was built: it can leave out you and others who joined in the same second, who come in the next batch's `in`. A count built from it can be short for up to a second. | SPEC.md, docs/room-people.md | 1 | fixed: both now say so; Go test `TestRoomPeopleListIsSharedUntilTheNextFlush` shows it |
| F56 | With `STAFF_TWO_STEP` on, a staff account whose two-step sign-in was not on yet still had staff powers on the socket. Its `@all` called the whole room (the chime, the @ badge and a toast for everyone there), and its `@any` skipped both limits. Every staff route refuses such an account, so a stolen staff password alone could call every room it joined. Now the server works out at connect, by the same rule as the staff routes (`auth.IsStaffReady`), whether the connection may use staff powers, and `markCall` needs it. `hello` tells the page (`staff_ready`), and the @ list offers `@all` only then. A role taken away still counts at once; a role given counts from the next connect. | internal/auth/service.go, internal/chat/handler.go, calls.go, lifecycle.go, web/ui/mentions.js | 2 | fixed; Go test `TestAllNeedsStaffTwoStep` failed before it (`staff without two-step called @all, marked "all"`); browser test `staff: two-step sign-in and the attack switches` (MENTION-21) failed before the page change (`@all offered before two-step happened, but it should not`) |
| F57 | `GET /media/own` let staff open anyone's image, hidden ones too, on the role alone. With `STAFF_TWO_STEP` on, a staff account whose two-step sign-in was not on yet, so one reached with a stolen password alone, could open any private photo. Now the route asks the same rule as the staff routes (`auth.IsStaffReady`). Before two-step is on, it answers `404` for anyone else's image, as for everyone. | internal/media/handler.go | 3 | fixed; Go test `TestOpenOwnNeedsStaffTwoStep` failed before it (`moderator before two-step opened someone's image: 200, want 404`) |
| F58 | The @ list put `@all` before the people for staff and offered it for any start of "all". So typing "@al" for Alex and pressing Tab or Enter called the whole room. Now `@all` shows only once the whole word "all" is typed, and after the people whose names match. `@any` stays first. | web/ui/mentions.js | 2 | fixed; browser test `staff: @all calls everyone in the room, with the chime, the @ badge and a toast` (MENTION-20) failed before it (`never saw .mention-pop .mention-opt:first-child with "Alex_33343817"`) |
| F59 | The name check reads look-alike letters, but a capital I and the digit 1 never counted as an l, nor an l as a capital I. In the app's font they look the same, so `AII` looked like `ALL` in the @ list, and `OfficiaI`, `Officia1` or `ADMlN` looked like staff. Now each I, l or 1 in a name may be read as an i or an l, in each place on its own (F74 finished this). `Ali`, `Sally` and `Al1ce` stay free; `ALI` is refused, as it reads as `ALl`, that is `all`. | internal/user/model.go | 2 | fixed; Go test `TestProfileInputParse` failed before it (`calls the room with I for l`: `ok = false, err = <nil>`, the same for channeI, OfficiaI, Officia1 and ADMlN) |
| F60 | A request that passed the login check just before Delete my account, and finished after it, brought the account back without Keep my account. A password change wrote the new password and signed a token at the new token version, which worked again on a deleted account. Save my card likewise gave a deleted guest an email and a password, and took it out of the guest sweep. Now a new password and Save my card change nothing for a deleted account (`404` "user not found"), in SQL and in the test store alike, and `Resume` refuses a deleted account whatever its token. | internal/user/repository.go, usertest/memory.go, internal/auth/service.go | 2 | fixed; Go tests `TestPasswordChangeFinishingAfterDeleteStaysOff` and `TestSaveMyCardFinishingAfterDeleteChangesNothing` (internal/auth) failed before it (`a password change after the delete went through, and its token resumes with <nil>`; `Save my card after the delete went through`), and so did `TestDeletedAccountsTakeNoNewPasswordOrEmail` (internal/user: `SetPassword on a deleted member: <nil>, want ErrNotFound`) |
| F61 | An upload still running when its owner deleted the account (a slow photo, a voice note being encoded, a GIF being fetched) finished after the delete had taken the owner's images. It left a new image behind, row and files, that nothing deleted until the final erase. Now the insert checks that the owner is there and not deleted, as a letter does. A refused upload gets `404` "user not found" and its files are removed. | internal/media/repository.go | 2 | fixed; Go test `TestUploadAfterDeleteIsRefused` (internal/janitor) failed before it (`an upload that finished after the delete: image 1, <nil>; want user not found`) |
| F62 | Delete my account deleted every image of the account, also the ones an open report was about and the ones reports or a moderator had taken down (review note 58). So a reported person could wipe the evidence by deleting the account and pressing Keep my account, and the moderators were left with a report about nothing. Now the delete keeps what an open report still needs (`moderation.MediaReportsNeed`: the image a report names, the image of a message a report names, and the original or copy linked to either). Each is taken down and its files hidden. Staff can still open it; the owner and the people it was sent to get `403`, also after Keep my account. Dismissing the reports leaves it down while the account is deleted. The final erase still removes it. Everything else goes, also an image already taken down that no open report needs (finding F71). | internal/moderation/repository.go, service.go, internal/janitor/accounts.go, internal/media/service.go, internal/site/legal.go | 3 | fixed; Go test `TestDeleteKeepsWhatReportsNeed` (internal/janitor) failed before it (`the reported photo: <nil>, image not found; want it kept and taken down`, the same for the photo of a reported message, the reported blurred copy, its original and the photo reports took down); `TestMediaReportsNeed` (internal/moderation); `TestDismissKeepsADeletedAccountsPhotoDown` failed before the dismissal check (`dismissing the report brought back a photo of a deleted account`); `TestEraseRemovesKeptImages`; `TestPrivacySaysWhatDeletingAnAccountDoes` failed before the privacy page said so |
| F63 | The final erase (of a deleted account, and the guest sweep) left the person's name in the moderation log, on the `delete_account` and `restore_account` rows of their own delete. An erase is meant to keep only what keeps Drift safe, and those rows do not. Now the erase blanks the name on those rows in the same transaction. Bans and other moderation rows keep it. | internal/janitor/janitor.go, internal/database/schema.sql | 2 | fixed; Go test `TestEraseBlanksTheNameInTheOwnersAuditRows` failed before it (`the erased account's delete and restore rows with no name: 0, want 4`; `rows still naming an erased account, other than its ban: 4, want 0`) |
| F64 | The privacy page said messages, letters and images are deleted after the retention (7 days), but for members only the originals behind blurred photos were, with their copies. A member's other photos, voice notes and GIFs stayed until the account was deleted (review finding server-accounts F5, older than this batch). That rule also deleted a reported blurred copy with its original, and a copy made or sent after the cutoff. Now the retention job deletes every image, rows and files, once it was uploaded or last sent before the cutoff (`PurgeMedia`), oldest first, 1,000 at a time. It keeps a card photo, what an open report still needs (`moderation.MediaReportsNeed`), what is taken down, and an original whose blurred copy is newer, a card photo or in a newer message. A copy a moderator removed does not keep its original. The privacy page and the /anonymous-chat page say so. | internal/janitor/janitor.go, internal/site/legal.go, pages.go | 3 | fixed; Go test `TestSweepDeletesOldMediaNothingNeeds` (internal/janitor) failed before it (`images left [0gif 1voice card copy-of-card dismissed new plain reported sent-after sent-before taken-down]`: the plain photo, voice note and GIF stayed, and the families of the reported and the newer copies were gone); `TestSweep` and `TestSweepStopsPurgingMediaOnAnError` (the batches, with the fake store); `TestPrivacySaysHowLongImagesAreKept` (internal/site) failed before the page said so; benchmarks `BenchmarkPurgeMediaFindsNothing` (12 ms under the write lock at 50,000 images) and `BenchmarkPurgeMediaFullBatch` (18 ms). Still open: review notes 61 and 62 |
| F65 | The desk's report card for a deleted account said "Only a ban still does anything here". But Remove message still matters, since the account can come back (a line not removed comes back into the room's history after a restart, review note 56), and since F62 Remove photo works on the image the delete kept. A card about an account erased for good said "only the report can be closed", yet still offered Remove message or Remove photo, which could only fail: the lines and images went with the account. Now the line says the owner can bring the account back, so what the moderator does still counts, and that Mute and Kick are left out because they do nothing while it is switched off. A card about an erased account offers only Dismiss. | web/core/words.js, web/desk/desk.js | 2 | fixed; browser test `desk: a report about a deleted account offers Remove and Ban, not Mute or Kick; an erased one only Dismiss; the audit log names deletes` (DESK-49, DESK-51) failed before it (`never saw .fine with "Deleted by its owner on December 1, 2026. They can sign in to bring it back, so what you do here still counts."`), and with only the words fixed (`buttons on an erased account's report: Remove photo,Dismiss report`) |
| F66 | With `DELETED_ACCOUNT_DAYS` set, the janitor erases a deleted account that many days after the delete, but the delete sheet and the note after the delete named no limit ("To bring the account back, sign in with your email and password"), and the sign-in note gave no date. Someone who came back on day 30 of 28 got "Wrong email or password." The server never told the page the setting. Now hello sends `keep_deleted_days` and the `account_deleted` answer `erase_at`. The sheet and the note say "within (days). After that it is erased for good.", and the sign-in note adds "It is erased for good on (date)." At 0 the words are as before. The sheet also said every photo and voice note is deleted; since F62 one that a report still needs is kept, hidden, for the moderators, and the sheet now says so. | internal/auth/service.go, internal/chat/lifecycle.go, internal/httpx/httpx.go, web/core/words.js, web/ui/me.js, web/session/enter.js | 2 | fixed; Go tests `TestDeletedSignInSaysWhenTheAccountIsErased` (internal/auth: `keep 672h0m0s: erase_at = "", want 2027-01-05 ...`), `TestErrorSendsItsDateOnlyWhenItHasOne` (internal/httpx) and `TestHelloSaysHowLongADeletedAccountIsKept` (internal/chat: `keep_deleted_days = <nil>, want 28`) failed before it; browser test `account: delete needs the name typed, says how long it can come back, and switches the account off; Keep my account brings it back` (ACCOUNT-12, ENTRY-36) failed before the page change (`never saw dialog[open] with "sign in with your email and password within 365 days. After that it is erased for good. ..."`); tools/e2e/unit/words.test.mjs checks the words at 0 |
| F67 | The privacy page said a deleted account's "name and email stay taken meanwhile", and SPEC.md that "a deleted member's name still belongs to them". Only the unique member name keeps it: a guest can sign up with it, wear the same face (faces come from the name), and stay signed in after Keep my account, as with any member who is offline. The words now say what the code does: "No new member can take its name, and its email stays taken meanwhile." SPEC.md, docs/account-deletion.md, docs/requirements.md, docs/tonight-server.md and the comment on `DeleteAccount` say the same. Whether guests should be kept from members' names was review note 65: since F101 they are. | internal/site/legal.go, internal/auth/account.go, SPEC.md, docs | 2 | fixed; Go test `TestPrivacySaysWhatDeletingAnAccountDoes` failed before it (`How long we keep it does not say "No new member can take its name, and its email stays taken meanwhile."`) |
| F68 | The privacy page said "Member accounts: kept while you use them.", which reads as a limit for accounts nobody uses. Nothing erases a member who stops coming: the janitor removes only guests gone past the retention and deleted accounts past `DELETED_ACCOUNT_DAYS`. It now says "Member accounts: kept until you delete yours in Me (see A deleted account below) or ask us to." | internal/site/legal.go | 2 | fixed; Go test `TestPrivacySaysWhatDeletingAnAccountDoes` failed before it (`How long we keep it does not say "Member accounts: kept until you delete yours in Me (see A deleted account below) or ask us to."`, and `still says "kept while you use them"`) |
| F69 | docs/account-deletion.md (three places) and SPEC.md said a deleted staff member comes back only with their password and a two-step code. Sign-in asks for a code only when two-step is on for that person (`checkSecondStep`), and staff the admin makes start without it, so they come back with the password alone. Their staff tools stay locked until two-step is on (`STAFF_TWO_STEP`), so nothing was unsafe. The docs now say so. | docs/account-deletion.md, SPEC.md | 1 | fixed: the docs; the code was right. Go test `TestDeletedStaffWithoutTwoStepComeBackWithThePasswordAlone` (internal/auth) pins what the docs now say |
| F70 | Two new design notes and a benchmark comment called 8,900 people today's capacity on one core (docs/room-people.md, docs/room-calls.md, `flushSizes` in internal/chat/presence_test.go). Since the load test retried and the garbage collector was tuned, it is 16,000 on one core with a 2 GB box (docs/perf/README.md; `CAPACITY_USERS` defaults to it). They now say 16,000, and room-people.md gives the room lists' cost at 16,000 (+17% bytes, 0.7% of a core) next to the one at 8,900. | docs/room-people.md, docs/room-calls.md, internal/chat/presence_test.go | 1 | fixed: docs and a comment only |
| F71 | Delete my account kept every image that was already taken down. It also took down the original behind any copy that was taken down, and kept that too (the first fix of F62, review note 58). So when a moderator had removed a blurred copy, the delete hid the unblurred original behind it and kept it, though no open report needed it. Nothing deleted it after that. The retention job leaves taken-down images to the moderators, the final erase never runs while `DELETED_ACCOUNT_DAYS` is 0, and after Keep my account there is no erase at all. Without the delete, the retention job would have deleted it after 7 days. A photo that reports took down, whose report was dismissed just before the delete, was kept the same way. The privacy page says only what a report still needs is kept. Now the delete keeps only what an open report needs (`moderation.MediaReportsNeed`) and deletes every other image of the account, taken down or not, rows and files (`deleteUnneededImages`). It reads the keys before the delete, in the same transaction, so a blurred copy that the cascade deletes with its original loses its files too. | internal/janitor/accounts.go, SPEC.md, docs/account-deletion.md | 3 | fixed; Go test `TestDeleteKeepsWhatReportsNeed` (internal/janitor) failed before it (`the copy a moderator removed: <nil>, want deleted`, `the original behind a removed copy: its file is still on disk (<nil>)`, `a photo reports took down whose report was dismissed: its file is still on disk (<nil>)`). Its new case, the blurred copy of a photo nobody reported, fails when the keys come from `DELETE ... RETURNING` (`its blurred copy: its file is still on disk (<nil>)`). |
| F72 | Dismissing the last report on a photo that reports took down brings it back, unless its owner has deleted the account (F62). The dismissal read the owner first, then moved the files back and cleared `removed_at` with an update that checked nothing. A Delete my account that landed in between left the photo alone: it was taken down, and either no open report needed it any more or another open report kept it. The restore then made it live again for a deleted account. The person it was sent to could open it again, and it stayed until the retention job, though the privacy page says it is deleted at once. Now `ClearRemoved` brings an image back only while its owner exists and is not deleted, checked in the same update (`database.ExecOne`, with `user.ErrNotFound` when it changed nothing). `media.Service.Restore` moves the files back first and hides them again when the update changed nothing, so the row and the files always agree. With F71 the delete takes such a photo when no open report needs it, so either order ends with the photo gone or taken down. | internal/media/repository.go, service.go, internal/moderation/service.go | 2 | fixed; Go test `TestRestoreAfterTheDeleteLeavesThePhotoDown` (internal/janitor, the real store and image service: hide a reported photo, dismiss the report, delete the account, then restore) failed before it in its case with an open report on the photo's message (`Restore after the delete = true, <nil>; want not restored`, `the photo is served again: <nil>`, `the person it was sent to can open it again`, `the photo kept for the open report: <nil>, <nil>; want it taken down`). Its case with no other report passes since F71. `TestRestoreLeavesTheFilesHiddenWhenTheRowStaysDown` (internal/media) failed before it (`Restore for a deleted account = true, user not found; want false, nil`, `the files are served while the row is down`). Still open: the new review note on a restore and a delete that cross file by file |
| F73 | The retention job's pick and every account delete ask which images the open reports still need (`moderation.MediaReportsNeed`) while they hold the database's write lock. That lookup used `idx_reports_target` by report type alone, so it also read every closed report of that type, and reports are never deleted. With 200,000 closed reports (Apple M1) the pick took 20.4 ms instead of 11.6 ms, and a full batch 26.9 ms instead of 18.4 ms. An account delete, which asks three times since F71, took 27.0 ms instead of 0.46 ms. Every other write waits that long, and the cost grows with every report. The benchmarks seeded no reports, and docs/perf/README.md said every lookup used an index. Now the open reports have their own partial index, `idx_reports_open` on `(target_type, target_id)` where `status = 'open'`. It is in schema.sql, and upgrade 15 (schema version 16) adds it to databases that already exist. Both parts of the lookup use it (`EXPLAIN QUERY PLAN`). The benchmarks seed 200,000 closed reports, a new one times an account delete, and the perf page says what the index changed. | internal/database/schema.sql, sqlite.go, internal/janitor/store_bench_test.go, docs/perf/README.md | 2 | fixed; Go test `TestMediaReportsNeedReadsOnlyOpenReports` (internal/moderation) failed before it (`reads reports without the open reports index: SEARCH reports USING COVERING INDEX idx_reports_target (target_type=?)`, and `SEARCH reports USING INDEX idx_reports_target (target_type=?)` for message reports). `TestUpgradeIndexesOpenReports` (internal/database) failed before it (`DROP INDEX idx_reports_open no such index: idx_reports_open`). `TestSchemaAndSettings` and `TestUpgradeFromVersion1` want version 16. Benchmarks `BenchmarkPurgeMediaFindsNothing`, `BenchmarkPurgeMediaFullBatch` and `BenchmarkDeleteAccount`, before and after, are in docs/perf/data/purge-media.txt |
| F74 | The F59 fix read a name three ways: as written, with every I and 1 as l, and with every l as I. Each way read a letter the same all through the name. So a name that used a stroke for an i in one place and for the l in another got through: `Offic1aI` (1 for i, I for l), `Off1cia1`, `OffIciaI`, `Drift_OffIciaI` and `Offlcial` were all free, and each reads as "Official". Anyone could take one and pose as staff in rooms, private chats and the @ list (with no badge and no powers). Only "official" has both an i and an l, so the other reserved words were safe. Now the check goes letter by letter: each I, l and 1 is marked as a stroke, and a stroke matches an i or an l, in each place on its own. A capital L is not a stroke, so `admLn` stays free. For all 18,129,475 names of 2 to 4 characters the answer is the same as before, and all 4,136 case and stroke spellings of the reserved words and call words are refused. | internal/user/model.go, SPEC.md, docs/room-calls.md | 2 | fixed; Go test `TestProfileInputParse` failed before it (`reserved with 1 for i and I for l`: `ok = false, err = <nil>`, the same for Off1cia1, OffIciaI, Drift_OffIciaI and Offlcial) |
| F75 | Since F53, taking a tag off the card sends the `places` frame, and the page replaces its own rooms with it. But the frame listed only the rooms open at that moment. A place or tag room the person left earlier closes after 10 empty minutes, yet it stays theirs: it opens again with the same id, and their join is let in then. The frame left such a room out. With the country room closed, `places` had only the city, and Tonight read the city as the country: "Tonight in Mumbai" listed everyone online in India, with no rest-of-country part, and the Rooms sheet no longer offered India. With the city room closed, the city part and the busy line went. A closed tag room left the Rooms sheet until the next connect. Hide my city had the same gap. Now the server keeps the names of the person's own rooms from when they connected (`Client.ownNames`), and hello and the frame list every own room by those names, open or closed. | internal/chat/places.go, lifecycle.go, client.go, protocol.go, SPEC.md, docs/room-people.md | 2 | fixed; Go test `TestPlacesFrameKeepsClosedOwnRooms` failed before it (`places = [{101 Mumbai}], want [{101 Mumbai} {102 India}]` and `tag rooms = [], want [{104 #chess}]`) |
| F76 | The browser check "never @all to someone who is not staff" could not fail. Since F58 the @ list offers `@all` only for the whole word "all", but the step typed "@a", which offers `@all` to nobody, staff included. So a change that offered `@all` to someone who is not staff would still have passed. Now that person types the whole "@all" first, and the test checks for 1.5 seconds that `@all` is never offered. Then "@a" offers `@any` first, with what it does ("Highlight for everyone here"). MENTION-13 now says only what the tests check. | tools/e2e/tests/11-rooms.mjs, docs/test-plan.md | 1 | fixed; on a copy of the page with the staff check taken out of the @ list (`allCall` in web/ui/mentions.js), the new step failed (`@all offered to someone who is not staff happened, but it should not`) and the old step passed; on the real page the new step passes |
| F77 | The browser suite failed on GitHub at 21b2d40, though it passed here: "a photo showed before getting closer". No photo showed. Any change to a person draws their card on Tonight again, as a new node. Playwright's `locator.evaluate` finds the node in one call and reads it in a second; a redraw between the two left the test reading the replaced node. A node no longer in the page has no computed style in Chrome, so its picture read as `''`, not the face's `/avatar/` address. GitHub's slower machines let a redraw land in between more often. The closeness test now finds and reads the card in one step inside the page (`backgroundOf`), waits until a card is there, and prints what it read when it fails. | tools/e2e/tests/04-closeness.mjs, docs/ci.md | 1 | fixed; a replaced node reads `''` in the suite's Chromium (checked), and the test passes |
| F78 | The first nightly run (GitHub run 47990143947) failed in the Go test `TestFullQueueDrops`: "sent 7, drops 1; want 4 then a drop". The sender was right; the test was not. A queue that gets half full wakes the sender at once (a burst should not wait out the window). On a busy machine with the race detector, that pass could run in the middle of the test's 10 quick sends and empty the queue, so 7 went in before the queue was full. The test assumed no pass could run during the burst, and slept 50 ms instead of waiting for its first message. Now each try uses a new sender (after a pass, the next one waits out the hour-long window), reads the first message instead of sleeping, and a try that a pass ran during is made again, up to 10 times. A pass counts itself before it takes any queue, so `Stats.Passes` shows it. The test now also checks that the 4 queued messages arrive before the close, and that `OnDrop` is not told of a queue drop, which its comment said but nothing checked. | internal/fanout/sender_test.go | 1 | fixed: test only. 9,000 runs each with the race detector and CPU load (`-count 3000 -cpu 1,2,8`): the old test failed 18 times, the new one never; 65 tries saw a pass in the burst and were made again |
| F79 | The same nightly run failed in browser run 2 of 3: the mention test never saw the picked name in the @ list (`never saw .mention-pop .mention-opt[aria-selected="true"]`). A real bug, though small. Leaving the message box closes the @ list 100 ms later, and that close ran even when the box had focus again and the list was open anew. The test taps the Lounge tab (`sayInRoom`), which takes focus from the box, then types "hey @bo..." within 100 ms; the close from the tap then shut the new list. A person who taps away and straight back, then types "@", lost the list the same way, and Enter then sent the line instead of picking the name. Now focus coming back cancels the close (`mentionBox` in web/ui/mentions.js; MENTION-22). Found by running the test four at a time with CPU load (5 failures in 40 runs), with a probe that recorded every change to the list's hidden flag and the code that made it: each failure was the timer's close, with no reconnect and no focus change after the typing began. A failed browser test now also prints, for each person, how many sockets their page opened, how many hellos it got and what had focus (`pageNote` in tools/e2e/run.mjs). | web/ui/mentions.js, tools/e2e/tests/02-room.mjs, tools/e2e/run.mjs | 2 | fixed; the new step in the mention test (focus leaves the box and comes straight back) failed before it (`the @ list closed with the box in focus happened, but it should not`) and passes after. Under the same load the whole mention test failed 9 times in 100 runs before the fix and passed 60 of 60 after |
| F80 | The guest line on the enter card said "No email needed. Your card is gone when you leave." That was not true. Leave Drift only signs the device out (`POST /auth/logout`); the card stays on the server, and the janitor deletes a guest card `DATA_RETENTION` after the last visit (7 days by default; internal/janitor). Now it says "No email needed. If you stop visiting, your card is deleted." It names no time, as `DATA_RETENTION` can be as short as an hour; the privacy page gives the exact time. The entry test pins the line (ENTRY-39), so the old promise cannot come back unnoticed. The home page's search description in web/index.html promised the same ("No sign-up, no app, gone when you leave.") and is fixed too: the Go test `TestHomePageNeverSaysACardGoesWhenYouLeave` (internal/site) failed on the old words, in two runs, and passes after. | web/core/words.js, tools/e2e/tests/01-entry.mjs, web/index.html, internal/site/site_test.go | 2 | fixed; the new step in `entry: the page as the owner checked it by hand` failed before it, in two runs (`the guest line says "No email needed. Your card is gone when you leave."`) and passes after |
| F81 | Only the enter card showed a refusal the way docs/design/form-states.md says: in a red box, with the alert icon. Every other form (Save my card, Change password, Two-step sign-in, Delete my account, My card and its switches, Report, a letter, the desk forms and the rename sheet) set plain text, and `.error-text { color: var(--text); }` in web/v2.css made it white. So a refusal there looked like any other line, with no icon. Now one helper fills every form error box: `showFormError` puts in the icon and the words, and `clearFormError` empties the box (web/ui/controls.js). `withBusyForm`, `credentialForm`, My card, the switches, the enter card and the desk's reported photo use them. style.css draws every `.error-text` that is not empty as the enter card's box (`--error`, #FF6B61, 7.5:1 on black), and keeps the grey note. The white rule is gone. A knock refusal is not a form error: it stays a toast with the server's words. | web/ui/controls.js, web/ui/me.js, web/session/enter.js, web/desk/desk.js, web/style.css, web/v2.css, tools/e2e/lib/drift.mjs, tools/e2e/tests/06-report.mjs, tools/e2e/tests/07-card.mjs | 2 | fixed; the browser check `formErrorSeen` (the box is rgb(255, 107, 97) and holds the icon) failed before it, in two runs, in all 5 tests run on the old code: Change password (`the error "your current password is not right" is drawn rgb(255, 255, 255) with no alert icon; want rgb(255, 107, 97) with the icon`), the failed report, the My card save, the switch save and the wrong photo type. It passes after |
| F82 | docs/go-to-market.md said the adult rating tag (`<meta name="rating" content="adult">`) is on every public page, and that a test checks it. The faces page (/faces), which the sitemap lists, never had it, and the test looked at /terms only. Now web/faces.html has the tag. The Go test `TestEverySitemapPageSaysItIsForAdults` (internal/site) reads sitemap.xml and fetches every page it lists from what serves it in cmd/server/main.go: the site's own pages, the app at / (internal/static) and web/faces.html at /faces. The old /terms check is part of it now. | web/faces.html, internal/site/site_test.go, docs/go-to-market.md | 2 | fixed; the new test failed before it, in two runs (`/faces does not say it is for adults (meta rating)`) and passes after |
| F83 | The second nightly run (GitHub run 47997130184, on the F78 and F79 fixes) failed in browser run 2 of 3: the rooms test never saw "1 new" on the Rooms sheet (`never saw dialog[open] .room-row .room-new with "1 new"`). A real bug, already written down as review note 52 after the same failure once in a full local run on 2026-12-07. The Rooms sheet drew its rows and counts once, when it opened. The test opened Rua's sheet just after Sid sent a line; on a busy machine the line reached Rua a moment after the sheet was drawn, and the open sheet never showed it. A person with the sheet open saw the same. The same snapshot left out a room an admin opened while the sheet was open, and kept one they closed, which could still be picked. Now a line updates its row's count in place while the sheet is open, and the sheet draws itself again when rooms open or close, when the person's places or tags change, and after a reconnect. Focus stays on the same button through a redraw (pressing Leave from the keyboard used to drop it), moves to the room on screen when its own room is gone, and is scrolled into view. A review of the first version of this fix found three problems in it, fixed before it was committed: focus fell out of the sheet when its row's room went away; after Leave or Join in a long list the focused button could be out of view; and, with focus kept, a held Enter turned the room over again with every key repeat, sending a leave or join each time (above 20 commands in 10 seconds the server refuses them, and the page and the server could then disagree, review note 71). The failure's page note ruled out a reconnect: one socket and one hello on each page. | web/room/rooms.js, tools/e2e/tests/11-rooms.mjs, tools/e2e/lib/fake-desk.mjs, docs/ci.md | 2 | fixed; browser tests `rooms: the Rooms sheet switches, leaves and joins a room` (ROOM-23, ROOM-15, ROOM-24 after a reconnect), `rooms: an open Rooms sheet follows rooms that open and close` (ROOM-24: a room opens, a held Enter, a room closes under focus, a long list on a phone) and `rooms: @ offers the people the server lists for the room; hiding the city or taking off a tag leaves its room` (ROOM-24 for places). The first now opens the sheet before the line is sent, so the old code fails it every time, not now and then. On the old code both sheet tests failed 3 runs out of 3; with the first fix both passed 60 runs out of 60, in 4 loops at once with 4 more cores kept busy. Each part of the final fix was taken out in turn in a copy of the code, and each copy failed its own step: no repeat guard ("a held Enter sent join, leave, join, leave, join; want one join"), no focus fallback ("focus went to body"), no scroll ("the focused Leave is out of view"), no redraw on places ("never got the hidden city off the open sheet"), no redraw on hello ("never got the cleared count off the open sheet") |
| F84 | My card kept a refusal after a good photo. Pick a file that is not a photo, and the red box says why. Then pick a real photo: the preview showed it, but the box still said "only JPEG, PNG, GIF and WebP images are allowed", as if the photo was refused too. Nothing emptied the box when an upload worked. Now it empties as soon as a photo goes through (`clearFormError` in the photo picker of `openEditCard`, web/ui/me.js). | web/ui/me.js, tools/e2e/tests/07-card.mjs | 2 | fixed; the new step in `card: a member changes and removes the photo; a guest cannot add one` (CARD-8) failed before it, in two runs (`the refusal of the first file stayed after a photo went through: "only JPEG, PNG, GIF and WebP images are allowed"`), and passes after |
| F85 | A failure the app caught was shown in the server's own words, which are lower case with no full stop. A toast read "already opened. View-once photos and play-once voice notes open one time", and the same went for "image not found", "only JPEG, PNG, GIF and WebP images are allowed" and "too many uploads, try again in a few minutes". The rest of the app makes them a sentence first (`asSentence`). The raw places: a refused photo upload, a refused Blur by hand copy and the send sheet's preview (web/media/media.js), playing and sending a voice note (web/media/voice.js), opening a photo or a view-once photo, and drawing a photo (web/media/shots.js), and My card's photo and Save (web/ui/me.js). Two-step sign-in and the password forms got it right, each with its own copy of the code. Now two small helpers beside `showFormError` (web/ui/controls.js) do it in one place: `toastError(ex)` for a toast, and `showFormFailure(box, ex)` for a form's red box. Every place above uses them, so no copy is left in these files. | web/ui/controls.js, web/media/media.js, web/media/voice.js, web/media/shots.js, web/ui/me.js, tools/e2e/lib/drift.mjs, tools/e2e/tests/05-images.mjs, tools/e2e/tests/07-card.mjs | 1 | fixed; the old checks could not see it, as Playwright's `hasText` ignores case. The new `exactToastSeen`, and `formErrorSeen` with `exact`, compare every letter. They failed before it, in two runs: `the toast says "already opened. View-once photos and play-once voice notes open one time"; want "Already opened. View-once photos and play-once voice notes open one time."` (`images: a view-once photo opens once, then never again`, ONCE-4) and `the toast says "only JPEG, PNG, GIF and WebP images are allowed"; want "Only JPEG, PNG, GIF and WebP images are allowed."` (`images: Share, failed uploads and Cancel send nothing`, UPLOAD-3). Two checks come after an earlier failure in their test, so they were proved on a copy of the fixed code with only their own line put back: `the toast says "image not found"; want "Image not found."` (PHOTO-6) and `the error box says "only JPEG, PNG, GIF and WebP images are allowed"; want "Only JPEG, PNG, GIF and WebP images are allowed."` (CARD-9). All pass after |
| F86 | The send sheet promised a name on a moving GIF, which never gets one. The line under Open once ended "Screenshots can't be blocked on the web, so every copy carries their name." for every picture. But the server puts the viewer's name only on a still photo, never on a moving GIF (`serve` in internal/media/service.go). The viewer also said "Marked with your name" on every picture: on a moving GIF, and on your own photo, which the server sends as it is. So a sender could count on a mark that is not there. Now, once the upload says what the picture is (`animated`), a moving GIF's line ends "Screenshots can't be blocked on the web, and a moving GIF does not carry their name." (`onceHelpText`, web/core/words.js). A still photo keeps the old words. The upload decides, not the file type: a GIF of one frame comes back as a still photo, and is marked. The viewer says "Marked with your name" only on a still photo someone else sent. docs/private-images.md says the same now. | web/core/words.js, web/media/media.js, web/media/shots.js, docs/private-images.md, tools/e2e/tests/05-images.mjs | 2 | fixed; new steps in `images: a moving GIF carries no name and cannot be blurred; blur fails closed` (UPLOAD-13, ONCE-3) and `images: a photo in a close chat, the viewer, and Report photo` (PHOTO-3) failed before it, in two runs (`a moving GIF's Open once line says "View once: they can open it one time, for 10 seconds. Screenshots can't be blocked on the web, so every copy carries their name."` and `my own photo says it is marked with my name`). With only the viewer's part put back, the GIF test failed with `a moving GIF says it is marked with their name`. A still photo's line and its "Marked with your name" are checked too. All pass after |
| F87 | The Leave Drift sheet said "Your chats end for everyone. A guest card is gone for good." That was not true. Leave only signs out (`POST /auth/logout`). The card stays on the server until the janitor deletes it, `DATA_RETENTION` after the last visit (7 days by default, at least 1 hour). What is true is that a guest cannot come back to it: a guest has no password, Leave cancels the token, and this browser forgets it. Now the sheet says "Your chats end for everyone. A guest can't come back to this card, and Drift deletes it later." It names no time, as the page does not know `DATA_RETENTION`. What Leave does is not changed. | web/core/words.js, web/ui/me.js, tools/e2e/tests/07-card.mjs | 2 | fixed; the new step in `account: a guest saves the card and keeps the chat; Leave Drift asks once` (ACCOUNT-7) pins the words. It failed before it, in two runs (`Leave Drift says "Your chats end for everyone. A guest card is gone for good."`), and passes after |
| F88 | The photo send sheet and the voice note sheet showed a refusal in their small grey status line, not in the red box every other form uses (F81). A refused voice note read "too many uploads, try again in a few minutes" there, in the server's lower case, and "That was too short to send. Close and try again." looked like a line about progress. A refused Blur by hand copy was worse: it went to a toast, and a toast is drawn under an open sheet, so nobody could see it (checked on screen at 375 and 1280 px). Now both sheets have the red box (`showFormError`): blur that cannot run, a refused Blur by hand copy, a preview that cannot be drawn, a note that is too short, and a refused note. The status line keeps only what the sheet is doing ("Uploading...", "Sending...", "Listen back before you send."). The box empties when the next try starts or works. A refused upload still closes the sheet and says why in a toast, as before. Seen on screen at 375 and 1280 px, before and after: the refusal is now red, with the alert icon, just above the buttons. | web/media/media.js, web/media/voice.js, web/ui/controls.js, tools/e2e/tests/05-images.mjs, tools/e2e/tests/12-voice.mjs, tools/e2e/tests/14-share.mjs | 2 | fixed; new `formErrorSeen` steps failed before it, in two runs: `never saw dialog[open] .rec-sheet .error-text with "That was too short to send. Close and try again" (8000 ms)` (`voice: a note too short or refused says why in the sheet's red box`, VOICE-3) and `never saw dialog[open] .send-sheet .error-text with "Too many uploads, try again in a few minutes" (8000 ms)` (`pen: blur by hand paints blur exactly where drawn, and stores it as the copy`, UPLOAD-18). Two come after an earlier failure in their test, so they were proved on a copy of the fixed code with only their own part put back: the refused note (VOICE-4: `never saw dialog[open] .rec-sheet .error-text with "Too many uploads, try again in a few minutes"`) and blur that cannot run (UPLOAD-10: `never saw dialog[open] .send-sheet .error-text with "This browser can't blur photos. Send without blur, or try another browser"`). All pass after |
| F89 | An ended chat's row in the Chats list was too faint to read (review note 69). `.convo-item.gone` drew the whole row at 55% opacity. So its grey line ("amara left. This chat ends when either of you leaves.") came out rgb(79, 79, 79) on the black page, 2.55:1, and 2.43:1 when that chat was open; the red unread count was 2.42:1. WCAG AA needs 4.5:1 for text, and the row is still a button that opens the chat, so it is not exempt. Now only the face fades, to grey, as in the chat's header, and the name turns grey (`--muted`), so the row still looks ended. Every text in it is 4.5:1 or more: the name and the line 6.49:1 (5.91:1 when the chat is open), the unread count 6.16:1. Seen on screen at 375 and 1280 px, before and after. The new browser check `readable` works out the colour each text is drawn in, with every opacity and background above it, and needs 4.5:1 (`contrastRatio` is the WCAG formula). The Tonight mockups draw an ended row the same faded way (`.chat-row--ended` in docs/design/tonight/src/base.css); they are being redrawn, so that is left to them. | web/style.css, tools/e2e/lib/check.mjs, tools/e2e/tests/03-chats.mjs | 2 | fixed; the new `readable` steps in `chats: two knocks head the list; a knocker who leaves` and `chats: they leave, the chat ends and stays readable; they come back` (CHATS-10) failed before it, in two runs each (`"gil_... left. This chat ends when either of you leaves." is rgb(79, 79, 79) on rgb(0, 0, 0), 2.55:1; "1" is rgb(0, 0, 0) on rgb(140, 38, 32), 2.42:1` and `"ora_... left. ..." is rgb(79, 79, 79) on rgb(8, 8, 8), 2.43:1`), and pass after |
| F90 | A Mute could cut a longer mute short (review note 20). `Mute` in internal/moderation/service.go set the end to the given time from now, even when a longer mute was running. The spam guard mutes for 10 minutes, 1 hour or 24 hours, so "Mute 30 min" on a report about someone muted for 24 hours let them write again in 30 minutes. Now the later end wins (`MuteEnd` in internal/user/model.go): in the database, and on the socket (the hub's `Mute`, for a spam mute this process has not saved yet). The notice says when the mute really ends. Unmute is the way to end one early. | internal/user/model.go, internal/moderation/service.go, internal/chat/moderation.go | 2 | fixed; `TestMuteNeverShortensALongerMute` (internal/moderation) failed before it, in two runs (`muted until 2026-12-08 17:01:22.108585 +0530 IST m=+1800.099992418, want the running mute's end 2026-12-09 16:31:22 +0530 IST`), and so did `TestLiveMuteKeepsTheLaterEnd` (internal/chat) with only the hub's line taken out (`notice until = 1796729622, want the running end 1796814222`). `TestMuteEndKeepsTheLaterEnd` (internal/user) covers no mute, a longer one and a shorter one. All pass after |
| F91 | A kicked or banned person could still send for a moment (review note 21). A kick or ban stops what the server sends them, but the server ran their commands until the socket really closed, after the last frames were written. An app built to stop reading can hold that off for about 10 seconds (the write time limit), and post to the room and send private messages meanwhile. Now `handle` in internal/chat/client.go drops a closed client's commands. `closed` is now an `atomic.Bool`, set under the client's lock as before, so this check on every command takes no lock. | internal/chat/client.go, internal/chat/people.go | 2 | fixed; `TestKickedClientCommandsAreDropped` failed before it, in two runs (`a kicked client's line reached the room: "still talking after the kick"`), and passes after |
| F92 | A ban left the banned person's chats and letter offers in place (review note 22). A ban only disconnected the person, so their chats waited for them as after a dropped connection (`REJOIN_GRACE`, 10 minutes), and when they ended both sides got the usual 24 hours to write one letter. So a member banned for an hour for harassing someone could write to them once the ban ended. Now a ban, by a moderator or on arrival on a banned person's browser, ends the chats at once with no `letter_until`, and takes back every letter either side could still write after an earlier chat. The moderation `Live` interface has its own `Ban` for this (`chatsEndQuietly` in internal/chat/lifecycle.go). | internal/moderation/service.go, internal/chat/moderation.go, internal/chat/lifecycle.go | 2 | fixed; `TestBanEndsChatsWithNoLetter` failed before it, in two runs (`door_closed = map[letter_until:1.796814156e+09 reason:left type:door_closed with:1], want left with no letter`). With only the earlier offers kept, it failed in two runs when sid's letter to the banned person went out (`waiting for "error", skipped [... letter_sent]`). It passes after |
| F93 | Leave and a kick kept the person's chats waiting for 10 minutes (review note 23). The other side saw them "stepped away", and every message to them was refused with "they stepped away for a moment", though they were gone. Now Leave (`POST /auth/logout`) and a kick end the chats at once, with `door_closed` (`left`) and the usual letter offer between members. A new password must keep them, as that tab comes straight back, and it ended the session through the same hook as Leave. So the auth `Presence` interface now has `Leave` beside `SignOut`. Only the repeat-spam count is still kept for `REJOIN_GRACE`, so leaving does not wipe it. | internal/auth/service.go, internal/chat/staff_hooks.go, internal/chat/moderation.go, internal/chat/lifecycle.go, internal/chat/accounts.go | 2 | fixed; `TestLeaveAndKickEndChatsAtOnceWithALetter` failed before it, in two runs, on the old kick (`kick: waiting for "door_closed", skipped [presence leave]: i/o timeout`) and on the old logout (`logout` and `logout after a drop`, the same). `TestNewPasswordKeepsTheChats` checks a new password still keeps them. Both pass after |
| F94 | A browser that blocks site data got a blank page (review note 28). `readStore` and `writeStore` (web/core/store.js) read `localStorage` in a default parameter, which runs before their `try`. Where site data is blocked, even that read throws, so the first read as the page loads (the saved login, in web/core/state.js) threw and nothing was drawn. Now they read it inside the `try`, and the parameter no caller passed is gone. Drift works with nothing saved, and the person signs in on each visit. | web/core/store.js, tools/e2e/unit/store.test.mjs, tools/e2e/tests/01-entry.mjs | 2 | fixed; the unit test `a browser that blocks site data reads nothing and keeps nothing, and never throws` (tools/e2e/unit/store.test.mjs) failed before it, in two runs (`SecurityError: The operation is insecure.`), and so did the browser test `entry: a browser that blocks site data still lets a guest in` (ENTRY-40: `never saw form.make-card (8000 ms)`). Both pass after |
| F95 | A staff account whose two-step sign-in was not on yet still looked and counted as staff (review note 59). With `STAFF_TWO_STEP` on it had no staff powers (F56, F57), but kept what shields staff: the badge on its card, lines reports never hide, no ban on arrival on a banned person's browser, and only an admin could mute, kick or ban a moderator. So a stolen staff password alone gave a badge people trust, and reports could not stop it. Now such an account is like anyone else until it turns two-step on. Others see no badge (`shownUser` in internal/chat/client.go, from `staffReady`, worked out at connect); its own `Self` and the admin's staff list keep the real role. Moderation asks `auth.IsStaffReady` through a new `StaffCheck` dependency (`actingRole` in internal/moderation/service.go), for the rank check, hiding reported lines and the ban on arrival. The page takes its own role only from its `Self` now: it used to copy every field of its own card from a `presence` frame, role too, so the masked card took the Desk away from staff before two-step, and with it the page that asks them to turn it on (web/session/frames.js). | internal/chat/client.go, internal/chat/handler.go, internal/chat/lifecycle.go, internal/chat/private.go, internal/moderation/service.go, cmd/server/main.go, web/session/frames.js | 2 | fixed; the full browser run found the page part: `staff: two-step sign-in and the attack switches` (DESK-34) failed on the server fix alone, in two runs (`never saw .desk main .error-state with "two-step sign-in first" (8000 ms)`), and passes with the page fix, in two runs of every staff test. `TestStaffBadgeNeedsTwoStep` (internal/chat) failed before it, in two runs (`card flags 101 show the moderator badge before two-step is on`). `TestStaffWithoutTwoStepIsNotShielded` (internal/moderation) failed in two runs with each part taken out on its own: the rank check (`a moderator muting staff without two-step: you cannot moderate someone with an equal or higher role`), hiding reported lines (`reports must hide a line from staff without two-step`) and the ban on arrival (`staff without two-step on a banned browser: banned=false`). It also checks that staff with two-step on are still shielded. Both pass after |
| F96 | The server still took a "tomorrow" frame that no client sent (review note 68). The Tonight design cut "Pick this up tomorrow", and since 2026-12-06 the app neither sends nor reads it, but the server passed it on in an open chat, SPEC.md listed it, and karma kept `PromiseKept`, which nothing recorded. The owner chose to take it out for now. The command, its event, `PromiseKept`, their tests and SPEC.md's mentions are gone, and a `tomorrow` frame is refused as "unknown message type". A TODO in internal/karma/rules.go says what bringing it back needs: a chat that can make the promise, and a server that keeps it. Tests that sent it as a sample command now send `closer`. | internal/chat/protocol.go, internal/chat/private.go, internal/chat/hub.go, internal/karma/rules.go, SPEC.md, docs/requirements.md | 1 | fixed; the new case in `TestParseCommand` failed on the code before it, in two runs (`parseCommand({"type":"tomorrow","user_id":2}) = (chat.tomorrowCmd{user:0x2}, <nil>), want (<nil>, unknown message type)`), and passes after |
| F97 | A guest who came back after the 24-hour login was a new account, and the old account's chats, nicknames, blocked list and opened photos stayed in the browser until Leave: one more account each day, until the browser's storage (about 5 MB) was full and new chats were no longer kept, without a word (review note 29). Now the saved card keeps the account id, and when another account signs in after a guest, the page removes that guest's keys (`forgetEarlierGuest`, `isKeyOf`). Nobody can be that guest again: a guest has no password, and its login is gone from the browser. A member's keys stay, and so do those of a card saved by an older build, which has no id. The privacy page says so. | web/session/profile.js, web/session/session.js, web/core/keys.js, internal/site/legal.go, tools/e2e/unit/profile.test.mjs, tools/e2e/unit/keys.test.mjs, tools/e2e/tests/01-entry.mjs | 2 | fixed; the browser test `entry: a new card after a guest's login ran out leaves nothing of that guest here` (ENTRY-41) failed without the new step in `setSession`, in two runs (`the earlier guest's keys stayed: drift.blocked.12286, drift.chats.12286, drift.nicknames.12286`), and passes after. The unit tests in tools/e2e/unit/profile.test.mjs failed, in two runs each, on the code with no removal (`another account signing in after a guest removes that guest's keys, and nothing else`), on a loose id match that also took the keys of accounts 17 and 70, on removing a member's keys, and on a card saved without the id. `TestPrivacyNamesWhatTheBrowserKeeps` failed without the new privacy sentence. All pass after |
| F98 | A similar device (the same coarse traits) on a banned account's network banned each new account on arrival for as long as the first ban ran, which can be forever, though the ban it gave lasted at most 7 days. On campus Wi-Fi or in an office, every newcomer with that phone model was banned on arrival (review note 31 (a)). Now `banned_devices.network_until` says until when a similar device on that network counts: 7 days into the ban, or the ban's end if sooner (`NetworkMatchFor`, `networkMatchEnd` in internal/device). After that it is only listed on the desk. An automatic ban on a similar device starts no time of its own, so a chain of look-alikes cannot stretch it; a moderator's ban starts it again. Schema version 17 gives bans already running their 7 days from the upgrade. | internal/device, internal/database, internal/site/legal.go, SPEC.md | 3 | fixed; Go tests `TestASimilarDeviceMatchesOnlyInTheFirstWeek` (failed with no time limit in `Match`, in two runs: `after the first week a similar device at home matched "print", want nothing`), `TestNetworkTimeNeverOutlivesTheBanOrStretchesIt` (failed when the time was not cut at the ban's end: `a 2-hour ban's network time ends {2026-12-15 13:31:17 +0000 UTC true}, want with the ban`, and when an automatic ban got a time of its own: `an automatic ban on a similar device has network time to 2026-12-08 15:31:18 +0000 UTC, want none`), `TestUpgradeAddsNetworkWindow` (failed with no backfill: `a long ban's network window ends <nil>, want 7 days from the upgrade`) and `TestPrivacySaysASimilarDeviceBanIsShort` (failed on the old words). All pass after |
| F99 | A moderator's Unban of an account banned on arrival for a similar device was undone at its next connect: the first ban still ran, and the device still matched (review note 31 (b)). Now Unban writes the account to a new table, `devices_cleared`, in the same transaction that takes its devices off the list, and `Match` never matches a similar device for such an account. `AutoBan` now tells `Match` whose browser it is. The same browser still bans an unbanned account while the ban it matches runs (review note 76). | internal/device, internal/moderation, internal/database | 3 | fixed; Go tests `TestUnbanStopsASimilarDeviceMatch` (failed in two runs both when `Match` ignored the table and when Unban wrote nothing: `after the unban twin's similar device matched "print", want nothing`) and `TestAutoBanOnABannedBrowser` (failed when AutoBan named no account: `Match asked about [0], want the arriving account 1`). Both pass after |
| F100 | Once `DELETED_ACCOUNT_DAYS` is set, the final erase removed a banned account's row, and its ban with it: the ban is a column of the row, so the same email could sign up again at once, even after a permanent ban (review note 64). The owner decided on 2026-12-08: keep a keyed hash of the email until the ban ends, and ban the network for at most 7 days. Now the erase does both in its own transaction (`keepRunningBans` in internal/janitor, table `banned_emails`, schema version 17). Register and upgrade refuse that email with `403` "you are banned" (`checkEmailBan`; `HashEmail` gives one hash whatever the case or the spaces around it). A network ban already longer stays longer, and the janitor deletes the hash once the ban ends (`PurgeExpiredBans`). The privacy page says so next to `{keep_deleted}`. | internal/janitor, internal/auth, internal/moderation, internal/database, internal/site/legal.go, cmd/server, SPEC.md, docs/account-deletion.md | 3 | fixed; the janitor store test `TestEraseKeepsARunningBan` failed on the old erase, in two runs (`the short ban's email, until its end: kept=false until 0001-01-01 00:00:00 +0000 UTC`), and on variants: no cap on the network ban (`kept=true until 2027-12-08 13:31:28 +0000 UTC, want 2026-12-18`), a longer network ban cut short, and a purge that kept ended emails (`PurgeExpiredBans = 0, <nil>; want the one email whose ban ended`). `TestAnErasedBannedEmailCannotSignUpAgain` failed without the check in Register (`Register with the banned email: <nil>, want ErrBanned`) or in Upgrade (`Upgrade with the banned email: <nil>, want ErrBanned`), and `TestHashEmailIgnoresCaseAndSpaces` with a hash that minds case. `TestPrivacySaysWhatDeletingAnAccountDoes` failed without the new privacy item. All pass after |
| F101 | A guest could sign up with the name of a member who was offline, or who had deleted the account, wear the same face (faces come from the name) and talk to the people the member knew; signing in did not take the name back (review note 65). The owner decided on 2026-12-08: a member's name is theirs while the account exists. Now guest sign-up refuses it with `409` "that name belongs to a member" (`IsMemberName`, one lookup on the `member_key` index). Signing in, or saving a card, takes the name back from a guest still using it: their tokens are revoked, they leave at once (`Presence.Leave`), and their next request gets `401` "that name belongs to a member, pick another" (`ErrNameOwned`). The privacy page, SPEC.md and the docs say a deleted member's name stays taken from guests too. | internal/auth, internal/user, internal/site/legal.go, SPEC.md, docs | 3 | fixed; Go tests `TestGuestCannotTakeAnAwayMembersName` (failed on the old sign-up, in two runs: `a guest with an away member's name: <nil>, want ErrNameTaken`), `TestMemberSignInTakesTheirNameBack` (failed without the claim at sign-in, and when the guest was not sent away: `sent away [], want the guest 2`), `TestUpgradeTakesTheNameFromOtherGuests` (failed without the claim at upgrade: `sent away [], want the other guest 2`), `TestRegisteringAGuestNameEndsTheGuestSession` (failed without the new words: `want ErrNameOwned, got session ended, please join again`), `TestIsMemberName` (failed when a deleted member's name counted as free: `IsMemberName("asha") = false, <nil>; want true`) and `TestPrivacySaysWhatDeletingAnAccountDoes` (failed on the old words). All pass after |
| F102 | Turning two-step sign-in on (`POST /staff/two-step/on`) and an admin's two-step reset signed the staff member out with `Logout`, which since F93 ends chats at once as Leave does. So a moderator who turned two-step on, as the desk asks, lost every open chat, though they sign straight back in with a code. Before F93 those chats waited `REJOIN_GRACE`. Found by the review of the 2026-12-08 fixes. Now both sign out with `auth.Service.EndSessions`: the tokens are revoked and the socket closed, but the chats wait as after a drop; `Logout` alone ends them. | internal/auth/service.go, cmd/server/main.go, internal/twostep/handler.go, internal/admin/admin.go, SPEC.md, docs/chat-states.md | 2 | fixed; browser tests `staff: turning two-step on keeps the chats waiting` (SESSION-15) and `staff: an admin's two-step reset keeps the chats waiting` (SESSION-16) each failed, in two runs, with its route wired to `Logout` again (`never saw #toasts .toast with "mod_48443774 stepped away" (8000 ms)`), and pass now; Go test `TestEndSessionsLeavesTheChatsWaiting` (internal/auth) failed when `EndSessions` used Leave (`EndSessions: left [1], signed out []; want the chats waiting (SignOut only)`) |
| F103 | With `STAFF_TWO_STEP` on, the card in the `door` frame, the one that heads a private chat, still carried a staff account's real role before its two-step sign-in was on, so the page drew the staff badge in the chat header and the chats list: the badge F95 (review note 59) meant to withhold from a stolen staff password. Now the door frame shows `shownUser` on both sides, as the other cards do. | internal/chat/private.go | 2 | fixed; Go test `TestStaffBadgeNeedsTwoStep` (internal/chat) now also opens a chat each way and failed, in two runs, with either side's door card on the raw row (`door card role "moderator" to the person she knocked on, before two-step is on`; `... to the person who knocked on her ...`); it also checks the badge shows once two-step is on |
| F104 | Register and Save my card asked whether an email was banned (F100) before the sign-up limits, so anyone could ask about any number of emails and learn from `403` "you are banned" which ones belonged to a banned, erased account. Now both ask only after `allowNewMember`: each answer uses one of the network's three accounts a day (on IPv6 the network is the /64 since F117). No test ran the real `IsEmailBanned` either; now one does. | internal/auth/service.go, internal/auth/account.go, internal/moderation/repository_test.go, SPEC.md | 2 | fixed; Go test `TestTheEmailBanIsAnsweredOnlyWithinTheSignUpLimit` (internal/auth) failed, in two runs, with the old order in Register (`Register past the limit: you are banned, want ErrTooManyAccounts and no word on the email`) and in Upgrade (`Upgrade past the limit: you are banned, ...`); `TestIsEmailBannedOnlyWhileTheBanRuns` (internal/moderation) failed when the lookup ignored the ban's end (`IsEmailBanned(ended) = true, <nil>; want false`) |
| F105 | A Leave or a kick that came after the socket had already closed wiped the count of repeated lines, which F93 promised Leave keeps: the socket's close kept it for the rejoin grace, then the Leave ended that grace with everything in it. A page's Leave usually closes the socket first, and a script could choose that order on purpose, sign in again and repeat the line with no mute. Now ending the chats at once keeps a run of repeated lines held for the grace (`endChatsNowLocked`). | internal/chat/lifecycle.go, SPEC.md | 2 | fixed; Go test `TestRepeatRunSurvivesLeaveAndKick` (internal/chat) failed on the old code, in two runs, in the cases `logout after a drop` and `kick after a drop` (`waiting for "notice", skipped [history chat]`: the fourth line went out with no mute), and passes in all four cases now |
| F106 | An automatic ban on the same browser started 7 days of its own for a similar device on the network (F98), so a banned person who came back on the same browser, theirs or a look-alike's, opened the network again for strangers with the same phone: after the first ban's 7 days a stranger on that network was banned on arrival, against SPEC, the privacy page and requirements ("only in the first 7 days of the first ban"). Now a ban's terms are worked out in one place (`device.Terms`): a moderator's ban starts 7 days of its own (`ModeratorTerms`), and an automatic ban (`AutoTerms`) on the same browser keeps the network time of the ban it matched (`Match` now returns it), none if that had none; one on a similar device still starts none. | internal/device/device.go, internal/moderation/service.go, SPEC.md, docs/requirements.md | 2 | fixed; Go test `TestTheSameBrowserNeverStartsNetworkTimeAgain` (internal/device, the real store: troll banned, troll again on the same browser, a look-alike, the look-alike again on her own browser, then four days on) failed on the old rule, in two runs (`network time still running for [asha2 troll2] after the first ban's week`; `a stranger with the same phone at home matched "print"`), with time of its own only when the matched ban had none (`... for [asha2]`), and when `Match` left out the matched time (`troll2's network time {... false}, want troll's`). The review of these fixes found the moderation half untested (the fake device store dropped the network time); now `TestBansListTheirNetworkTime` (internal/moderation) checks the time each ban lists, and failed, in two runs each, when a moderator's ban listed none (`a 0s ban lists no network time`), when the same browser started 7 days of its own (`network time until <a week from now>, want <the matched ban's>`), and when a similar device got time of its own (`network time until ..., want <nil>`) |
| F107 | A ban left the live copy of the banned person's row as it was: not banned, with the old token version. `Resume` answers from that copy until the banned socket has closed, which a client that stops reading can stretch to seconds, so a second socket opened on the same token in that moment was let in and stayed online. Now `Hub.Ban` bans the live row too and moves its token version on, as `SetBan` did to the table (`banLocked`). | internal/chat/moderation.go | 2 | fixed; Go test `TestBanRetiresTheLiveRow` (internal/chat) failed on the old code, in two runs (`live row after the ban: banned until <nil>, token version 0; want banned, version 1`). A connection that passed `Resume` just before the ban is still review note 54 |
| F108 | A password check after sign-in (a new password) counted against a limit keyed by the email as stored, while sign-in keys it by the lower-case email (`HashEmail`). For any member whose email was stored with capitals, the two never met, so a guesser with a stolen session got a second set of tries. Now both use `HashEmail`. | internal/auth/account.go | 1 | fixed; Go test `TestPasswordTriesShareTheSignInLimit` (internal/auth) failed on the old key, in two runs (`a new password once sign-in is limited: <nil>, want ErrTooManyLogins`) |
| F109 | An admin's two-step reset signs the staff member out, and since F102 their chats wait for them. While they were away, the card that heads such a chat in the other person's `hello`, and the card a close chat reveals, came from the session that had proved two-step, so they still showed the staff badge with two-step now off, against SPEC ("in every card others get, the one that heads a private chat too"). Now ending a session on purpose (`signOutLocked`) clears its staff readiness, on the live connection or the one held for the waiting chats, and draws its card again; the next connect works it out again. | internal/chat/staff_hooks.go, internal/chat/client.go | 1 | fixed; Go test `TestTwoStepResetHidesTheBadgeOnWaitingChats` (internal/chat) failed with no change at sign-out, in two runs, for a staff member online at the reset and one already away (`the card that heads the waiting chat says "moderator", want user`), and, with the change on the live connection only, for the one already away |
| F110 | A tab still holding an earlier guest wrote that guest's chats back after a new sign-in in another tab removed them (F97). Every hide of the tab and every `pagehide` saved the chats of whoever the tab held, and the saved card then named the new account, so no later sign-in removed them: they stayed until Leave, as before note 29. Now a tab writes its kept chats only while the card saved in the browser is its own account's (`isSavedAccount` in web/session/profile.js, `saveArchive`), and a sign-in saves its card before it removes the earlier guest's keys. This also covers browsers without tab messages (`BroadcastChannel`, Safari before 15.4). | web/session/profile.js, web/room/convos.js, web/session/session.js | 2 | fixed; unit test `only the account the saved card names writes what the browser keeps` (tools/e2e/unit/profile.test.mjs) failed with `isSavedAccount` always true, in two runs; browser test `entry: without tab messages, a tab still holding an earlier guest writes nothing back` (SESSION-18) failed without the check in `saveArchive`, in two runs (`tab 1 wrote the first guest's keys back: drift.chats.13021`); both pass now |
| F111 | The page took its own role only from its `Self` (F95), so a role an admin took away from staff with two-step on no longer reached it until a reconnect: Me kept the control panel, room lines kept the remove button, cards kept Mute, Kick and Ban, and the @ list kept `@all`, which the server then sent as a plain line. The own `presence` `update` is the only word of a role change. Now the page takes the role from its own card unless the card may be the mask: with `staff_ready` the card is the truth; without it a card that says `user` may be staff whose two-step is not on yet, so the role from `Self` stays (`meFromCard` in web/core/cards.js). | web/core/cards.js, web/session/frames.js | 2 | fixed; unit tests in tools/e2e/unit/cards.test.mjs: with the old rule (my role always from `Self`) `a role taken away counts at once once two-step is on` and `a card that shows a staff role is never the mask` failed, and with the card's role always `before two-step a card that says user may be the mask, so my role stays` failed, each in two runs; browser test `staff: a role taken away counts on the page at once` (DESK-52, MENTION-23) failed with the old update of my own card, in two runs (`never got the control panel gone from Me (8000 ms; last false)`); all pass now |
| F112 | A new card or sign-in in one tab removed the keys of the guest saved before it (F97) while that guest could still be signed in in another tab, which was never told: a tab on the enter card ignores the other tabs. Use here in that tab then brought the guest back with no chats and an empty blocked list, so the person could not unblock someone the server still blocked. Now a sign-in tells the other tabs which account it is, last, once its login and card are saved, and a tab holding another account ends its session on any screen ("Another tab is now using a different account."): tabs share one login. | web/session/session.js, web/app.js, web/core/words.js | 2 | fixed; browser test `entry: a new card in another tab ends this tab's guest and keeps the new login` (SESSION-17) failed without the `signedIn` message handler, in two runs (`never saw form.make-card .error-text with "Another tab is now using a different account." (8000 ms)`), and passes now |
| F113 | A tab whose session ended removed the saved login even when it was not its own. A tab still holding an older account, refused on a reconnect or kicked, removed the login another account had saved in another tab since, and a guest has no password, so that guest could never come back after the next reload. Now `dropToken` removes the saved login only while it is this tab's; Leave is unchanged, since it removes every account key anyway. | web/session/session.js | 2 | fixed; browser tests SESSION-17 and SESSION-18 each failed with the old `dropToken`, in two runs: tab 2's reload `never got the server's hello (8000 ms; last false)`, as the login it had saved was gone; both pass now |
| F114 | A refused network (`403`: a VPN, a proxy, a banned network) dropped a guest's login for good, at boot and on a refused reconnect, though the login was still good: a guest has no password, so turning the VPN off brought only a new card, and since F97 a new card also removed the old guest's chats. Now only a refused login (`401`) drops it; a `403` shows the reason with Try again and keeps the login (`boot` in web/app.js, `keepLogin` in `endSession`, `resumeSession` in web/core/redraw.js). | web/app.js, web/core/socket.js, web/session/session.js, web/core/redraw.js | 2 | fixed; browser test `staff: a banned network keeps a guest's login, with Try again` (SESSION-19) failed with the old refused reconnect, and again with the old `boot`, each in two runs (`never saw form.make-card .error-state with "you are banned" (8000 ms)`: the login was dropped, with no Try again), and passes now |
| F115 | The privacy page said that when someone signs in after a guest, what the browser kept for that guest is removed. The faces that guest saw stay in the browser's cache (a year, `/avatar/v3/...`), which only Leave, deleting the account or clearing the site's data empty. Now the page says the faces are the exception, pointing to the cache item below. | internal/site/legal.go, internal/site/site_test.go | 1 | fixed; Go test `TestPrivacyNamesWhatTheBrowserKeeps` (internal/site) failed without the new sentence, in two runs (`Stored in your browser does not say "The faces that guest saw are the exception"`), and passes now |
| F116 | Try again on the enter card resumed the login the tab held, not the one saved in the browser. A tab that came up with Try again (the network failed at boot, or since F114 a refused network) kept the old guest's login in memory; if another tab made a new card meanwhile, which removed that guest's chats from the browser (F97), Try again brought the old guest back with no chats and an empty blocked list, and the two tabs then held two accounts. Now `boot` reads the saved login each time, as a reload does (`savedToken` in web/session/session.js); the tab no longer reads it once at load (web/core/state.js). | web/app.js, web/session/session.js, web/core/state.js | 2 | fixed; browser test `entry: Try again after a new card in another tab comes back as that card` (SESSION-20) failed when `boot` kept a login the tab already held, as before, in two runs (`tab 1 came back as tia_21940495, not as the account saved since`), and passes now |
| F117 | On IPv6 the sign-up limits counted each address, not the network (review note 79). A home line, or a cheap server, gets a whole /64 and can send from any address in it, so each address started with an empty limit: one /64 could make any number of accounts and guest cards, and ask about any number of emails (note 55, F104). The sign-in limit (20 tries per network in 10 minutes, SPEC.md) counted each address too, so one /64 could try passwords across any number of emails. Now all three limits count the /64 on IPv6 and the address on IPv4 (`limitNetwork` and `limitKey` in internal/auth/service.go), for guest cards, Create account, Save my card and sign-in; bans and the address kept with an account stay the whole address. | internal/auth/service.go, internal/auth/account.go | 2 | fixed; tests `TestSignUpLimitsCountAnIPv6Network`, `TestGuestCardsCountAnIPv6Network` and `TestSignInTriesCountAnIPv6Network` (internal/auth/service_test.go) and `TestLimitNetwork` (internal/auth/limits_test.go). With each address counted alone again, as before, they failed in two runs with `a 4th account from another address of the /64: <nil>, want ErrTooManyAccounts`, `a 31st card from the /64: <nil>, want ErrTooManySignups` and `a 21st try from the /64: invalid credentials, want ErrTooManyLogins`. Each also failed, in two runs, with one part of the fix taken away: new guest cards keyed by the address (`a 31st card from the /64: ...`), Save my card keyed by the address (`saving a card from the /64: <nil>, want ErrTooManyAccounts`), an IPv4 address written as IPv6 not unmapped (`limitNetwork("::ffff:203.0.113.9") = "::/64", want "203.0.113.9"`), and sign-in tries keyed by the address (`a 21st try from the /64: invalid credentials, want ErrTooManyLogins`). All pass now |
| F118 | A tap on the note "X mentioned you" opened a private chat, not the room (reported by the owner). Notes let every tap through to the page under them (`#toasts` has `pointer-events: none`); only a note's own button took taps, and the mention note had none. On a phone the note sits over the first chat row, so a tap opened that chat; elsewhere the same tap could press Get closer, a choice of who can knock, a staff Remove, or a desk button. Now a note takes its own taps: the mention note opens the Lounge at the line that mentioned you, in its room (`showMention` in web/room/rooms.js, `showLine` in web/room/feed.js), and a note without a button closes. A note with Undo still lets taps through but for its button, so a stray tap never undoes. | web/core/dom.js, web/style.css, web/session/frames.js, web/room/rooms.js, web/room/feed.js | 2 | fixed; browser tests `phone: a tap on a mention note opens the Lounge at that line, never the chat under it` (MENTION-24, PHONE-15) and `rooms: a click on a mention note puts its room and line on screen` (MENTION-25). On the old code, in two runs, the phone test failed with `the tap on the note opening the chat under it happened, but it should not` (the owner's report) and the rooms test with `never saw #room-head with "#comets ..." (8000 ms)`. Each also failed, in two runs, with one part of the fix taken away: the mention note with no way to its line (`never got the Lounge on screen after the tap`), `showMention` without the room switch (`never saw #room-head ...`), `showLine` without the ring (`never saw #feed .line.jumped ...`), and no note for a line no longer kept (`never saw #toasts .toast with "That message is no longer here."`). With a note that has a button taking taps on its words too, `phone: tabs, badges, knocking and the toast` failed (`page.click: Timeout 8000ms exceeded.`): the knock note would hide the first chat row for 8.4 s. All pass now |
| F119 | After Leave Drift the enter card came back empty, so a returning person typed their name, age and gender again (asked for by the owner). Now the browser keeps the name, age, gender and tags last used (`LAST_CARD_KEY`, kept by Leave like the sound settings) and the card is filled from them; never the email. A `?name=` link still starts a new card. The privacy page says anyone using the browser next sees them. | web/core/keys.js, web/session/profile.js, internal/site/legal.go, tools/e2e/tests/01-entry.mjs | 2 | fixed; the new step in `entry: a guest saves the card, leaves, and signs in` (ENTRY-42) failed in two runs with the card not kept (`Leave kept drift.device, drift.sendPrefs, drift.sounds`) and with the card not read back (`after Leave the card held ["Kit_16",""], not mara_... with an age`), and passes now; `TestPrivacyNamesWhatTheBrowserKeeps` pins the privacy sentence |
| F120 | Zooming the page (Ctrl+ or Ctrl-) changed the device print in Chrome and Firefox, since the pixel ratio was one of its traits, so a banned person who zoomed looked like another device (docs/research/fingerprinting.md). Now the pixel ratio is left out. Drift has not launched, so no ban kept from before loses its match in practice. | web/core/device.js, tools/e2e/tests/02-room.mjs | 2 | fixed; the new step in `device: the socket carries the device signals; the id stays across a reload` (DESK-53) failed with the pixel ratio back in the traits, in two runs (`a zoomed page sent another print`), and passes now |
| F121 | The device id lived only in local storage, so clearing that one store made a banned person's browser look new (docs/research/fingerprinting.md, item 2; asked for by the owner). Now it is kept in local storage, IndexedDB and a first-party cookie (400 days, SameSite=Strict), and put back wherever it went missing. Clearing all site data or a private window still gives a new one. The privacy page says so. | web/core/device.js, internal/site/legal.go, tools/e2e/tests/02-room.mjs | 2 | fixed; the new step in `device: the socket carries the device signals; the id stays across a reload` (DESK-54) failed with the id read from local storage alone, in two runs (`never got the same id after clearing local storage and the cookie`), and passes now; `TestPrivacyNamesWhatTheBrowserKeeps` pins the privacy sentence |
| F122 | The device print was one hash over every trait, so one changed setting (a new monitor, another time zone on a trip) hid a similar device completely (docs/research/fingerprinting.md, item 1; asked for by the owner). Now the browser also sends the traits in three parts (screen, locale, hardware), each hashed alone, stored as kinds of their own (schema 18 rebuilds `devices` and `banned_devices` to allow them). A pair sharing two of the three parts with a banned account is listed for a moderator as "Partly similar device"; one part alone is shared by a whole city or phone model, so it lists nothing, and parts never ban. | web/core/device.js, internal/device/device.go, internal/database/schema.sql, internal/database/sqlite.go, internal/chat/handler.go, cmd/server/main.go, web/desk/desk.js, internal/site/legal.go | 2 | fixed; `TestTwoPrintPartsListASuspectOneDoesNot` failed in two runs with parts never counted (`suspects "", missing two matching parts`) and with any one part listing (`suspects "newscreen:troll:parts sametown:troll:parts": one matching part listed`); `TestUpgradeTakesPrintParts` checks a database from before keeps its rows; the browser tests failed in two runs with the old desk words (`never saw :scope with "cousin · Partly similar device to banned troll"`, DESK-55) and with no parts sent (`the print's parts (DESK-56): undefined`). All pass now |
| F123 | Someone banned could come straight back from the same home line with a new card and reach new people at once (docs/research/fingerprinting.md, item 3; asked for by the owner). Now a new account keeps a keyed hash of its network (the address on IPv4, the /64 on IPv6), a ban watches that network for 7 days (`watched_networks`, schema 19), and while it is watched the sign-up proof of work from there is 4 bits harder and a new account made there cannot knock or send photos for 30 minutes. The janitor forgets ended watches. The privacy page says so. | internal/auth/service.go, internal/moderation/watch.go, internal/moderation/service.go, internal/chat/hub.go, internal/chat/private.go, internal/chat/safety.go, internal/user, internal/database, internal/janitor/janitor.go, internal/site/legal.go, cmd/server/main.go | 2 | fixed; each new test failed in two runs with its part taken away: no extra bits (`challenge from 2001:db8:1:2::77: 8 bits (<nil>), want 12`), no network kept (`a new card does not keep the network it was made on`), a ban that watches nothing (`a ban did not watch its network`), no wait on knocks (`waiting for "error", skipped [history dm]`) and none on photos (`waiting for "error", skipped [dm]`). `TestPrivacyNamesTheNetworkWatch` pins the privacy sentence. All pass now |
| F124 | The print's parts held only the print's own traits (docs/research/fingerprinting.md, item 5; asked for by the owner). Now each part also holds cheap, stable traits the print never had: the screen space the taskbar or dock leaves (screen), the calendar and number system (locale), and how the engine rounds a few maths results (hardware). They go into the parts only, so the print and its matches stay as they were. No canvas, audio, font or WebGL drawing, which the research advises against. The privacy page says so. | web/core/device.js, internal/site/legal.go | 2 | fixed; the new step in `device: the socket carries the device signals; the id stays across a reload` (DESK-57) failed in two runs with the extras left out of the parts (`the taskbar did not change the screen part alone`) and with them in the print too (`the taskbar changed the print`); `TestPrivacyNamesTheNetworkWatch` pins the privacy words. All pass now |
| F125 | A same-browser copy of a ban kept the end it was copied with: a moderator's later, shorter ban of the first account, or an Unban, never reached it, so that browser, the first account's owner too, was banned again until the copy ended (review note 78; the owner decided the moderator decides). Now a copy keeps `source_user_id` (schema 20); a moderator's ban of that account gives the copies its end, and an Unban drops them. | internal/device/device.go, internal/database/schema.sql, internal/database/sqlite.go | 2 | fixed; `TestASameBrowserCopyFollowsTheModerator` failed in two runs with the moderator's ban not reaching the copies (`after the moderator's shorter ban the browser still matches alt's ban until 2027-01-08 ...`) and with the Unban leaving them (`after the moderator's unban the browser still matches alt's ban ...`), and passes now |
| F126 | Notes had smaller tap problems (review note 80): (a) a tap on the words of a note with a button (See, Undo) fell through to the page under it, such as the first chat row; (b) the stepped away, get closer, screenshot and letter notes led nowhere; (c) a note under an open sheet sat under its backdrop, so a tap on it closed the sheet and any unsaved edit; (d) notes outlived Leave Drift; (e) another room on screen left the jump button with an old count. Now a note with a button takes its taps and has a close button, the four notes open their chat or the letters, notes live inside an open sheet, Leave clears them, and the jump button goes. | web/core/dom.js, web/ui/controls.js, web/session/frames.js, web/session/session.js, web/room/rooms.js, web/style.css | 2 | fixed; the two new tests (PHONE-16, PHONE-17, LADDER-11, SESSION-21, FEED-10) failed in two runs with each part taken away: (a) `the tap on the words of a note with a button opening the chat under it happened` and, with no close button, `locator.tap: Timeout`; (b) `never saw .convo[...] .closer-bar with "... wants to get closer."`; (c) `the note is under the sheet`; (d) `#toasts .toast with "A note from the session." still showing`; (e) `#feed-jump still showing`; and pass now. Two older tests changed with the design: the phone tabs test closes the knock note before tapping the chat row under it, and BLOCK-13 now checks that the old Undo note is gone after Leave instead of tapping it |
| F127 | Smaller page faults (review notes 70 to 74): a removed line still counted as "1 new" on the Rooms sheet; a Leave or Join the server refused left the page and the server disagreeing; socket refusals showed the server's words in lower case with no full stop; a photo that could not be fetched said "Failed to fetch"; a GIF the server turned into a still photo still said "GIFs can't be blurred". | web/room/rooms.js, web/session/frames.js, web/media/private-image.js, web/media/media.js, web/core/api.js, web/core/words.js, web/ui/controls.js | 2 | fixed; each part's test step failed in two runs with that part taken away (`.room-new still showing`; `never saw button.btn with "Leave"` after a refused Leave and `... "Join"` after a refused Join; `the toast says "rooms are text only; send photos in a private chat"`; `never saw #toasts .toast with "Could not reach Drift..."`; `... small with "can't be blurred" still showing` for a one-frame GIF), and passes now (ROOM-25, ROOM-26) |
| F128 | The F127 fix for refused room steps took any RATE_LIMITED or NOT_FOUND error as the answer to a waiting Leave or Join, such as a refused message sent in those seconds, so it undid a step the server had made: a joined room that got no lines, or a joined room dropped (found by the review of the 2026-12-09 changes). A refused join or leave now carries `command` and `room_id`, and the page waits for that frame only. | internal/chat/protocol.go, internal/chat/client.go, web/room/rooms.js | 2 | fixed; `TestErrorFrameNamesARefusedRoomStep` failed in two runs with the names left off (`errorFrame for chat.joinCmd = {..."code":"RATE_LIMITED"}, want {..."command":"join","room_id":7}`), and the ROOM-26 browser step failed in two runs with the old check (`another refusal undid the Leave happened, but it should not`); both pass now |
| F129 | The owner asked for the strongest free fingerprinting, with automatic bans. New: the render print, a hash of a hidden canvas drawing, the WebGL graphics chip and limits, an offline audio render and the installed fonts, sent as a fourth value in `parts` (schema 21 lets `render` rows in). It bans on arrival only with two of the three print parts, from any network, at most 7 days, listed for a moderator and never again after an unban; alone it is a hint ("Draws like the device of"). A page's first socket waits up to 1.5 s for it. The privacy page names it. | web/core/device.js, web/core/socket.js, web/desk/desk.js, internal/device/device.go, internal/moderation/service.go, internal/database, internal/site/legal.go | 2 | built; each part failed in two runs when taken away: the render ban (`want a render match on troll`), two parts required (`the render print with one part banned`), the hint (`missing the render print alone as a hint`), the unban (`a render match banned an account a moderator unbanned`), parsing (`good parts with a render print: map[]`), the browser value (DESK-58 `the print's parts and the render print`), the first socket's wait (`the first socket went without the render print`), the desk words (DESK-59), the privacy page (`does not say "hidden picture"`) and upgrade 20 (`CHECK constraint failed`); all pass now |
| F130 | The owner asked for stricter rate limits (2026-12-10, "Strict"). Messages 12 a minute and 3 in 5 seconds, knocks 3 per 10 minutes, new cards 5 per network per 10 minutes, sign-in 6 tries per network and 3 per email, uploads 6 and reports 4 per 10 minutes. With limits this tight, a member who signs in and out a few times would be locked out by right passwords, so a right password now gives its try back (`Limiter.Refund`, used in Login and Change password): only guesses use the limits up. | internal/config/config.go, internal/auth/service.go, internal/auth/account.go, internal/ratelimit/limiter.go, internal/media/service.go, internal/moderation/service.go | 2 | fixed; test `TestRightPasswordsUseNoTries` (internal/auth/service_test.go). With the give-back taken out it failed in two runs with `sign-in 4 with the right password: too many sign-in attempts`; it passes now. The older limit tests now count to `auth.SignupsPerWindow`, `LoginsPerNetwork` and `LoginsPerEmail`, and the chat test guests each get their own address. |
| F131 | The owner asked to remove the face versions nobody uses (2026-12-10). The page draws only V3 faces, so V1 pixel animals, V2 society marks, `/avatar/rules`, `/avatar/parts`, the `AVATAR_STYLE` setting and their seed helpers were removed from main (the drift-pixel branch keeps them). Old links now answer 404. | internal/avatar, internal/config/config.go, cmd/server/main.go | 3 | done; `TestFaceEndpoint`, `TestFacesMatchPrototype` and `FuzzFaceURL` still pass, so V3 faces are unchanged. |
| F132 | Two bugs found while making the limits strict. (1) A right password gave its sign-in try back before the staff code was checked, so wrong staff codes cost nothing and a code could be guessed without limit; now the try comes back only when the code passes or no code was sent yet. (2) Every e2e browser is the same headless Chrome, so all shared one render print (F129): after the first ban test, every later person was banned automatically and the staff tests failed with no hello. Each e2e person now draws with their own tag (tools/e2e/lib/browser.mjs). | internal/auth/service.go, tools/e2e/lib/browser.mjs | 1 | fixed; test `TestWrongStaffCodesAreLimited` (internal/auth/twostep_test.go) failed in two runs with the try given back early (`after 3 wrong codes: <nil>, want ErrTooManyLogins`) and passes now; the staff e2e tests pass with no automatic bans in the server log. |
| F133 | The GIF picker was lost in the Tonight redesign: the server could search and import GIFs but the page had no way in. Option A of docs/design/tonight/gifs.html, chosen by the owner (2026-12-10): GIF is the third choice in a close chat's Share sheet. | web/media/gifs.js, web/media/media.js | 2 | done; e2e `images: GIFs from the Share sheet` (UPLOAD-19 to UPLOAD-22). |
| F134 | The owner asked for all four follow-ups to GIFs (2026-12-10). (1) A GIF from the GIF library is keyed as library art (`8` prefix, mediapath) and plays openly in chat; a GIF from someone's own gallery stays a held private photo. (2) GIF imports have their own limit, 30 per 10 minutes, apart from the 6 photo uploads. (3) Tenor, shut down on 2026-06-30, is removed. (4) hello's `rate_limit` names the minute limit, the page warns at 3 or fewer messages left and keeps a line it cannot send with "you can send again in N seconds", and a RATE_LIMITED refusal carries `retry_in`. | internal/mediapath, internal/media, internal/gifs, internal/chat, web/room/sendguard.js, web/room/sendpace.js, web/media/shots.js | 2 | done; tests `TestOnlyLibraryGIFsAreLibraryArt` (failed in two runs with the library key taken out: `a library GIF: library false`), `TestGIFsHaveTheirOwnLimit`, `TestImageViewFlagsLibraryGIFs`, `TestRateLimitedSaysHowLongToWait`, unit `sendpace.test.mjs`, e2e `room: too fast says when you can send again` (COMPOSER-15). |
| F135 | On phones the GIF picker's tiles overlapped: the grid had to fit the sheet's height, so its rows were squeezed to about 116 px while each tile, sized by its GIF's shape, stayed taller. Tiles are now squares in wrapping rows that scroll, each GIF cropped to fit. | web/style.css, web/media/gifs.js | 2 | fixed; seen in a 375 px screenshot before (tiles 167 px tall in 116 px rows) and after (clean rows of two). |
| F136 | Voice calls (test build, owner's choice 2026-12-10): peer to peer between close people, off unless CALLS=on, so each side sees the other's IP only in the test. A relay (TURN, CALL_ICE_SERVERS) must be set before real users; the server logs each call's result so the share that connects directly is known first. | internal/chat/voicecall.go, web/room/call.js | 2 | done; e2e `call: two close people talk` (CALL-1 to CALL-5, CALL-8), Go TestCallsPassOnlyBetweenClosePeople, unit callflow.test.mjs. |
| F137 | Review of F136: hanging up while the microphone prompt was open (or while the offer was being made) left the microphone on until the tab closed; the stream arrived after the call had ended and nothing stopped it. Every await in call.js now checks the call is still the same one, and lets the microphone go if not. | web/room/call.js | 2 | fixed; e2e `call: hanging up during the microphone prompt lets the microphone go` failed twice on the old code, passes twice now. |
| F138 | Review of F136: two close people tapping the phone at the same moment each saw the other's ring as a busy line, so both read "could not take the call" and no call connected. The lower id now keeps calling and the other page takes the ring (keepsMyCall); a second ring from the same person also replaces a call their reloaded page lost. | web/room/call.js, web/room/callflow.js | 2 | fixed; e2e `call: both ring at once and still talk` failed twice on the old code, passes twice now; unit callflow.test.mjs. |
| F139 | Review of F136: a TURN relay could never work, as there was no way to give its sign-in; and CALL_ICE_SERVERS was checked even with calls off, so a leftover could stop the server. hello's `call_ice` now carries `{urls, username?, credential?}` from CALL_TURN_USERNAME and CALL_TURN_CREDENTIAL, and the check runs only with CALLS=on. | internal/config/config.go, cmd/server/main.go, internal/chat/voicecall.go | 2 | fixed; Go TestHelloListsICEServersOnlyWhenCallsAreOn. |
| F140 | Review of F136, smaller ones: a callee's ring timeout sent 'decline' (now 'end', so the caller reads "did not answer"); someone leaving after answering read as "did not answer" (endNote now leaves no line once answered); no timeout while connecting (CONNECT_MS, 20 s) or after a drop (DROP_MS, 10 s); a bad answer left the screen stuck; one clock interval per bar leaked (now one per page); Enter declined an incoming call (Answer now has focus); focus was lost when the screen closed; the screen did not keep Tab inside or close on Escape; the bar was a live region read out every second; Mute redrew the chat and lost focus; iPhone Safari needs play() in the Answer tap and playsinline. | web/room/call.js, web/room/callflow.js | 2 | fixed; unit callflow.test.mjs (endNote), e2e mute keeps focus. |
| F141 | The hang-up and cancel circles were white on the live site: v2.css turns --danger white for its black-and-white look, which drew a white icon on a white circle. They use --error (red) now. | web/style.css | 2 | fixed; e2e `call: two close people talk` checks the colour; failed twice on the old page, passes now. |
| F142 | A call that could not connect told only the caller (a toast); the other side's call just vanished. failCall now sends 'failed', and both chats show "The call could not connect". | web/room/call.js | 2 | fixed; e2e `call: a call that cannot connect says so on both sides` failed twice on the old page, passes now. |
| F143 | Read receipts (owner's choice 2026-12-11, design receipts.html): one "Seen" line in close chats only, never on a knock; on by default, a switch on My card turns them off both ways. The server passes `seen` only when allowed and drops the rest silently. | internal/chat/receipts.go, web/room/receipts.js, internal/database (upgrade 21) | 2 | done; Go TestSeenPassesOnlyBetweenClosePeople and TestReceiptsOffStopBothWays (both failed without the rule), e2e `receipts:` and `browsers: webkit and firefox read receipts` (RECEIPT-1 to 3). Lines already on screen now go when the switch is turned off (found by the e2e). |
| F144 | The owner's first call from iPhone Safari to Firefox always failed, later ones worked. Browsers on one Wi-Fi share their address under a new .local name, and the first look-up of a new name often fails. A call that does not connect now gets one automatic ICE restart (`retry`, `restart`, `reanswer`) before it fails. | web/room/call.js, internal/chat/voicecall.go | 2 | fixed; e2e `call: a first try that fails connects on the automatic retry` (first-round candidates dropped) failed twice without the restart, passes twice. |
| F145 | Firefox throws when it is given a STUN or TURN address on a port it blocks, and the call then vanished with no word to either side. Starting a call now catches it, tells this side, and declines the ring. Found by the new cross-browser tests. | web/room/call.js | 2 | fixed; e2e `browsers:` WebKit, Firefox and Chromium call each other twice each, all pass. |
| F146 | The GIF picker loaded GIPHY's GIF previews: a page of 24 tiles was about 24 MB. It now loads the WebP copy of the same animation, 71% smaller (12 trending tiles: 12 MB as GIF, 3.6 MB as WebP, measured 2026-12-11). | internal/gifs/gifs.go, web/media/gifs.js | 2 | done; Go TestPreviewPrefersWebP. |
| F147 | A Voice calls switch on My card (owner's ask 2026-12-11), on by default: off hides the phone and the server refuses any ring to or from that person ("They do not take calls"). The refusal names the call (`command: call`, `to`), so the caller's ringing screen closes at once instead of ringing 30 seconds. | internal/chat/voicecall.go, internal/user, web/ui/me.js, web/room/call.js | 2 | done; Go TestCallsOffRefusesRings, e2e `call: the Voice calls switch hides the phone and refuses rings` (CALL-11). |
| F148 | Calls said "slow down" (owner, 2026-12-11): call steps spent the shared command limit (20 per 10 s), and one phone setup is a ring and 15-25 ICE candidates in a second, so the rest were refused and the call could not connect. Call steps now have their own limit (120 per 10 s) and rings a small one (6 a minute). | internal/chat/hub.go, internal/chat/voicecall.go | 2 | fixed; Go TestCallSetupBurstIsNotRateLimited failed twice before (19 of 31 steps arrived), passes twice; TestRingsAreLimited. |
| F149 | "X stepped away" popped up on whatever screen you were on (owner saw it on Tonight) whenever the other side's phone locked. The toast is gone: the chat header and the Chats list now say "Away, chat stays open" quietly, and a green dot on the avatar shows who is online now (owner's ask). Leave and block shows the same quiet Away, so a block still cannot be told apart. | web/session/frames.js, web/room/thread.js, web/room/chats.js | 2 | fixed; e2e `closeness: a dropped connection shows Away quietly, and the online dot` (AWAY-1); the two Leave-and-block tests now check the quiet line. |
| F150 | Notes (toasts) dropped over the page content, in the middle of the screen, and many were long. They now show in the top bar, in the free space between the brand and Me (owner's ask 2026-12-11), one at a time, on every screen; in the middle of the bar; on a phone my name hides while a note shows, so Me is never covered. Notes are white on the dark page, an error has a ! mark (no colour), and they open like a phone's island. Their words are shorter ("Reported. Thanks.", "Letter from X", "X blocked. Chat gone."). | web/style.css, web/core/dom.js, web/core/words.js | 2 | done; the whole e2e suite reads the notes by their new words; e2e `notes:` (NOTE-1) holds the worst cases at four widths. |
| F151 | Two new public pages, /omegle-alternative and /text-chat (docs/go-to-market.md, section 3), and the /random-chat title now says "Random text chat". Each claim was checked against SPEC.md: Omegle closed on 8 November 2023, no other site is named, rooms are text only, a knock is one text message, photos only after both get closer. The footer of every public page links to them and to /faces. | internal/site/pages.go, internal/site/page.tmpl | 2 | done; Go: `TestEveryPageRenders` renders both. |
| F152 | Nothing checked what the sitemap lists, or that each listed page has what a search result needs. Now tested: the sitemap lists only /, the landing and legal pages and /faces; each landing page has its own date; every listed page has one h1, a canonical link from `PUBLIC_URL`, and its own title (up to 60 characters) and description (120 to 160). The /privacy description was 107 characters and is now 131. | internal/site/public_test.go, internal/site/legal.go | 2 | done for all but /faces; Go: `TestSitemapListsOnlyThePublicPages`, `TestSitemapDatesAreRealDays`, `TestEverySitemapPageHasItsOwnSearchSnippet`. Open: /faces (web/faces.html) has no canonical link and an 87-character description; the test lists both as known gaps and fails when one closes, so the list gets emptied. |
| F153 | Search engine crawlers and link-preview bots come from hosting providers, which `BLOCK_ANONYMIZERS` refuses. No test showed the public pages stay open to them. Now tested: with a block that refuses every address, sign-up answers 403, and every sitemap page, robots.txt and sitemap.xml answer 200. | internal/site/public_test.go | 2 | done; Go: `TestPublicPagesAreServedToBlockedNetworks`. It builds the routes the way cmd/server/main.go does; it does not start the real server. |
| F154 | A review of the new public words found claims that were not always true, and tests that checked too little. Fixed: the home page said "People in your city tonight", "Only people you let in can knock" and "Photos open once, then they are gone"; it now says "Meet people tonight. You choose who can knock.", "A private chat opens only when you answer the knock." and "Photos only when you both agree.", and its footer says "Drift is for adults 18 and over." /omegle-alternative and /text-chat said people see only a name and a face; they now name the card (name, age, who you are, a few words) and the city. /text-chat no longer retells /chat-with-strangers and /talk-to-strangers. "Do I need an account?" and "Is there video chat?" have one answer on every page. The home footer links to /text-chat and calls /faces "See your face", as every other page does. | internal/site/pages.go, web/core/words.js, web/index.html, internal/site/public_test.go, tools/e2e/unit/homepage.test.mjs | 2 | done; Go: `TestLandingPagesDoNotRepeatEachOther`, `TestSameQuestionHasTheSameAnswerOnEveryPage`, `TestSitemapDatesAreRealDays` (now refuses days that do not exist and days in the future), `TestUpdatedProblemRefusesWrongDays`; unit: homepage.test.mjs (same tags, classes and brand in index.html and enter.js, a style for each class, the adult line, a link to every landing page). Open: cmd/server/main.go does not pass `PUBLIC_URL` to the home page yet, so the live home page has no canonical link; web/app.js shows the enter screen words to a signed-in person while `/me` loads. |
| F155 | Three home-page lines said more than Drift does (review, owner's choice 2026-12-11): "People in your city tonight" (not true with no city room), "Only people you let in can knock" (you choose whether to answer), "Photos open once, then they are gone" (only view-once photos). Now "Meet people tonight. You choose who can knock.", "A private chat opens only when you answer the knock.", "Photos only when you both agree." The home page is also wired to PUBLIC_URL for its canonical link, and someone signed in no longer sees the enter text flash. | web/core/words.js, web/index.html, cmd/server/main.go, web/app.js | 2 | done; unit `homepage.test.mjs` keeps the HTML and the app's words the same; Go `internal/static/home_test.go`. |
| F156 | Every join made the goroutine path's send queue (6,144 bytes and a wake-up channel) and, on the shared sender's path, dropped it at once: 6.7 KB of the 8.5 KB a join allocated. Found while checking size constants against Go's memory sizes (docs/perf/size-constants-2026-12-12.md). The queue is now made only for a socket that stays on the goroutine path. | internal/chat/client.go, fanout.go, handler.go | 1 | done; Go `TestNewClientMakesNoQueueOfItsOwn` (failed before); `BenchmarkNewClient` 8,532 B and 26 allocs -> 1,776 B and 23 allocs, 2,166 -> 1,630 ns. |
| F157 | A room message made 21 allocations, 16 of them from writing its frame through `json.Marshal` (reflection, and a boxed value for each field). Found by an allocation profile of `BenchmarkRoomMessage` (docs/perf/os-concepts-2026-12-12.md). The frame is now written by hand into one buffer, with the same bytes. | internal/chat/protocol.go | 1 | done; Go `TestRoomLineFrameMatchesMarshal` (every awkward string, against the old encoder), `FuzzAppendJSONString` (293,041 cases in 20 s, none differ; it caught that Go writes a bad byte as U+FFFD itself, not as an escape), `TestRoomLineFrameAllocatesOnce`; `BenchmarkRoomMessage` 21 allocs and 1,529 B -> 6 allocs and 1,393 B. |
| F158 | With more than 32,766 people online, letters stopped arriving for everyone, and guests and deleted accounts were no longer cleared: both queries list everyone online, one `?` each, and SQLite refuses a statement with more than 32,766 variables (`deliver letters err="too many SQL variables"`, once a minute). Found in the server log of the 2-core load trials on 2026-12-12; nothing had run with that many people and looked at the log before. Fixed in `database.In`: a list longer than 1,000 is sent as one JSON array that SQLite reads as rows, so every caller is covered. | 3 | `TestInTakesAListOfAnyLength` (ids and names, 1 to 40,000, `IN` and `NOT IN`), `TestDueWithACrowdOnline`. Both failed before the fix with "too many SQL variables". |
| F159 | Another site's page could make its visitors' browsers write to Drift (sign up as a guest, send a report, try a login) from the visitor's own address: nothing looked at where a write came from. And three browser protections were missing: other sites could embed Drift's files, a page that opened Drift kept a handle on its window, and no device feature was turned off. Asked by the owner on 2026-12-12, with a limit of 100 ns added to a request. Fixed in `httpx`: `RefuseCrossSiteWrites` (403 for a cross-site write) and three headers in `SecurityHeaders`. No CORS header is sent, on purpose: one origin, so no other site may read. | 2 | `TestRefuseCrossSiteWrites` (12 cases; the 4 refusals returned 204 before the fix), `TestSecurityHeadersOnEveryResponse` (failed before on the three headers), `TestPageOnlyHeaders`. Cost by `BenchmarkSecuredRequest` (M1, one core): the old headers took 93 ns a request; now a file takes 113 ns (+20), a page 129 ns (+36), a write 148 ns (+55), none with an allocation. |
| F160 | The hang-up button in the call bar turned black under the pointer: the faint hover wash for every icon button won over its fill, leaving a black icon on a black button. The muted microphone button, filled white, went dark the same way. The same day the owner asked for the hang-up button in black and white, not red | `web/style.css` makes hanging up a white button with a black icon (an outline beside Answer, so the two never look alike); `web/v2.css` keeps the fills on hover | `call: two close people talk` checks Cancel is black on white, Decline beside Answer has no fill, and the hang-up button under the pointer is black on light grey |
| F161 | Under my newest message in a close chat there were two times, one under the other: the time I sent it, then "Seen" with the time they read it. The mockup has one line, "Seen 11:42" | `placeSeenLine` in `web/room/receipts.js` marks the row, and the row's own time is hidden while Seen is under it; it comes back when Seen moves on or receipts are turned off | `receipts: Seen only in close chats, and the switch stops it both ways` checks the sent time is hidden above Seen |
| F162 | Photos were limited to 6 uploads in 10 minutes for each person, and a few minutes of sharing photos in one chat used that up ("too many uploads, try again in a few minutes"). | The limit is 30 in 10 minutes, the same as GIFs, which keep their own count. | `TestGIFsHaveTheirOwnLimit` (photo 7 was refused before; now photo 31 is) |
| F163 | Errors showed in three different places: the island for notes, a red box inside each sheet and form (photo, voice note, report, my card, password, delete account, settings, the staff desk), and a red box on the enter card. | Every refusal shows in the island at the top, black on white with a ! mark, and no form has an error box. The enter card keeps its box for calm notes only. Lines under the front page fields stay, with the island naming the first. | `formErrorSeen` in `tools/e2e/lib/drift.mjs` now looks in the island and checks the colours and the mark; every test that read a form's red box uses it |
| F164 | The admin, who is the owner, was held to the same limits as a stranger: three knocks in ten minutes, the message and burst limits, the spam mute for repeated lines, six ring tries a minute, the upload, GIF and report limits. | An admin has none of them (`user.Role.Unlimited`). A moderator keeps them all. The sign-in attempt limit stays for everyone, and so do the word filter and the no-links rule. The page does not tell an admin to slow down. | `TestAnAdminHasNoLimits` (the fourth knock timed out before), `TestAModeratorKeepsTheLimits`, `TestAnAdminCannotBeReportedAndReportsWithoutLimit` |
| F165 | Anyone could report an admin, though an admin is who reports go to. | The server refuses a report whose target is an admin ("An admin cannot be reported."), and keeps nothing. The card sheet and the Leave sheet do not offer Report for an admin. A moderator can still be reported. | `TestAnAdminCannotBeReportedAndReportsWithoutLimit` (the report went through before), `staff: nobody is offered Report for an admin` (failed with Report on the admin's line before) |
| F166 | The message limits from F130 (12 a minute, 3 in 5 seconds) were too tight for normal talk: a quick talker in two chats was told to slow down. The owner asked for more room (2026-12-12). | 60 a minute and 8 in 5 seconds, in the defaults, `.env.example` and `deploy/render-free.env`. The page reads the numbers from the server, so it needs no change. Spam is still held by the mutes for the same line sent again and again or to many people. Knocks, reports and sign-in tries are unchanged. | `TestMessageLimitsLeaveRoomToTalk` (failed with "12 in 1m0s" and "3 in 5s" before) |
| F167 | To see the next person on Tonight, a profile had to be closed and another card pressed. Every card carried its own button, the sections ran into each other under plain headings, and the one line about me was called About and could only be added after entering (owner, 2026-12-12; mockup `docs/design/tonight/profile-swipe.html`). | A card has no button and opens the profile; the profile goes on to the next person with a swipe, Next or the arrow keys, and a swipe left opens the box to say hi. Sections have a line, a name and a count. The line is called Bio and is on the front page. | `tools/e2e/tests/20-profile.mjs` (new behaviour, so the tests cannot run on the old page), `tools/e2e/unit/browse.test.mjs` |
| F168 | A fuzz run (`tools/e2e/fuzz.mjs`, seed 2) pulled the window from 1280 to 320 wide while a note showed: the note kept the gaps measured at the old width and was squeezed to a 24px sliver past the right edge. A ringing call's pill is held in the same place, so it would go too. | The island is fitted again when the window changes size, once per frame. | `room: a note stays on screen when the window is pulled narrow` (failed before: the note was never inside the 320 window) |
| F169 | Every photo, voice note and GIF in a close chat took two taps: Share, then a choice in a sheet (owner, 2026-12-12). | Photo, Voice note and GIF are three buttons beside the message box, one tap each; the Share button and its sheet are gone. A laptop always shows them. A phone folds them behind one plus, and a tap in the message box folds them again, so a line being typed keeps its room. With no GIF library on the server the GIF button goes. | `tools/e2e/tests/14-share.mjs` "share: three buttons on a laptop; a phone folds them behind a plus, and a tap in the box folds them again" (fails when the fold on focus is switched off: "photo still shows while typing"); `05-images.mjs`, `12-voice.mjs` use the buttons. `SHARE-1` to `SHARE-7`. |
| F170 | The admin had to knock like anyone else, so a line about a report or an account waited behind a knock, was turned away by a knock setting, or could be declined (owner, 2026-12-13: "people have to knock on admin, admin has no knocks"). | An admin's first private line opens the chat at once: the person gets a plain message in an open chat and can answer. It passes a knock setting, a decline and the new-guest wait; a block still holds, and photos still wait for Get closer. No knock points are given for it. Everyone, moderators too, still knocks on the admin, and a moderator still knocks on everyone. The admin's page says so in place of the knock hint. | `TestAnAdminNeedsNoKnock` (fails with the rule off: the line never arrives), `TestAModeratorStillKnocks`; `13-staff.mjs` "staff: an admin's first message opens the chat with no knock; a guest still knocks on the admin". `CHAT-21`, `CHAT-22`. |
| F171 | The only way out of a chat was "Leave and block": closing a talk hid two people from each other for good (owner, 2026-12-13). | The Leave sheet has "Leave chat" first. It ends the chat or the knock for both and blocks nobody: both stay on Tonight for each other and either can knock again, below the old messages. Each side gets a note. "Leave and block", Report and Cancel stay under it. An ended chat offered only the block until F194. Between members the day for one letter still follows. | `TestLeaveChatEndsItWithoutABlock`, `TestLeaveChatTakesBackAKnock`; `04-closeness.mjs` "closeness: Leave chat ends it for both and blocks nobody; either can knock again". `LEAVE-6`, `LEAVE-7`, `CHAT-23`. |
| F172 | Going through profiles on Tonight stopped as soon as there was a knock: the card of anyone with a knock or a chat opened the chat, not the profile, and Back from there led to the chat list. After sending a knock from a profile, Back also led to the chat list. A profile whose person left had dead Next and Previous (owner, 2026-12-13). | Looking through profiles is a state machine (`BROWSE` in `web/room/browse.js`, drawn in docs/chat-states.md): list, profile, chat. A card always opens the profile; its quiet line says "Knocked on you", "Knock sent" or "Chatting". Back from a chat a profile opened returns to the profile, whatever was sent. A step from someone who left goes to whoever took their place (`stepFrom`). | `tools/e2e/unit/browse.test.mjs` (the table, refused moves, `stepFrom`); `20-profile.mjs` "profile: a knock does not stop going through profiles" and "profile: someone who leaves while their profile is open does not stop Next". `PERSON-18` to `PERSON-21`, `PEOPLE-22`. |
| F173 | Five simulator bots on the live server were refused 98 times in five minutes: 89 for writing while muted (they repeated the same nine room lines until the repeat check muted them, then kept talking), 7 for knocking again on someone who had passed, and the room got "@ evening all" lines when no tester was named. | The bots act as people do: they never say one of their last 8 lines again (longer lists of lines), stay quiet while muted until the server's time or word, remember a mute across a reload, do not knock again on someone who passed, mention nobody when no tester is named, and half the time leave a chat that has run its course with Leave chat. | `cmd/simulate/decide_test.go`: `TestAMutedBotStaysQuietUntilTheMuteEnds`, `TestAMuteOutlivesAReloadAndARefusalStartsOne`, `TestABotDoesNotRepeatItsRecentLines`, `TestABotDoesNotKnockAgainOnSomeoneWhoPassed`, `TestNoMentionWithoutSomeoneToTestWith`, `TestABotLeavesAChatThatHasRunItsCourse`. Live run before and after in docs/perf. |
| F174 | The tabs read Tonight, Lounge, Chats and the app opened on Tonight (owner, 2026-12-13: Lounge first, and open on it). | The tabs are Lounge, Tonight, Chats, and the app opens on the Lounge. A reload still returns to the tab the person was on. | `01-entry.mjs` waits for the Lounge after entering; every test that needs Tonight goes there by its tab. |
| F175 | Someone who left and came back showed as two people in Chats: the ended chat and a new one under the same name (owner, 2026-12-13, seen with the bots). A guest who leaves Drift and returns is a new account, and chats were kept by account. Also, for anyone (registered people too): after a reload, a new knock from someone with a kept chat started an empty chat, and the next save wrote it over the kept messages. | A chat follows the name when the account is new: when someone arrives whose name has an ended chat under another account that is not here, that chat moves to them (`adoptReturned` in `web/room/convos.js`). A live chat starts from the kept one (`convo`). Risk, accepted by the owner's rule "same name, same chat": a guest name is free again 10 minutes after its owner leaves, so a stranger who takes it is shown under the old messages on my device. They cannot read those messages, and closeness and the photo never carry over. | `03-chats.mjs` "chats: a guest who left and came back under the same name keeps one chat, old messages above" and "chats: a registered person who comes back and knocks again lands in the same chat, old messages above". `CHATS-16`. |
| F176 | Found by reading every click in the page against this plan (2026-12-13): (1) on "Drift is open in another tab", a change of the address hash drew the room with no connection; (2) a session that ended under an open sheet (kick, ban, Leave in another tab) left the sheet over the front page; (3) a double press on Save in My card sent the save twice; (4) a chat opened from a profile and then ended by Leave chat, a pass or a block kept its way back, so a later Back jumped to the profile. | (1) only a tab that holds the connection follows the address; (2) `closeDialogs` at the end of a session; (3) a lock while the save is on its way; (4) `forgetWayBack` in `web/room/layout.js`. | `01-entry.mjs` "screen: \"open in another tab\" stays when the address hash changes", "session: a kick while a sheet is open closes the sheet with the session", "card: a second press on Save while the first is on its way sends nothing more"; `04-closeness.mjs` Leave chat test. `SCREEN-18`, `SESSION-22`, `CARD-17`, `PERSON-22`. |
| F177 | Two people who arrived in the same second swapped places on Tonight whenever the list was drawn again (after a visit to Chats, for one): the live list puts an arrival on top, and the list drawn from scratch kept the earlier one first. Seen as a browser test that failed only under load. | `inOrder` in `web/room/tonight.js` breaks a tie by arrival order, later first, the same as the live list. | `tools/e2e/unit/tonight.test.mjs` "two who arrived in the same second: the later arrival first, as the live pane shows them". |
| F178 | Every button, key, swipe and form in the page was read against this plan (2026-12-13): 239 places to act, 54 with no row. | A row for each of the 54: ENTRY-45 and the rest added that day (54 rows), and a test for every one. Fourteen run against a made-up frame or a made-up server answer, and the tests say so: PHOTO-20 to PHOTO-22, LETTER-14, SESSION-23, FEED-12 and DESK-61 to DESK-68. Writing the tests found F179 and F180. | The run's coverage table. |
| F179 | A tap on a tab was lost now and then: every arrival, departure and count change built the three tab buttons again, and a press that began on a button swapped out before the finger lifted got no click. Seen as Firefox and WebKit tests that could not reach Tonight about one run in three; in a busy room it would hit real people. | The tab buttons are built once and changed in place (`setTab` in `web/ui/controls.js`, `renderTabs` in `web/room/layout.js`). | `02-room.mjs` "tabs: the tab buttons stay in place while people come and go, so a press is never lost". `PHONE-19`. |
| F180 | For up to a second after someone joined, a tap on their name on a Lounge line said "X left." although they were there. The server sends a room line at once but batches join notices once a second, so the line could arrive before the join. Found by a browser test that failed only under load. | A newcomer's waiting join goes to the room ahead of their line (`introduceRoomLocked` in `internal/chat/presence.go`), as a knock already did for one person. It is repeated in the batch, which is harmless. | `TestARoomHearsOfANewcomerBeforeTheirFirstLine` in `internal/chat/presence_test.go`; `20-profile.mjs` "profile: a name on a room line and the chat header both open the profile...". `PERSON-26`. |
| F181 | The tab showing, the pane under it and the open chat were set by hand in nine places (found by the click audit, F178). Each place had to remember the others. | One table, `PLACE` in `web/core/place.js`, and one way to change them, `movePlace` in `web/core/state.js`. The ladder's first step has one name, `LADDER_START`. No behaviour changed. | `tools/e2e/unit/place.test.mjs`; the chat, profile and phone tests. |
| F182 | The way back from a chat to a profile outlived the session. After Leave Drift and a new sign-in on the same page, Back from a chat opened from the list jumped to the profile the last session had open (found by the click audit, F178). | The session's end drops the way back (`forgetWayBack` with no peer, called from `endSession`), which also puts `BROWSE` back to list. | `20-profile.mjs` "profile: the way back to a profile ends with the session...". `PERSON-27`. |
| F183 | The Chats pane was built again from nothing whenever someone knocked, wrote in another chat or left: every row, the header buttons, Send and the message box were new nodes. A press that began on one and ended after the redraw was lost, as with the tabs (F179). Measured: all six watched parts were replaced. Tonight's cards were checked too and stay in place. | A pane drawn again keeps every part that draws the same, and keeps the pane, the list, a row and the open chat as they are while their insides change (`settled` in `web/core/dom.js`, used by `renderSide` and `showNewMessage`). A row reads who it is for when pressed, not when drawn. | `02-room.mjs` "taps: cards on Tonight and the rows and buttons of Chats stay in place...". `PHONE-20`. |
| F184 | A reconnect that waited for the device signals stopped for good if the login changed during the wait: no socket and no retry. Changing the password does exactly that, since the server closes every socket and gives this tab a new login. The wait happens only while the signals are still being made, so in real use the window was the first moment after a page load (found by the click audit, F178). | The wait no longer looks at the login: it stops only if the session ended or a socket is already open, and opens with the login and handlers as they are now (`connect` in `web/core/socket.js`). | `07-card.mjs` "account: a password changed while the page still makes its device signals...". `CONN-20`. |
| F185 | On the send sheet, four places set the Send button and the last one won. A face blur that finished while Blur by hand was open turned Send back on, so a press sent the photo without the painted blur (found by the click audit, F178). | Send is decided in one place from three facts: something to send, no face blur on its way, the pen closed (`updateSend` in `web/media/media.js`). | `14-share.mjs` "pen: a face blur that finishes while Blur by hand is open keeps Send off...". `UPLOAD-26`. |
| F186 | Two people could use names that look the same: "Bill" and "BiII" (in Drift's font a capital I and a lower-case l are one stroke), "Maya" and "Maya_", "maya.rose" and "maya_rose". The name check ignored only case and accents, so one person could pass as another. Staff words already caught look-alikes; names of ordinary people did not. | Names now compare by `text.NameLook`: case and accents ignored, i and l read as one stroke, and dots, dashes and underscores dropped. Nothing else: the first version also read 0 as o, 1 as l, "rn" as m and so on, and the owner wants "N0va" and "nova", and "Ernma" and "Emma", to be different names (2026-12-15), so upgrade 25 writes the keys again. The key is stored in `name_key`, used by the online check and the member-name check alike. When two members clash, the older keeps the name and the newer keeps the account. | `TestNameLook`, `TestGuestCannotTakeALookAlikeOfAMembersName`, `TestIsNameInUseMatchesLikeTheUsersTable`, `TestUpgradeRekeysLookAlikeNames`, `TestUpgradeUndoesDigitLookAlikes`; `01-entry.mjs` "a name that only looks like the name of someone online is refused". `ENTRY-51`. |
| F187 | One command that panicked stopped the whole server. Each socket's reader runs outside the HTTP server's own recovery, so a bug in any command dropped everyone at once and lost every chat, which live only in memory (`docs/todo.md`, section 9, item 1). | `surviveCrash` (`internal/chat/crash.go`), deferred around every command: the crash is logged with its stack and only that person's connection is closed. About thirty places lock without a deferred unlock, and a lock left held would freeze everyone, so the hub's locks are checked first: if one does not come free in 2 seconds the server stops as before, and the service manager restarts it. | `TestOneBadCommandEndsOnlyThatConnection` (without the guard the test binary dies with the panic), `TestACrashThatLeavesALockHeldStopsTheServer`, `TestACrashWithFreeLocksDoesNotStopTheServer`. |
| F188 | `/faces` had no canonical link and a description of 88 characters, under the 120 a search result needs; a test listed both as known gaps. The page is a file sent from disk, which cannot know the site's address. | `site.FacesPage` adds the canonical link when `PUBLIC_URL` is set, and the description is 145 characters. The list of known gaps is empty. | `TestEverySitemapPageHasItsOwnSearchSnippet`. |
| F189 | The built-in filter refused 19 slurs and nothing about children. On an adults-only site a line asking for "jailbait" or "loli" went through, and so did common slurs such as "towelhead". | 61 more slurs and 14 two-word slurs, and 24 words and 4 phrases about sex with children, all refused everywhere (`internal/filter/builtin.go`). The second batch of slurs (2026-12-16) is from Wikipedia's "List of ethnic slurs", keeping only terms the `words/cuss` list also rates as surely offensive. Only words with no ordinary meaning; cuss words and sex words stay allowed. A two-letter check keeps the filter as fast as before. | `TestMinorWordsAreRefusedEverywhere` (24 lines refused in rooms and close chats, 22 ordinary lines allowed), `BenchmarkApply`. |
| F190 | Performance: the sender hashed every listener's batch and looked it up in a map, and a connection's hot fields were spread over four cache lines. | The last batch is compared first; the hot fields come first in `Conn`. 4.3% less CPU at 16,000 people in the real run, three rounds of three ([perf/cpu-techniques-2026-12-15.md](perf/cpu-techniques-2026-12-15.md)). | `BenchmarkRoomFanout` (new case `topic-16000`), `BenchmarkEncodeSharedBatch`, the fanout tests. |
| F191 | A listener more than `MaxQueue` lines behind in one room is dropped. The frame already made for it from its other room was taken back out of the pass's buffer, while the pass still pointed the next listener of that room at it: that listener got nothing, or another room's bytes. Found while reading the sender for F192. | The check runs before any frame is made (`isTooFarBehind` in `Sender.encode`). | `TestADroppedSlowListenerDoesNotSpoilAFrameForOthers`: on the old code the next listener's read times out. |
| F192 | Performance, second round: five more spots from the profile (a list made after every send, two frames copied for every two-room listener, a map walked every pass, an allocation in every write, a query prepared on every join). | See [perf/cpu-techniques-2026-12-15.md](perf/cpu-techniques-2026-12-15.md): 11.6% less CPU and 100 MB less memory at 16,000 people, three rounds of three. A profile-guided build added nothing. | `BenchmarkRoomFanout` (new case `two-topics`), `TestTwoTopicsWithNewsReachEveryListenerWhole`, the fanout and chat tests with the race detector. |
| F193 | Six words were left for the owner to decide. The owner chose (2026-12-16) to refuse "nigga", "fag", "paki", "rape" and "incest", and to keep "dyke" allowed. | 6 more slurs and 8 words for rape and incest (`forcedSexWords`) are refused everywhere, also in close chats (`internal/filter/builtin.go`). Whole words only, so "grape", "drapes", "rapeseed", "Pakistan", "flag" and "insects" still go through. | `TestOwnerChosenWordsAreRefusedEverywhere` (failed before the words were added: every line went through) |
| F194 | A chat that had ended (they left, or did not come back) offered only "Leave and block" in the Leave sheet, so the only way to clear it from the list was to block the person (owner, on a phone, 2026-12-18). | The Leave sheet of an ended chat starts with "Remove chat". It takes the chat off the list and this device and blocks nobody. "Leave and block", Report and Cancel stay under it. | `03-chats.mjs` "chats: two knocks head the list; a knocker who leaves". `LEAVE-8`. |
| F195 | A message of mine showed nothing until "Seen": no sign it was sent (owner, 2026-12-18). | Each message of mine has one tick once the server took it and two once it is read. Two ticks follow the rule for Seen: close chats only, both with read receipts on. | `16-receipts.mjs`. `RECEIPT-1`, `RECEIPT-2`, `RECEIPT-3`. |
| F196 | A message could not be answered on its own: in a busy chat or the Lounge nobody could tell which message a line was about (owner, 2026-12-18). | Reply beside every message of an open chat and every Lounge line. The reply carries only the number of the message it answers; each page draws the quote from what it holds, so a removed or blocked message shows as "A message that is no longer here". A reply to my Lounge line is marked like a mention. On a phone Reply is a button, not a swipe: swipe right already closes a chat. Not stored in the database: after a server restart the last Lounge lines come back without their quotes. | REPLY-1 to REPLY-10; `TestAnsweredIDIsAnEarlierMessage`, `TestARepliedMessageCarriesItsNumber`, `TestRoomLineFrame` |
| F197 | Each log line was its own write system call (owner asked for batched logging, 2026-12-18). | Log lines are collected and written together every 100 ms or 32 KB (`internal/logbatch`), about 5 times cheaper a line. A crash or kill -9 can lose the last 100 ms of lines. The server logs very little, so the real gain is small (docs/perf/logging.md). | `go test ./internal/logbatch`; `BenchmarkLogLine` |
| F198 | Rooms took words only, so nobody could answer with a GIF (owner, 2026-12-18). | A room takes a GIF from the GIF search, on a line of its own: milder GIFs only (the server asks the library for pg-13 and checks each GIF's rating when it is copied), one per person every 30 seconds, never two in a row from one person, 180 by 120 at most. Photos, voice notes and people's own GIFs are still refused. "Play GIFs in rooms" in My card, on the device, makes a GIF wait blurred for a tap. A removed GIF line goes away like any removed line. The 30 second wait is kept per connection, so reconnecting resets it. | ROOM-11, ROOM-29 to ROOM-32; `TestARoomTakesOnlyARoomGIF`, `TestRoomGIFsArePaced`, `TestARoomNeverGetsAPrivateChatsPage`, `TestGiphyRatings` |
| F199 | A photo sent to one person had to be picked from the phone again for the next (owner, 2026-12-18). | Two ways to send it again. "Send to someone else" beside a photo of mine sends the same stored file to up to 5 other close chats; nothing is uploaded. "My gallery" keeps the photos I sent in this browser (IndexedDB, newest 24 for each account); Photo offers it before the phone's picker, and a pick is uploaded again from the device. Only my own photos; a blurred photo stays blurred; Open once is asked each time. "Remove from this device" takes one out and Leave Drift empties it. The first version kept the strip only until the tab closed; the owner asked for a gallery on the device. | RESEND-1 to RESEND-10, each at laptop and phone size; `TestOnePhotoGoesToSeveralClosePeople` |
| F200 | The new screens (replies, room GIFs, sending again) were tested at laptop size only (owner, 2026-12-18). | Their browser tests now run twice, at laptop size and at phone size. A new screen gets both from the start. | `reply laptop`/`reply phone`, `room gifs laptop`/`room gifs phone`, `resend laptop`/`resend phone` |
| F201 | Signal's server refuses old clients by version; Drift had nothing like it, so a tab left open across a deploy read new frames with old code (owner asked for Signal's small things, 2026-12-20). | `hello` carries `wire` (`chat.WireVersion`), the page has the same number (`web/core/wire.js`), and a page behind loads itself again, once for each version. A browser that blocks storage stays up. | `TestWireVersionMatchesThePage`; unit tests in `tools/e2e/unit/wire.test.mjs` |
| F202 | Nobody could see how much the garbage collector ran (owner, 2026-12-20). Measured: 0 collections in 60 seconds of 3,000 people talking; the collector's cost is in joins and the start. | `/metrics` has six collector numbers. Two start-up bursts fixed: brotli allocated 36 to 42 MB for each web file (now 2 to 9), and loading the address lists 83 MB (now 6.6). | `TestCollectorMetricsMoveWithAllocation`, `TestBrotliWindowFitsBody`, `BenchmarkBrotliWindow`, `BenchmarkParseRanges`; docs/perf/README.md |
| F203 | Presence notices and room history carried field names and values the page already had, and history was turned round on the server and again on the page (owner asked to trim the wire, 2026-12-20). | Presence is `["p", card]` or `["p", id]` (164 to 102 bytes for a join); history carries short lines, oldest first (3,570 to 2,173 bytes for 20). Wire version 2. | `TestPresenceFrameShapes`, `TestHistoryFrameHoldsLiveLinesOldestFirst`, `tools/e2e/unit/lines.test.mjs`, and every browser test that joins a room |
| F204 | Fields nothing read: `to` on `letter_sent`, `from` on `letter`, `country` in `GET /cities`, `faces` and `original_url` in upload answers, and the frame type `media`. | Removed. | The Go tests of each package; the browser suite |
| F205 | The simulator read a newcomer's name from the card as an object; the card is an array, so every bot recorded an empty name for everyone who joined after it. | It reads the name from the short card. | `TestPresenceFramesAsTheServerSendsThem` |
| F206 | A sign-up bot could drive a real headless browser, which solves the puzzle for it; nothing looked for one (owner, 2026-12-20). | The page looks for the signs (`web/session/automation.js`: one sure sign, or two weak ones such as the headless default screen of 800 by 600) and says so with the sign-up; the server also reads the browser's name. With `BLOCK_AUTOMATED` on (the default) the sign-up is refused like a bad proof. A careful bot hides the signs: this removes the cheap bots only. | `ENTRY-52` (the suite's own headless Chrome is refused), `TestEntryChecks`, `tools/e2e/unit/automation.test.mjs` |
| F207 | The owner asked for a harder sign-up puzzle (2026-12-20). | `POW_DIFFICULTY` is 20 by default (was 18): about 2 seconds on a phone, four times the work. The surge limit stays 22. The browser suite keeps 18 so it does not slow down. | docs/perf/README.md (solver timed at 2.1 million tries a second on an M1) |
| F208 | The WebKit offline test failed once in a full run (2026-12-20): "Failed to load resource" for the faces of people from other tests. When the test cuts the signal, WebKit keeps the open socket for a moment, a line from a test running beside it still arrives, and its face cannot load. It failed every time when a scripted person spoke right after the cut. A gap in the test, not in the app. | With no signal the test now expects face loads to fail, like the socket and the reachability check. | `offline: webkit ...` and `offline: chromium ...` (`tools/e2e/tests/21-offline.mjs`) |
| F209 | The owner chose protobuf for every socket frame (2026-12-20), after seeing that the server gains little and browsers read it slower. | Every frame and command is protobuf (`internal/wire`, `web/core/proto.js`); the HTTP API stays JSON. One schema in Go writes the `.proto` file and the page's schema. | `TestWireFramesReadBackAsTheirJSON`, `TestWireFixtureIsCurrent` and `tools/e2e/unit/proto.test.mjs` (both readers against one file of the server's real bytes), `FuzzReadCommand`, the browser suite |
| F210 | The page's first protobuf reader skipped bytes with `at += varint()`. JavaScript reads the old `at` before the call moves it, so the skip landed short and every frame after the first field read as garbage. | The length is read into its own name first, in all four places. | `tools/e2e/unit/lines.test.mjs` (caught it), `proto.test.mjs` |
| F211 | A tab left open across the change to protobuf would connect and understand nothing, with no word to the person. | The page says `wire=3` when it connects. A page that does not gets one JSON notice it can read ("Drift was updated. Reload this page to keep chatting.") and the socket closes; it never joins. | `TestAnOldPageIsToldToReload` |
| F212 | Three browser tests still read the socket as JSON text after the change: one held back `leave` and `join` with a regular expression on the text, so both went to the server and the test failed; two built the old short arrays. The fake staff desk left `in` out of `hello` and relied on a fallback in the page. | The tests read and write frames through one helper built from the page's own codec (`tools/e2e/lib/wire.mjs`, `window.__wire`); the fake desk sends `in`; the page's fallback, which no server needs now, is gone. | `11-rooms.mjs`, `08-phone.mjs`, the full browser suite |
| F213 | The page read protobuf 1.3 to 2.6 times slower than the JSON before it, because its reader looked every field name up in a table. | `go generate` writes a reader function for each message (`web/core/wire_reader.js`); a card is finished in place. Chrome is level with JSON; Firefox and Safari are 1.4 and 2.3 times slower for a line, and the whole page in Chrome measures the same as before. | `tools/e2e/unit/proto.test.mjs` runs every reader test on both readers; `TestGeneratedFilesMatchTheSchema`; `tools/protobench/browser/codec.mjs` |
| F214 | `tools/uibench` stopped at its last step: it clicked a Knock button in the people list, which had moved into the person's sheet. It also built its fake frames inside the timed step. | The step has the other person knock and opens the chat from the Chats list; messages are built before the clock starts. | `node tools/uibench/uibench.mjs --quick` runs to the end |

Severity: 1 cosmetic or doc, 2 minor, 3 major, 4 blocker.

Two server rules changed while this plan was written, and the plan follows
them: only members, and guests older than 30 minutes, count toward hiding
a reported line (`REPORT-13`, `REPORT-15`); and with no `PUBLIC_URL` there
is no sitemap (`PUBLIC-9`). SPEC.md section 7 says so too.
