# Code map

A map of every function in Drift: where it is, what it is for, what it
calls and what calls it. Made for LLMs and people who want to read one
package at a time.

Generated at commit 8dc5243 (plus uncommitted changes). If the code changed since, run the
commands below again.

## How to use it

- Read this page, pick the package you need, open only its page.
- Each function shows: name, file:line, one line of purpose (the first
  sentence of its doc comment), calls, and called by.
- "(no doc comment)" means the function has none. Nothing is made up.
- callgraph.jsonl has one JSON object per function (id, pkg, name, file,
  line, doc, calls, calledBy) with full lists, for scripts.

## How to make it again

From the repo root:

    (cd tools/codemap && npm ci)   # once, installs the JS parser
    go -C tools/codemap run .

node tools/codemap/js.mjs prints the browser side alone as JSON.
The output is sorted, so the same code gives the same files.

## What is in and out

- In: all Go packages in the main module (cmd/, internal/, tools/ with Go
  code in the main module) and every .js file under web/.
- Out: _test.go files, tests in tools/e2e, node_modules, vendor, and
  standard library or third-party functions (calls to them are not
  listed).
- Closures are folded into the function that holds them.

## How edges are found and what they miss

- Go: VTA (variable type analysis) on SSA, seeded by CHA. It follows
  interface calls and function values to the functions that can really
  reach them. Calls through reflection, and calls only made from tests,
  are missing. A few interface calls may list more targets than run.
- Browser: names are matched in the source. A call or a reference to a
  top-level function, an imported function, a namespace import (ns.fn)
  or this.method counts, so handlers passed as values (onclick: fn) show
  up. Calls on other objects (obj.fn()), dynamic imports and functions
  stored in maps are not seen. A local variable with the same name as a
  function can make a false edge.

## Packages

| Package | Functions | Purpose |
|---|---|---|
| [cmd/loadtest](go/cmd-loadtest.md) | 29 | Command loadtest measures what a visitor waits for, as percentiles: static files, faces, a signed-in API call, and the round trip of a room message through the websocket (sent, fanned out, and back to... |
| [cmd/server](go/cmd-server.md) | 21 | (no doc comment) |
| [cmd/simulate](go/cmd-simulate.md) | 72 | Command simulate fills a local Drift server with scripted guests, so a person testing in a browser meets every chat state from both sides: knocks in and out, replies, declines, the reveal ladder, relo... |
| [cmd/spambot](go/cmd-spambot.md) | 28 | Command spambot attacks a Drift server the way a spammer would and reports, tactic by tactic, what reached other people. |
| [internal/admin](go/internal-admin.md) | 22 | Package admin is the control panel's backend: live and recent numbers, and staff accounts, which only the admin can create. |
| [internal/anonymizer](go/internal-anonymizer.md) | 18 | Package anonymizer tells whether an IP belongs to a VPN, proxy, Tor exit or hosting provider, so Drift can refuse anonymous networks: a person banned here should not be back a minute later on a fresh ... |
| [internal/apperr](go/internal-apperr.md) | 4 | Package apperr defines the client-safe error vocabulary shared by every boundary (HTTP and WebSocket). |
| [internal/auth](go/internal-auth.md) | 67 | (no doc comment) |
| [internal/avatar](go/internal-avatar.md) | 37 | Package avatar draws a masked animal face from a name. |
| [internal/block](go/internal-block.md) | 4 | Package block stores who has blocked whom. |
| [internal/botclient](go/internal-botclient.md) | 16 | Package botclient is the client side of Drift's API for programs that act as people: the simulator and the load tester. |
| [internal/busy](go/internal-busy.md) | 14 | Package busy learns when each place is busy. |
| [internal/capacity](go/internal-capacity.md) | 7 | Package capacity watches how close Drift is to the most people it was measured to hold. |
| [internal/chat](go/internal-chat.md) | 288 | (no doc comment) |
| [internal/cities](go/internal-cities.md) | 2 | Package cities is the list of cities a person may say they are in: every city of more than 15,000 people, by country. |
| [internal/clienterrors](go/internal-clienterrors.md) | 7 | Package clienterrors counts the JavaScript errors browsers report, so a bug that breaks the page for some people shows on the control panel before anyone writes in. |
| [internal/config](go/internal-config.md) | 11 | (no doc comment) |
| [internal/database](go/internal-database.md) | 24 | Package database opens the app's SQLite database and holds the small helpers every repository shares. |
| [internal/database/dbtest](go/internal-database-dbtest.md) | 2 | Package dbtest gives each test its own fresh database file, so database tests need no server and no setup and run in plain `go test`. |
| [internal/device](go/internal-device.md) | 20 | Package device recognises a browser that comes back after its account was banned (docs/requirements.md item 4). |
| [internal/dictcomp](go/internal-dictcomp.md) | 8 | Package dictcomp sends an updated app bundle as the difference from the version the browser already has (Compression Dictionary Transport, RFC 9842: Chrome 130, Firefox 161). |
| [internal/fanout](go/internal-fanout.md) | 73 | Package fanout writes WebSocket messages to thousands of connections from one goroutine. |
| [internal/filter](go/internal-filter.md) | 43 | Package filter is a pure content filter. |
| [internal/geo](go/internal-geo.md) | 8 | Package geo maps a client IP to an ISO 3166-1 alpha-2 country code using a local MaxMind-format database (e.g. |
| [internal/gifs](go/internal-gifs.md) | 10 | Package gifs searches the GIF library (GIPHY) on the server's key and brings a chosen GIF into Drift as an ordinary upload, so it is stored, reported and removed like any other image and never hotlink... |
| [internal/httpx](go/internal-httpx.md) | 39 | Package httpx holds the HTTP boundary helpers: decoding untrusted request bodies and encoding responses/errors. |
| [internal/id](go/internal-id.md) | 3 | Package id issues unique, time-ordered 64-bit ids without a database round trip, so a message can be broadcast before it is written. |
| [internal/janitor](go/internal-janitor.md) | 25 | Package janitor enforces retention: old messages, letters and images, guests who left long ago (with their image files), and expired IP bans. |
| [internal/karma](go/internal-karma.md) | 14 | Package karma keeps a trust score for each person from what they do: good behaviour raises it, spam and abuse lower it (docs/requirements.md item 1). |
| [internal/letters](go/internal-letters.md) | 10 | Package letters is slow mail between members. |
| [internal/mac](go/internal-mac.md) | 4 | Package mac makes HMAC-SHA256 tags with one server key, for the session token, the photo tickets and the IP hashes. |
| [internal/media](go/internal-media.md) | 106 | (no doc comment) |
| [internal/mediapath](go/internal-mediapath.md) | 8 | Package mediapath is the single definition of where image variants live on disk and at which URLs they are opened. |
| [internal/mediaticket](go/internal-mediaticket.md) | 7 | Package mediaticket signs the capability a viewer needs to open an image. |
| [internal/message](go/internal-message.md) | 21 | (no doc comment) |
| [internal/moderation](go/internal-moderation.md) | 83 | Package moderation is the trust-and-safety core: reports with evidence, moderator actions ranked by role, the live banned-word list, IP bans and an append-only audit log. |
| [internal/pow](go/internal-pow.md) | 6 | Package pow is a proof-of-work check for sign-ups. |
| [internal/ratelimit](go/internal-ratelimit.md) | 9 | Package ratelimit is a fixed-window limiter. |
| [internal/rooms](go/internal-rooms.md) | 14 | Package rooms is the list of public chat rooms: the main room, which always exists, the rooms admins open and close from the desk, and the place rooms (a country, a city) that open by themselves when ... |
| [internal/site](go/internal-site.md) | 19 | Package site serves Drift's public pages for people and search engines: landing pages for what people actually search for, the terms of use, the privacy policy, robots.txt and sitemap.xml. |
| [internal/sizebench](go/internal-sizebench.md) | 0 | Package sizebench holds the benchmarks behind docs/perf/size-constants-2026-12-12.md: where a power of 2 changes what a size costs, and where it changes nothing. |
| [internal/static](go/internal-static.md) | 36 | Package static serves the web client. |
| [internal/switches](go/internal-switches.md) | 6 | Package switches lets staff turn a way in off during an attack, in seconds and without a deploy: new accounts, guest cards, photo uploads. |
| [internal/text](go/internal-text.md) | 17 | Package text holds small pure string helpers shared across packages. |
| [internal/twostep](go/internal-twostep.md) | 20 | Package twostep is the second sign-in step for staff: a 6-digit code from an authenticator app (RFC 6238, the TOTP standard every app supports). |
| [internal/uievents](go/internal-uievents.md) | 4 | Package uievents counts what people tap on the page, by event name only, so the team can see which ways in and which buttons get used (which entry tab people pick, how many open a sheet and then send)... |
| [internal/user](go/internal-user.md) | 54 | (no doc comment) |
| [internal/user/usertest](go/internal-user-usertest.md) | 23 | Package usertest provides an in-memory user.Repository that enforces the same constraints as the database schema, for use in other packages' tests. |
| [web/app](web/app.md) | 2 | Drift: browser client. |
| [web/blur-worker](web/blur-worker.md) | 0 | Drift: photo blur off the main thread (web/media/blur.js). |
| [web/core/api](web/core-api.md) | 2 | Drift: the HTTP boundary. |
| [web/core/back](web/core-back.md) | 3 | Drift: the phone back button. |
| [web/core/cards](web/core-cards.md) | 3 | Drift: cards in their short form (internal/chat/protocol.go, compactCard), as the people list and presence notices carry them: each card is an array in a fixed order, which made a newcomer's hello les... |
| [web/core/device](web/core-device.md) | 17 | Drift: the device signals a socket carries (internal/device on the server). |
| [web/core/dom](web/core-dom.md) | 23 | Drift: building blocks for the DOM. |
| [web/core/errors](web/core-errors.md) | 2 | Drift: reports this page's JavaScript errors to the server, so a bug that breaks the page for some people shows on the control panel (internal/clienterrors). |
| [web/core/events](web/core-events.md) | 2 | Drift: counts taps by name (internal/uievents), so the team can see which ways in and which buttons people use. |
| [web/core/face](web/core-face.md) | 2 | Drift: the masked face everyone has, drawn by the server from a name. |
| [web/core/features](web/core-features.md) | 0 | Drift: feature flags. |
| [web/core/forms](web/core-forms.md) | 1 | Drift: the one state machine every form follows: the enter card, Save my card, Change password and Delete account (docs/design/form-states.md). |
| [web/core/keys](web/core-keys.md) | 7 | Drift: every key the client keeps in browser storage, in one place. |
| [web/core/lines](web/core-lines.md) | 3 | Drift: room lines in their short form (internal/chat/protocol.go, roomLineFrame). |
| [web/core/machine](web/core-machine.md) | 4 | Drift: state machines. |
| [web/core/nicknames](web/core-nicknames.md) | 3 | Drift: nicknames you give people, kept only in this browser. |
| [web/core/offlinepage](web/core-offlinepage.md) | 1 | keepOfflinePage registers the service worker (sw.js), so opening Drift with no signal shows Drift's own offline page instead of the browser's error page. |
| [web/core/place](web/core-place.md) | 0 | Drift: where this tab is: the tab showing, the pane Tonight and Chats share, and the open chat. |
| [web/core/redraw](web/core-redraw.md) | 9 | Drift: redraws that travel up the import graph. |
| [web/core/roompeople](web/core-roompeople.md) | 6 | Drift: who is in each room this device is in, from the server's room_people frames. |
| [web/core/socket](web/core-socket.md) | 10 | Drift: the WebSocket boundary. |
| [web/core/state](web/core-state.md) | 5 | Drift: the client's shared mutable state, and the machines that say how the screen and the connection may move (docs/chat-states.md draws them). |
| [web/core/store](web/core-store.md) | 5 | Browser storage that never throws. |
| [web/core/time](web/core-time.md) | 7 | Drift: times as people read them. |
| [web/core/words](web/core-words.md) | 8 | Drift: the interface's words, looked up with t(), and the labels for the values the server sends (genders, knock settings, report reasons). |
| [web/desk/desk](web/desk-desk.md) | 54 | Drift: the moderators' desk (#desk), a separate screen for staff: reports, people online, banned words, staff accounts, the attack switches and the audit log. |
| [web/desk/moderation](web/desk-moderation.md) | 14 | Drift: moderator actions. |
| [web/desk/overview](web/desk-overview.md) | 10 | Drift: the desk's overview page: live counts, capacity, messages per hour and the top countries, tags and report reasons. |
| [web/desk/queue](web/desk-queue.md) | 5 | Drift: the order the report queue is worked in. |
| [web/faces](web/faces.md) | 7 | Faces page: a UI over the v3 face route (see SPEC.md, "Faces"). |
| [web/media/attachment](web/media-attachment.md) | 1 | Drift: what a message carries, drawn in chat: a voice note (voice.js) or an image (shots.js). |
| [web/media/blur](web/media-blur.md) | 6 | Drift: photo blur in the browser. |
| [web/media/blur-core](web/media-blur-core.md) | 11 | Drift: finding and destroying faces in a photo, shared by the blur worker (web/blur-worker.js, off the main thread) and by blur.js when a worker cannot run. |
| [web/media/gifs](web/media-gifs.md) | 1 | Drift: the GIF picker, the third choice in a close chat's Share sheet. |
| [web/media/media](web/media-media.md) | 10 | Drift: sharing in a close private chat. |
| [web/media/private-image](web/media-private-image.md) | 17 | Drift: private images. |
| [web/media/shots](web/media-shots.md) | 13 | Drift: images inside chats. |
| [web/media/voice](web/media-voice.md) | 6 | Drift: voice notes. |
| [web/offline](web/offline.md) | 3 | The offline page (offline.html) opens Drift again by itself once the server answers: on the browser's "online" event, every few seconds, and on Try again. |
| [web/pow-worker](web/pow-worker.md) | 5 | Drift: proof-of-work solver (internal/pow). |
| [web/room/browse](web/room-browse.md) | 4 | Drift: the order profiles are looked through. |
| [web/room/call](web/room-call.md) | 31 | Drift: voice calls between two people who both chose to get closer. |
| [web/room/callflow](web/room-callflow.md) | 6 | Drift: the voice call as a state machine, pure data so the unit tests can walk it. |
| [web/room/callhooks](web/room-callhooks.md) | 9 | Drift: the small part of voice calls every page loads. |
| [web/room/callsound](web/room-callsound.md) | 9 | Drift: which microphone and speaker a call uses. |
| [web/room/chats](web/room-chats.md) | 9 | Drift: the chats pane: the list of chats (knocks first, then by last message, then past chats) beside the open one. |
| [web/room/convos](web/room-convos.md) | 24 | Drift: private chats as data, with no DOM. |
| [web/room/feed](web/room-feed.md) | 9 | Drift: the room feed. |
| [web/room/knocks](web/room-knocks.md) | 6 | Drift: knocks for you. |
| [web/room/layout](web/room-layout.md) | 20 | Drift: which tab is on screen: Tonight (the people pane, the home tab), the Lounge (the public room) or Chats. |
| [web/room/letters](web/room-letters.md) | 7 | Drift: letters between members. |
| [web/room/link](web/room-link.md) | 18 | Drift: a private chat sent browser to browser while the server is full (docs/design-direct-chats.md). |
| [web/room/linkflow](web/room-linkflow.md) | 7 | Drift: the direct link of one private chat as a state machine, pure data so the unit tests can walk it. |
| [web/room/linkhooks](web/room-linkhooks.md) | 9 | Drift: the small part of direct chats every page loads. |
| [web/room/people](web/room-people.md) | 45 | Drift: Tonight, the home tab: who can knock on you, then the people in your city as big mask cards, and the country below when the city is quiet (room/tonight.js has the rules). |
| [web/room/receipts](web/room-receipts.md) | 7 | Drift: read receipts, one "Seen" line under the newest message of mine the other person has read. |
| [web/room/reconsider](web/room-reconsider.md) | 2 | Drift: the second look before a message with flagged words goes out. |
| [web/room/rooms](web/room-rooms.md) | 25 | Drift: the public rooms. |
| [web/room/sendguard](web/room-sendguard.md) | 7 | Drift: checks a line before it is sent, so a person hears "no" at once and keeps their words, instead of waiting for the server to refuse. |
| [web/room/sendpace](web/room-sendpace.md) | 3 | Drift: the per-minute message limit, counted in the page like the server's fixed window (internal/ratelimit), so it can warn before the server refuses and say when sending works again (F134). |
| [web/room/shell](web/room-shell.md) | 2 | Drift: the signed-in screen's frame: the top bar, the three tabs (Tonight, Lounge, Chats), the Lounge feed and its composer, and the pane for Tonight or Chats. |
| [web/room/swipe](web/room-swipe.md) | 5 | Drift: swipe right to leave a chat on a phone, as in WhatsApp. |
| [web/room/thread](web/room-thread.md) | 16 | Drift: one private chat on screen: its header with Leave, the knock panel or the thread of bubbles and markers, the closer bar (one sentence, at most one button), and the composer or the bar that repl... |
| [web/room/tonight](web/room-tonight.md) | 10 | Drift: who Tonight lists, and in what order. |
| [web/session/enter](web/session-enter.md) | 11 | Drift: the enter screen. |
| [web/session/entrycheck](web/session-entrycheck.md) | 4 | Drift: the checks the enter card makes before it asks the server, and where a server refusal belongs. |
| [web/session/frames](web/session-frames.md) | 6 | Drift: what each server frame does to the client (SPEC.md lists them). |
| [web/session/offline](web/session-offline.md) | 3 | Drift: the offline bar. |
| [web/session/pow](web/session-pow.md) | 1 | Drift: the sign-up proof of work (internal/pow), solved in a worker while the person fills in the entry form, so it is ready by the time they press the button. |
| [web/session/profile](web/session-profile.md) | 7 | Drift: the card kept on this device between visits, so a returning guest finds the form filled in and a member finds their email. |
| [web/session/screens](web/session-screens.md) | 5 | Drift: moving between the screens of a signed-in session: into the room (or the desk, for staff at #desk), and aside when another tab takes the connection. |
| [web/session/session](web/session-session.md) | 7 | Drift: the session in this tab: starting it after sign-in, ending it on Leave, a kick or an expired login, and telling the other tabs. |
| [web/sw](web/sw.md) | 2 | The service worker exists for one thing: opening Drift with no signal shows Drift's own "You are offline" page, not the browser's error page. |
| [web/ui/blocks](web/ui-blocks.md) | 5 | Drift: the people I blocked. |
| [web/ui/city](web/ui-city.md) | 1 | Drift: the City row on My card. |
| [web/ui/controls](web/ui-controls.md) | 26 | Drift: the controls every screen shares: dialogs, sheets and confirms, busy buttons, error states, tabs, switches, chip groups, the tag editor and the composer submit. |
| [web/ui/me](web/ui-me.md) | 20 | Drift: Me, everything about you in one list (docs/design/tonight/README.md): My card, Who can knock, Sounds, Blocked people, Save my card or Account, and Leave Drift. |
| [web/ui/mentions](web/ui-mentions.md) | 12 | Drift: "@name" in a room. |
| [web/ui/person](web/ui-person.md) | 13 | Drift: how a person is drawn anywhere in the app: their face or photo, their name, their flag. |
| [web/ui/reach](web/ui-reach.md) | 4 | Drift: who can knock on you. |
| [web/ui/report](web/ui-report.md) | 2 | Drift: the report form. |
| [web/ui/sounds](web/ui-sounds.md) | 14 | Notification sounds, drawn with Web Audio: nothing to download, nothing to cache, and each event has its own voice so people can tell what happened without looking. |
| [web/ui/topbar](web/ui-topbar.md) | 2 | Drift: the bar across the top of every signed-in screen: the brand, the three tabs on a wide screen (a phone has them along the bottom), and Me. |
| [web/ui/tunes](web/ui-tunes.md) | 3 | Drift: the tunes a call plays, as data. |
