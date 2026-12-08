# Tonight: flows

Each flow is a diagram. Boxes are screens (their file name is in brackets).
Labels on arrows are what the person taps, or what happens by itself.
Every flow ends in a box that starts
with **Done** (success) or **Stopped** (failure), so you can read it in
plain text too.

The same flows, drawn with real screenshots, are in
[flows.html](flows.html). Tap counts and the walk-throughs are in the
[README](README.md#tap-counts).

## 1. First visit and the guest card

```mermaid
flowchart TD
  A[Landing page or link] --> B["Enter: the Guest tab (enter)"]
  B -->|Type age, tap I am, tick the Terms box, tap Enter| C{"Checks: the card first, then the server"}
  C -->|OK| D["Done: Tonight (tonight)"]
  C -->|Name taken 409| E["Stopped: 'Someone here is using that name.' No name is suggested (states: enter-errors)"]
  C -->|Age under 18| F["Stopped: 'You must be 18 or older.' (states: enter-errors)"]
  C -->|Terms box not ticked| T["Stopped: 'Tick the box to agree to the Terms of Service.'"]
  C -->|VPN or proxy 403| G["Stopped: 'Drift does not allow VPNs, proxies or Tor. Turn it off and try again.'"]
  C -->|Too many sign-ups 429| H["Stopped: 'Too many new profiles from your network, try again later.'"]
  E -->|Edit name, tap Enter| C
  B -->|Tap the Sign in or Create account tab| J[Flow 2]
```

The name field starts with a suggested free name (like `Nova_42`), so a
tired person only types an age and taps three times: I am, the Terms box,
Enter. Tags are optional. The sign-up proof of work is solved while the
card is filled in, so there is no wait and no wait message
(`web/session/enter.js`). Errors are red with an icon, under the field
they are about or in a box above the button
([../form-states.md](../form-states.md), [../login/README.md](../login/README.md)).

## 2. Member sign-up and sign-in

```mermaid
flowchart TD
  subgraph Sign in
    A["Enter (enter)"] -->|Tap the Sign in tab| B["Sign in tab (panels-account: sign-in)"]
    B -->|Type email and password, tap Sign in| C{Server}
    C -->|OK| D["Done: Tonight"]
    C -->|Wrong email or password| E["Stopped: red box above Sign in, 'Wrong email or password.' (sign-in-error)"]
    C -->|8 tries in 10 min 429| F["Stopped: 'Too many sign-in attempts, try again in a few minutes.'"]
    E -->|Fix, tap Sign in| C
  end
  subgraph Create account
    M["Enter (enter)"] -->|Tap the Create account tab| N["Create account tab (enter)"]
    N -->|Type age, tap I am, type email and password, tick the Terms box, tap Create account| O{Server}
    O -->|OK| P["Done: Tonight, as a member"]
    O -->|Email taken 409| Q["Stopped: 'Email already registered.' under the email"]
    O -->|Name taken 409| R["Stopped: 'Someone here is using that name.' under the name"]
  end
  subgraph Save my card: guest to member
    G["Me menu (me-menu)"] -->|Tap Save my card| H["Save my card (save-card)"]
    H -->|Type email and password, tap Save my card| I{Server}
    I -->|OK| J["Done: same card, now a member, chats still open"]
    I -->|Email already has an account| K["Stopped: red box, 'Email already registered.'"]
    I -->|Password under 8| L["Stopped: red box, 'Password must be 8-72 bytes.'"]
  end
```

Sign in and Create account are tabs on the enter card, beside Guest
([../login/README.md](../login/README.md)). A member saved on the device
opens on Sign in with the email filled in.

Save my card keeps the same account, card and chats (`POST /auth/upgrade`,
[../../tonight-server.md](../../tonight-server.md)).

## 3. Browse Tonight and knock

```mermaid
flowchart TD
  A["Tonight (tonight)"] -->|Tap a face| B["Person card (person)"]
  A -->|Tap Knock| C["The chat opens on 'Knock on amara' (knock: knock-write)"]
  B -->|Tap Knock| C
  C -->|Type, tap Send| D{Server}
  D -->|OK| E["'You knocked on amara', box off (knock-waiting)"]
  D -->|6 knocks in 10 min| F["Stopped: toast with the server's words, 'you have knocked on a lot of people; give them time to answer' (knock-limit)"]
  D -->|Their setting changed| G["Stopped: toast with the server's words, for example 'they only take knocks from women' (knock-closed)"]
  C -->|They left| H["Stopped: 'noah left. This chat has ended.'; on their card, 'Not here now' (person-gone)"]
  E -->|They reply| I["Done: chat open (knock-answered)"]
  E -->|They pass| J["Stopped: 'kenji passed on this chat.' (knock-passed)"]
  E -->|They leave Drift| K["Stopped: chat ended (chat-ended)"]
  J -->|Tap Back| L["Done: Chats (chats)"]
```

A card whose setting turns you away shows the reason in place of Knock
("Takes knocks from members"), and those cards sort to the end, so nobody
writes a knock that bounces. A refused knock is not a form error: the
toast shows the server's words as they come, and the box is empty again.

## 4. Being knocked on: answer or pass

```mermaid
flowchart TD
  A[Any screen] -->|A knock arrives| B["Toast: 'leo knocked' + See (knock-toast); Chats count goes up"]
  B -->|Tap See| C["Knock (knock-received)"]
  B -->|Ignore| D[Toast goes after about 8 s; count stays on Chats]
  D -->|Tap Chats, tap the row| C
  C -->|Type, tap Send| E["Done: chat open (knock-answered)"]
  C -->|Tap Pass| F["Knock gone; toast 'You passed on leo. 30s to undo.' with Undo"]
  F -->|Tap Undo| F2["Done: the knock is back in Chats, as it was"]
  F -->|30 s pass| F3["Done: leo sees that you passed"]
  C -->|Tap Block leo| G["Done: leo blocked. Toast: 'Blocked. You will not see each other. Undo it in Me, Blocked people.'"]
  C -->|Do nothing| H["Done: the knock waits until leo leaves"]
```

Pass waits 30 seconds before the server hears it, so a mis-tap costs
nothing and leo never sees a pass that was taken back. If the page closes
in those 30 seconds, the pass is sent at once (`web/room/knocks.js`).

Block from a knock has no Undo in its toast yet. The design's rule 6 says
blocking always has Undo for 10 seconds; this is listed for the owner in
the [README](README.md#left-for-the-owner-to-decide).

## 5. Private chat and get closer

```mermaid
stateDiagram-v2
  [*] --> Knocking: first message sent
  Knocking --> Talk: they reply
  Knocking --> Passed: they tap Pass
  Talk --> AskedByMe: I tap Get closer
  Talk --> AskedByThem: they tap Get closer
  AskedByMe --> Close: they tap Get closer
  AskedByThem --> Close: I tap Get closer
  Talk --> Away: they lose connection
  AskedByMe --> Away
  AskedByThem --> Away
  Close --> Away
  Away --> Talk: back within 10 min (step kept)
  Away --> Ended: not back in 10 min
  Talk --> Ended: either taps Leave
  AskedByMe --> Ended
  AskedByThem --> Ended
  Close --> Ended
  Passed --> [*]
  Ended --> [*]
```

What the closer bar says in each state:

| State | Closer bar | Button |
| --- | --- | --- |
| Talk | Get closer to share photos and voice notes. Only when you both say yes. | Get closer (white) |
| Asked by me | Waiting for amara. Your ask stays until they answer. | none |
| Asked by them | amara wants to get closer. Yes opens photos and voice notes for you both. | Get closer (white) |
| Close | You are close. Photos and voice notes are open. | none; Share appears by the message box |
| Away | The bar does not change. A toast says "amara stepped away. Your chat stays open in case they come back." | none; the box stays open, but the server refuses a message: "they stepped away for a moment; this was not sent, try again when they are back" |
| Ended | The bar goes. The header and the bar at the bottom say "amara left. This chat has ended." | Write a letter (two members, for 24 hours) |

## 6. Send and open a view-once photo

```mermaid
flowchart TD
  A["Close chat (photo-sealed)"] -->|Tap Share| B["Share sheet (share-sheet)"]
  B -->|Tap Photo, pick from phone| C["Send photo (send-photo)"]
  C -->|Blur faces on, faces found| C2["'2 faces blurred. Check nothing was missed.'"]
  C -->|Tap Send photo| D{Server}
  D -->|OK, Open once on| E["Done: sealed photo in chat, 'Sent'"]
  D -->|OK, Open once off| N["Done: the photo stays in the chat, blurred (photo-kept)"]
  C -->|Upload refused| F["Stopped: the sheet closes; a toast with the server's words"]
  D -->|They stepped away| G["Stopped: toast, 'they stepped away for a moment; this was not sent, try again when they are back'"]
  E -->|They tap the photo| H["Open, with the viewer's name over it (photo-open)"]
  H -->|Tap Close, or 10 s pass| I["Done: 'Opened' for both"]
  H -->|Screenshot likely| J["Done: the sender sees a warning, 'amara may have taken a screenshot of your photo' (photo-screenshot)"]
  N -->|They tap the photo, then press and hold| P["Done: it shows while held, with their name over it (photo-held)"]
  B -->|Tap Voice note| K["Recording, up to 60 seconds"]
  K -->|Tap Stop| K2["Listen back, Play once switch (voice-record)"]
  K2 -->|Tap Send voice note| L["Done: voice note in the chat; 'Plays once' if Play once was on"]
  B -->|Microphone blocked| M["Stopped: toast, 'Drift cannot use your microphone. Allow it in your browser settings to send voice notes.'"]
```

The photo send sheet has two switches, and the device remembers both
(`web/media/media.js`). It is the only sheet with a close X:

- **Open once** is on by default: the photo opens one time, for 10
  seconds. Turned off, the photo stays in the chat, blurred, and shows
  only while it is held (`web/media/shots.js`).
- **Blur faces** is off by default. After it runs, "Blur the whole photo"
  is one tap away, since it can miss a small or turned face.

"Blur by hand" lets the sender paint over anything, then tap Done:
"Blurred where you painted. Check nothing was missed."

The voice note sheet has one switch after Stop, **Play once**, which
starts off: "They can play it one time." (`web/media/voice.js`).

## 7. Block and report

```mermaid
flowchart TD
  A["Chat (chat)"] -->|Tap Leave| B["Leave sheet (leave-sheet)"]
  B -->|Tap Leave and block| C["Done: chat closed, blocked, Undo 10 s (leave-done)"]
  B -->|Both members: tap Write a letter| D["Done: the letter box opens"]
  B -->|Tap Report leo| E["Report, a card in the middle (report)"]
  B -->|Tap Cancel| A
  F["Person card (person)"] -->|Tap Block amara| G["Done: blocked. Toast: 'Blocked. You will not see each other. Undo it in Me, Blocked people.' (block-card draws the design's Undo)"]
  F -->|Tap Report amara| E
  E -->|Tap Send report with no reason| E2["Stopped: red box, 'Pick a reason.'"]
  E -->|Pick a reason, tap Send report| H{Server}
  H -->|OK| I["Done: toast, 'Thanks. A moderator will look at it.' The chat stays open (report-sent)"]
  H -->|Failed| J["Stopped: red box, 'Your report was not sent. ... Your answers are still here.' (report-failed)"]
  J -->|Tap Send report again| H
  C -->|Tap Undo| K["Done: unblocked; the chat is back as it was"]
```

The Leave sheet as built has: Leave and block (the white button), Write a
letter (only when both are members), Report, and Cancel
(`openLeave` in `web/room/thread.js`). The design also drew "Just leave",
but it was never built.

## 8. Leaving

```mermaid
flowchart TD
  A[Any screen] -->|Tap Me| B["Me menu (me-menu)"]
  B -->|Tap Leave Drift| C["Leave Drift? (leave-drift)"]
  C -->|Tap Leave Drift| D["Done: chats closed, token revoked, device forgets you. The enter card, with 'You left the room.' above Enter (left)"]
  C -->|Tap Cancel, or tap outside| E["Done: nothing changed"]
  B -->|Member: Account, Delete my account| F["Delete, type your name (delete-account)"]
  F -->|Name typed, tap Delete my account| G["Done: account switched off, chats ended, photos, voice notes and letters deleted (reported ones kept for the moderators)"]
  F -->|Tap Cancel| E
  G -->|Sign in with email and password| H["'You deleted this account on (date).' (deleted-account)"]
  H -->|Tap Keep my account| I["Done: the account is back, on Tonight"]
```

Leave never fails from the person's side: the device is cleared at once,
and the server token runs out within 24 hours even if the logout call
fails (as today).

Delete my account switches the account off instead of removing it. The
sheet says so before the name is typed: signing in with the email and
password brings it back, and a forgotten password means it cannot come
back. Once `DELETED_ACCOUNT_DAYS` is set, the sheet and the note after
the delete add "within (days)", after which it is erased for good.
Signing in then shows the date it was deleted (and the day it is erased,
once that is set) and Keep my account; nothing comes back until that is
pressed (docs/account-deletion.md).

## 9. Reconnect after a dropped connection

```mermaid
flowchart TD
  A[Connected] -->|Socket closes| B["Pill at the top: 'Offline. Trying to reconnect...' with Try now (offline)"]
  B -->|Back by itself, with backoff| C{Within 10 min?}
  B -->|Tap Try now| C
  C -->|Yes| D["Done: same chats and knocks, from hello.doors"]
  C -->|No| E["Done: chats ended; Tonight reloads"]
  B -->|Server busy 503| F["Same pill: the page cannot see the 503, so it waits longer, at a random time, and tries again"]
  F --> C
  B -->|Session refused| G["Stopped: the enter card, with the server's words as a note, for example 'someone took your name while you were away, pick another'"]
```

A first drop shows only a toast, "Reconnecting...". The pill comes
when the next try fails too (`web/session/offline.js`). The random wait
stops a crowd that a busy server turned away from all coming back at
once (`web/core/socket.js`).

The other side sees flow 5's Away state while this happens.

## 10. Empty city

```mermaid
flowchart TD
  A[Tonight loads] --> B{Other people in my city}
  B -->|5 or more| C["Done: Tonight as normal (tonight)"]
  B -->|1 to 4| D["Done: 'Tonight in London, 4 here now', their cards, then 'Also up in United Kingdom' and the country's cards, if any (tonight-empty)"]
  B -->|0| E{Other people in the country}
  E -->|1 or more| F["Done: 'Quiet in London right now.', then 'Also up in United Kingdom' and their cards"]
  E -->|0| G{Anyone online}
  G -->|Yes| G1["Done: 'Quiet in London right now.', then 'Everyone online', newest first"]
  G -->|No| G2["Done: 'Nobody else is up right now. People drift in all night, check back soon.'"]
  D -->|Tap Lounge| H["Done: Lounge (lounge): your city's room if it has 5 or more people, else your country's, else the main room"]
  F -->|Tap Lounge| H
```

No fake people, ever. The numbers are true counts, and "here now"
includes you. "London is busiest from 9 PM to 1 AM." shows only after the
server has a week of real counts for that city.
