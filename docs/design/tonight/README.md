# Tonight: Drift, redesigned from scratch

Written 5 December 2026, then built the same day (see "Built" near the
end). Later changes are in "Changed after build", the last section.
Start with [00-cover.html](00-cover.html); every page
opens on its own in a browser. Screenshots sit next to each page as
`<page>-375.png` (phone) and `<page>-1280.png` (desktop).

Also read:

- [flows.md](flows.md): every flow as a diagram, with success and failure exits.
- [flows.html](flows.html): the same flows as a prototype board of screenshots.
- [figma-handoff.md](figma-handoff.md): pages, variables and components to rebuild in Figma.
- [../login/README.md](../login/README.md): the enter card as it is now, with its three tabs.

## The problem

Today Drift opens on the public room: the busiest and most exposed screen.
A woman arriving for the first time sees a stream of strangers talking,
before she has any control. What she needs in her first ten seconds is:

1. **Control:** who can reach her, visible before anything else.
2. **No pressure:** nothing she has to answer, nothing she has to show.
3. **Proof it is alive:** real people, in her city, now.
4. **Staying anonymous:** a mask and a first name until she chooses more.

So the app now opens on **Tonight**: the people in your city right now, as
big mask cards, with "who can knock on you" at the top, and **Knock** as the
one action on each card. The public room becomes the **Lounge** tab.

## Who it is for

**Maya, 29.** Big city, phone in bed at night, tired, a bit distracted.
She has had creepy messages and unwanted photos on other apps. She wants
to flirt with someone interesting, on her terms, and leave the moment it
stops being fun. She trusts what she can see working, not what an app
promises. (From [../../marketing/](../../marketing/README.md): women stay
on guard, want safety free, and are wary of bad behaviour, not of men.)

- **Job:** when I feel like flirting tonight, I want to see who is around
  and let only the people I choose talk to me, so I can have fun without
  being flooded or exposed.
- **Second person: Sam, 33**, a respectful man. He wants a place where
  women actually want to talk, because they chose to. Clear rules ("Takes
  knocks from women") help him too: no wasted knocks, no guessing.

**How we know it works:** the share of women who send or answer a first
knock on their first night, and the share who come back the next night.

## The owner's rules, and how the design follows them

1. **One job per screen, one obvious main action.** Enter: Enter. Tonight:
   Knock. Person card: Knock. A knock: Reply (the message box). Chat: talk,
   with Get closer as the one extra button. Sheets have one white button.
2. **Fewer elements.** No filters, no tags on cards, no badges, no flags,
   no icons inside buttons, no ladder graphic. At most 5 tappable things on
   a phone screen besides the people (see the counts below).
3. **Plain words on every button.** Knock, Reply, Pass, Leave, Get closer,
   Share, Change. Icon-only buttons only for back, close and send.
4. **Nothing hidden.** View-once photos open with a tap, not a long press.
   The one press and hold came later: a photo sent with Open once off
   stays in the chat, blurred, and shows while held. No swipe-only
   actions, no "..." menu in the chat. Me is one list; each row opens one
   panel.
5. **Defaults do the work.** The guest card asks name, age and I am, and
   has the 18+ Terms box, which starts unticked. Tags are on it too, but
   optional ([../login/README.md](../login/README.md)). A free name is
   suggested. Everything else (about, hide gender, photo) is optional and
   lives in My card, where tags can change too. The city comes from the
   connection; no location field.
6. **Nothing goes badly wrong with one tap.** Leave opens a sheet with the
   choices spelled out. Blocking always has Undo for 10 seconds. Leave
   Drift asks once. Deleting an account asks you to type your name.
7. **Tested on paper** with a tired person at night: see
   [Tap counts](#tap-counts).

Two principles from the earlier round still hold: **words, not looks**
(masks, no likes, no ratings; gender is always a word, "Woman, 29") and
**quiet and honest** (true counts only, no fake people, no guilt text).

## Information architecture

```
Enter: one card with 3 tabs (Guest, Sign in, Create account)
   |
   v
+---------------------------------------------------+
| Tonight        | Lounge          | Chats (count)  |   phone: tab bar at the bottom
+---------------------------------------------------+   desktop: the same 3 in the top bar
   |                 |                 |
   Person card       Person card       Knock (answer or pass)
   Knock (written    (tap a name)      Chat
   in the chat)      Rooms sheet         Leave sheet -> Report
                     (tap the title)     Share -> Photo, Voice note

Me (top right, every screen): My card, Who can knock, Sounds,
Blocked people, Save my card / Account, Leave Drift
```

- **Tonight** is home. It shows people in your city, newest first, with
  people whose setting turns you away moved to the end. When the city is
  quiet, the country follows below it on the same screen.
- **Lounge** shows one public room at a time. The server picks the first
  one for you (`first_room`): your city if it has 5 or more people, else
  your country, else the main room. Its title opens the Rooms sheet
  (`web/room/rooms.js`). It lists the rooms you are in first, with "N
  new": the main room, your city, your country and a room per tag. Then
  it lists more rooms you can join, such as rooms the admins opened. Tap a
  room to switch to it; Join and Leave sit at the end of each row. Text
  only.
- **Chats** is one list. Knocks for you come first, then chats by their
  last message. A knock's row starts with "Knocked:". The red count on
  the tab is the chats with unread messages or a knock not seen yet.
- **Me** holds everything about you. It is a list, never a menu in a menu.
- Desktop is the phone design with more room: the top bar holds the three
  tabs; Tonight shows 6 cards a row; Chats shows the list and the open chat
  side by side; every sheet becomes a card in the middle, 440px wide.
- On a phone, sheets rise from the bottom. A few panels are cards in the
  middle on a phone too: the person card, Nickname, My card, Report and an
  open photo.

## Screen by screen

Counts are tappable things on a phone screen besides people's faces and
rows.

| Screen | File | Main action | Taps on screen |
| --- | --- | --- | --- |
| Enter | [enter](enter.html) | Enter | Guest, Sign in, Create account, Name, Age, I am, Here to, Terms box, Enter = 9 (since the login review) |
| Tonight | [tonight](tonight.html) | Knock | Me, Change, 3 tabs = 5 |
| Who can knock (open) | [tonight-reach](tonight-reach.html) | Pick one (saves at once) | 5 options + Close |
| Quiet city | [tonight-empty](tonight-empty.html) | Knock | Me, Change, 3 tabs = 5 |
| Person card | [person](person.html) | Knock | Knock, Add nickname, Block amara, Report amara = 4 (a tap outside closes it) |
| Knock: write, waiting, knocked on you, answered, passed | [knock](knock.html) | Send / Reply | Write: Back, Leave, box, Send = 4. Knocked on you: Back, box, Send, Pass, Block = 5 (the app adds Leave: 6) |
| Chats | [chats](chats.html) | Open a row | Me, 3 tabs = 4 |
| Chat | [chat](chat.html) | Talk; Get closer | Back, Leave, Get closer, box, Send = 5 |
| Lounge | [lounge](lounge.html) | Say something | Me, room title (opens Rooms), box, Send, 3 tabs = 7 |
| Rooms sheet (open, added later) | [lounge-rooms](lounge-rooms.html) | Open a room | One row per room, Join or Leave on each; no Close (a tap outside closes it) |
| Country on a card (added 2026-12-12) | [country](country.html) | Read where someone is | The owner chose words on the card sheet: "Lagos, Nigeria" for someone abroad. Cards on Tonight are unchanged |
| My city (added 2026-12-12) | [my-city](my-city.html) | Pick my city | City row on My card: Change, a search box, up to 6 cities of my own country, Use the guess, Cancel |
| Call sound (added 2026-12-12) | [call-sound](call-sound.html) | Pick a microphone or speaker | The arrow beside Mute opens two lists; Safari and iPhones list microphones only. Hanging up is white, black and white only |
| Voice calls (redrawn 2026-12-15) | [calls](calls.html) | Call someone I am close with, from the button to the line in the chat | Six steps as built: the button, ringing in the island, a ring for me, connecting, on a call, the lines afterwards. The first drawing had a full-screen ring and red buttons |
| Call ring (added 2026-12-12) | [call-ring](call-ring.html) | Answer or decline a ring; pick a ringtone | A ring shows in the island in the top bar, not a full screen; three ringtones in Me, Sounds |
| Front page errors (added 2026-12-12) | [enter-errors](enter-errors.html) | See what is wrong with the entry form | The island in the top bar says the first problem and counts the rest; the line under each field stays |

In the app, a chat on a phone also keeps the top bar (Me) and the 3 tabs,
so each chat and knock screen has 4 more taps than counted here. The
boards draw a chat without them. See "Changed after build".

**Enter.** Headline "Flirt on your terms." On a desktop the pitch sits
beside the card: "People in your city tonight. You choose who can knock."
and three points: "Only people you let in can knock.", "Photos open
once, then they are gone." and "No app, nothing to install." A phone
shows the headline only. The login review on 2026-12-06 gave the card
three tabs: Guest, Sign in and Create account
([../login/README.md](../login/README.md)). Under the tabs, the guest
line: "No email needed. If you stop visiting, your card is deleted." The
mask changes with the name. Six "I am" choices in a 3 x 2 grid (all
visible, 44px each). Tags are optional. A new card must tick "I am 18+
and agree to the Terms of Service and Privacy Policy"; the box starts
unticked. One white button, "Enter". The card fits one screen without
scrolling (the login notes have the sizes measured). Errors are red with
the alert icon ([../form-states.md](../form-states.md)): under their
field when they are about one field, for example "Someone here is using
that name." (no other name is suggested) and "You must be 18 or older.",
and in a red box above the button when they are not. There is no
"Checking your browser..." wait: the proof of work is solved while the
card is filled in.

**Tonight.** The reach box says, in one sentence, who can knock on you
and whether you are on Tonight; "Change" opens the five choices in place.
Then "Tonight in London" with "38 here now" (you included) and the cards:
mask, name, "Woman, 29" and their one line (the Bio). A card has no
button since 2026-12-12: a press anywhere on it opens the profile, where
Knock is. The card of someone you are talking to says "Chatting" and
opens the chat. A card you may not knock on says why in a quiet line
("Takes knocks from women", "Takes knocks from men", "Takes knocks from
members", "Not taking knocks"). A section below the first has a line
above it, its name ("Also up in India", "Rest of the world") and a count.

**Profile.** A full page on a phone, a dialog on a laptop: Back, "3 of
24", the face, the facts, the Bio, the tags and one Knock. Swipe up or
down (Next, Previous or the arrow keys on a laptop) goes through the
people in the order Tonight shows them. Swipe left, or Knock, opens the
box to say hi; nothing is sent until Send. Back with nothing sent
returns to the profile; after a knock it leads to the chat list. Left, not right, because a chat closes with a
swipe to the right and iPhones go back a page from the left edge. The
mockup is `profile-swipe.html`. There is no
loading frame yet: Tonight is drawn once the server says hello. Offline:
a pill at the top, "Offline. Trying to reconnect..." with "Try now". A
new knock: a toast "leo knocked" with "See" (and the Chats count).

**Who can knock.** Five plain choices: Anyone, Only women, Only men, Only
members, Nobody right now. "Nobody right now" also takes you off Tonight;
you can still browse and knock. Tap one and it is saved: a "Saved" toast,
and the box closes. A failed save puts the old choice back and says so:
"Not saved. ... Your old choice is back."

**Quiet city.** The same head, "Tonight in London, 4 here now", then
"London is busiest from 9 PM to 1 AM." (only after a week of real
counts), then the city's cards. When the city has fewer than 5 people,
"Also up in United Kingdom" follows with the country's cards. No button
to press, no fake people. With nobody in the city: "Quiet in London right
now." above the country. With nobody anywhere: "Nobody else is up right
now. People drift in all night, check back soon."

**Person card.** A card in the middle of the screen: big mask, name,
"Woman, 32 · London · member", their line and what they are into. One
white Knock. Add nickname, Block amara and Report amara are quiet, below,
never next to Knock; Report photo joins them when you are close and they
have a photo. If they leave while it is open, the button reads "Not here
now" and is off. A tap outside closes it.

**Knock.** The knock is written in the chat itself. Write: the mask,
"Knock on amara", her line, and "Your first message is a knock. Make it
count: you get one until they reply." The box says "Write your knock...".
Sent: "You knocked on amara", your knock, "You can write more once amara
replies.", and the box is off ("Knock sent"). Knocked on you: "leo
knocked", his knock, "Reply below to start talking.", Pass and "Block
leo", and the box "Reply to open the door..." (to reply is to open the
chat). Pass hides the knock at once, with Undo for 30 seconds. Passed:
"kenji passed on this chat." and "No hard feelings. Plenty of people are
up tonight.", and the bar at the bottom says it again. Too many knocks,
or a setting that changed: a toast with the server's words, for example
"you have knocked on a lot of people; give them time to answer".

**Chats.** One list: knocks for you first, then chats by their last
message. Each row: mask, name, last line, red count. A knock's row starts
with "Knocked:". There is no state word and no time. A chat that ended is
dimmed. Members see a Letters row on top when letters came. Empty: "No
chats yet. Knock on someone in Tonight to start one." with "Go to
Tonight".

**Chat.** Header: back, mask, name, "Woman, 32 · here", and **Leave**
always visible. Under it the closer bar: one sentence and at most one
button (see flows.md, flow 5). When close, Photo, Voice note and GIF
are three buttons by the message box, one tap each. A laptop always
shows them. A phone folds them behind one plus: a tap shows them, and a
tap in the message box folds them again (`media/media.js`
`attachButtons`; this replaced the Share button and its sheet on
2026-12-13). They step away: a toast,
"amara stepped away. Your chat stays open in case they come back." The
box stays open, but the server refuses a message until they are back.
They leave: the header and the bar at the bottom say "amara left. This
chat has ended.", and for two members the bar has "Write a letter".

**Lounge.** "London lounge" with a down arrow (the title opens the Rooms
sheet, [lounge-rooms](lounge-rooms.html); see "Information architecture"
above), and "Public. Everyone here can read it. Words only, the last 20
lines." Lines with mask, name, "Man, 31 · 23:41". Mentions look like a
marker pen; a mention of you is tinted red with a red rule. Text only.
The box says "Message the room". Muted: a toast with the reason, and the
server refuses lines until the time is up.

**Panels** ([me](panels-me.html), [safety](panels-safety.html),
[photos](panels-photos.html), [account](panels-account.html)): Me menu, My
card, member photo, Who can knock, Sounds, Blocked people, Letter, Leave
sheet, Leave done with Undo, Report (and not sent), Report sent, Block
from a card, Share, Send photo, photo in the chat, photo open with your
name over it, a photo kept in the chat with Open once off, the same photo
held to view, voice note after Stop, screenshot warning, the Sign in tab
(and wrong password), signing in to a deleted account, Save my card,
Account, Delete account, Leave Drift, Left. Sheets rise from the bottom
on a phone; the send sheet is the only one with a close X. All loading,
empty and error states are on [states](states.html).

**Moderators' desk:** out of scope for this round. It keeps the mono look
from the previous round ([../README.md](../README.md), "Moderators'
desk"). Staff still show the word "Moderator" on their Lounge lines and
card.

## Tap counts

Walk-through for each main flow as a first-time, tired, distracted person
on a phone at night. "Tap" counts presses; typing is listed apart.

| Flow | Taps | Typing | Today's app |
| --- | --- | --- | --- |
| Open Drift to first knock sent | 6 (5 before the Terms box came back) | age, the knock | about 9 (fields, tags, Enter the room, Here now tab, find, Knock, write, Send) |
| Change who can knock | 2 | none | 3+ (open card, find setting, choose, save) |
| Answer a knock from the toast | 2 | the reply | 2 (tray) |
| Answer a knock later | 3 | the reply | 3 |
| Pass on a knock | 2 to 3 | none | 2 to 3 |
| Get closer | 1 | none | 1 |
| Send a view-once photo | 4 | none | 5 (photo, pick, view once switch, send...) |
| Open a view-once photo | 1 (closes by itself) | none | press and hold |
| Leave and block | 2 | none | 1 |
| Report from a chat | 4 | none | 4+ (menu, report, reason, send) |
| Leave Drift | 3 | none | 1 to 2 |
| Sign in | 2 | email, password | 3 (tab, fields, button) |

Walk-throughs:

1. **First knock.** She lands on Enter. The name is already filled with a
   free suggestion and her mask shows. She taps Age, types 29 (1), taps
   Woman (2), ticks the Terms box (3), taps Enter (4). Tonight: she reads
   "Anyone can knock on you", scrolls, taps Knock on amara (5). The chat
   opens on "Knock on amara"; she types and taps Send (6). Cut on the way: about, location, landing in a
   room, finding the people tab. Tags, the Terms box and the tabs (now
   Guest, Sign in, Create account) came back in the login review; tags
   are optional, so they cost no tap.
2. **Who can knock.** Change (1), Only women (2). Saved, panel closes, the
   bar now says "Only women can knock on you". Cut: the Done button.
3. **Being knocked on.** A toast "leo knocked" with See (1). She reads his
   knock, types, taps Send (2). If she does not want to: Pass (2), with
   Undo for 30 seconds.
4. **Get closer.** The closer bar says "amara wants to get closer" with a
   white Get closer. One tap. Ignoring it is fine: her ask stays until it
   is answered.
5. **Photo.** Share (1), Photo (2), pick from the phone (3), Send photo
   (4). Open once is on by default, so the safe choice costs no tap. (The
   first plan had no switch at all; the Open once switch came later.)
6. **Leave and block.** Leave is always in the chat header (1); the sheet's
   white button is "Leave and block leo" (2). Undo for 10 seconds if it
   was a slip: it brings the chat back as it was, and leo only saw you
   step away. This is one tap more than today's panic button, on purpose:
   a mistaken one-tap block that also ends a good chat cannot be undone.
   **Open question 3.**
7. **Report.** Leave (1), Report leo (2), pick a reason (3), Send report
   (4). Reporting does not block or close the chat; Leave and block does.
8. **Leave Drift.** Me (1), Leave Drift (2), Leave Drift (3).

## What is cut or moved from today's app, and why

| Today | Now | Why |
| --- | --- | --- |
| App opens on the public room | Opens on Tonight; room is the Lounge tab | The first screen should give control, not exposure |
| Room picker: main, country, city, a room per tag | One Lounge, chosen for you. **Changed later:** the Lounge title opens the Rooms sheet, which lists the place and tag rooms and the admins' rooms | One job; small cities split into empty rooms |
| Photos and GIFs in public rooms | Lounge is text only | Unwanted images in public are the top fear |
| Here now filters (Everyone, Women, Men) and order (Longest here, A-Z) | None. Newest first; people you cannot knock last | Fewer choices; the order does the work |
| Tags and country flags on people cards | Name, "Woman, 29", one line, one button | Less to read; tags are on the person card |
| Gender halos, coloured names, closeness glow, "Keep it plain / Bring back the glow" | Gone | Rule: no glows; gender is a word |
| Three-step ladder (Face, Talk, Photos) | One sentence and one button (closer bar) | Same meaning, fewer parts |
| "Pick this up tomorrow" | Cut | A browser-only promise; letters do this for members |
| Note to self | Cut | Rarely needed, adds a menu |
| "You talked before" line on the card | Cut | Chats are meant to leave no record |
| Openers chips in the knock box | Cut | Less on screen; the hint says "write to her card" |
| Floating knock cards; "2 knocks waiting / See all / Answer newest" tray | Chats count plus one toast with See | One place to find knocks |
| Guest card: tags, location, about, photo, hide gender, terms checkbox | Name, age, I am. The rest in My card. **Changed later:** optional tags and the unticked 18+ Terms box came back ([login](../login/README.md)) | Defaults do the work |
| Free-text location | City from the connection, "Show my city" switch | Nothing to type; no false cities on Tonight |
| Guest, Join, Sign in tabs | "Sign in" link; joining is "Save my card" in Me. **Changed later:** three tabs again, Guest, Sign in and Create account ([login](../login/README.md)); Save my card stays in Me | A guest never needs an account |
| Live count on the enter screen | Shown on Tonight, per city | Proof where it matters, three taps later |
| Sounds panel with 4 switches (sounds, room chatter, knocks, vibrate) | 2 switches: sound, vibrate | Room chatter was off by default and noisy |
| View-once switch when sending | Always view once in private chats. **Changed later:** the Open once switch, on by default and remembered on the device; off keeps the photo in the chat | No way to forget it |
| Press and hold to view a photo | Tap to open; closes after 10 seconds. **Changed later:** a photo kept in the chat (Open once off) stays blurred and shows while held | No hidden gestures |
| GIF search and recents in chats | Cut for now; Share has Photo and Voice note | Fewer parts; can come back |
| Icon-only buttons (photo, mic, sound, "...") | Word buttons; no "..." menu | Plain words |
| "Decline" | "Pass" | Softer, plainer |
| Leave (log out) in the top bar | "Leave Drift" in Me, asked once | Not one slip away |
| Desktop: room and people side by side | Desktop mirrors phone | One design to learn |
| DB-IP credit under the people grid | Moves to the privacy page | Flags are gone from cards; the licence asks for credit where countries show |

Kept: knocks and their rate limit, the reach rule shown on cards, the
get-closer rule, view-once with the viewer's name, screenshot warning,
voice notes, letters (members), block, report, mentions, the 20-line
Lounge memory, the offline banner, "Continue as" after 24 hours.

## What needs server work

Done. This was the plan, kept as written: some of the design did not work
on the server as it was then. It is built now (see "Built" below, and
[../../tonight-server.md](../../tonight-server.md) for the server side).
One row was reversed later: photos are no longer always view once (the
Open once switch). One part is still open: Tonight leaves out people set
to "Nobody right now", but the @ list still shows them.

| Need | Before | Change |
| --- | --- | --- |
| Tonight shows people **in my city** | The client gets everyone online with a free-text `location` and a `country` code. The city is only used to put people in place rooms; it is not on the card. | Add the person's place (city room id or name) to the short Card in `people` and `presence`, city level only, or send the city room's member list. Count per city for "38 here now". |
| "Show my city" off (country only) | Not possible | A card setting that places you only in the country room and leaves the city off your card |
| Who can knock: **Only women, Only men** | `knocks_from` is anyone, members or nobody | Add `women` and `men`. The server checks the knocker's real gender, so a hidden gender cannot slip through. Decide what counts (open question 1) |
| "Nobody right now" also **hides you from Tonight** | `nobody` only blocks knocks; you stay in `people` | Leave people with `nobody` out of other people's lists (staff still see them) |
| Guest to member, **keeping the card and chats** | `/auth/register` makes a new account | An upgrade call for a signed-in guest |
| **Delete account**, change password | No endpoints | `DELETE /me` (with the typed name) and a password change |
| Letter **after the chat ended** | Letters need an open chat | Allow one letter to someone you talked to in the last day |
| Lounge text only | Rooms take images | Refuse images in rooms (or the client hides the button only) |
| "Busiest 9 pm to 1 am" | No per-city history | Keep an hourly count per city, or let staff set open hours per city (growth plan) |
| Suggested free name on Enter | None | A check that a name is free, or generate one on the client and retry on 409 |
| Tap-to-open view-once with a 10 s close | Tickets exist; hold-to-view is client | Client only |
| Always view once in private chats | `view_once` is optional | Client only (the server could enforce it). Reversed later: the Open once switch |

Not needed: knocks, passing (`decline`), get closer, view once, voice
notes, block, report, `first_room` for the Lounge, the 10-minute rejoin
grace.

## Open questions for the owner

1. **Only women / Only men:** do couples, non-binary and femboy people
   count? Proposed: "Only women" means `female` only; add "Women and
   couples" later if asked for.
2. **Small city:** show the country under the city on Tonight (proposed),
   or keep Tonight to the city and let the person widen it?
3. **Leave and block:** two taps with Undo (proposed), or keep today's
   one-tap panic in the chat header as a second button?
4. **Lounge text only:** OK to drop photos and GIFs from public rooms?
5. **GIFs in private chats:** cut for now (proposed) or keep in Share?
6. **Terms:** is "By entering you say you are 18 or older and agree to the
   rules" enough, or must it be a checkbox? Needs legal advice per market.
7. **Busy hours line:** real data per city, or fixed open hours from the
   growth plan?
8. **Name:** prefill a suggested free name (proposed) or leave it empty?
9. **Tonight order:** newest first (proposed: proof it is alive) or
   longest here?
10. **Tag rooms:** hide them (proposed) or bring them back as a second
    Lounge later?

## Files

- `README.md` (this), `flows.md`, `figma-handoff.md`
- Pages (each with `-375.png` and `-1280.png`): `00-cover`,
  `01-foundations`, `02-components`, `enter`, `tonight`, `tonight-reach`,
  `tonight-empty`, `person`, `knock`, `chats`, `chat`, `lounge`,
  `lounge-rooms`, `panels-me`, `panels-safety`, `panels-photos`,
  `panels-account`, `states`, `flows`, `redlines`
- `faces/`: the masks, saved from `/avatar/v3/<gender>/<name>`
- `media/sample-photo.svg`: a stand-in photo
- `thumbs/`: one small screenshot per frame (for example `photo-kept`,
  `photo-held`, `deleted-account`), used by `flows.html`. Its 15 lanes
  run from the first knock to Leave Drift; lane 7 keeps a photo in the
  chat with Open once off.
- `src/`: `base.css` (tokens and components), `pages/` (screen sources),
  `build.mjs` (writes the pages), `shot.mjs` (screenshots and checks)

To rebuild: `cd src && node build.mjs && node shot.mjs`. The shot script
fails loudly if any page scrolls sideways or anything sticks out past the
right edge at 375 or 1280.

## Changes after review (2026-12-05)

- The chat screen said "get closer" twice: once in the bar at the top and once as a grey line under the messages. The grey line is gone. The bar alone asks.

## Built (2026-12-05)

The owner said "implement it". The open questions were answered with the
proposed choice each time, so they can be changed later:

| Question | Built as |
| --- | --- |
| 1. Only women / Only men | `female` only / `male` only, checked on the real gender |
| 2. Small city | The country shows under a quiet city (fewer than 5) |
| 3. Leave and block | Two taps (Leave, then "Leave and block") with Undo |
| 4. Lounge text only | Yes. The server refuses room photos (`UNSUPPORTED`) |
| 5. GIFs in private chats | Kept at first, then cut in the second round (below): Share has Photo and Voice note |
| 6. Terms | The line under Enter at first. Since the login review, a box that a new card must tick: "I am 18+ and agree to the Terms of Service and Privacy Policy". It starts unticked. Still needs legal advice per market |
| 7. Busy hours | Not shown at first. Built in the second round (below): shown only after a week of real counts |
| 8. Name | A free-sounding name is filled in ("Sol_72"; names have no spaces since the login review) |
| 9. Order | Newest first; people who turn you away go last |
| 10. Tag rooms | Hidden in the app at first. Since the Rooms sheet came, they are listed there |

### Client (web/)

- Three tabs: Tonight (home), Lounge, Chats. Top bar on a wide screen,
  bottom bar on a phone. One tab shows at a time on every screen.
  (`room/layout.js`, `room/shell.js`, `ui/topbar.js`)
- Tonight: the "who can knock" bar with Change (`ui/reach.js`), "Tonight in
  London, N here now", mask cards with name, "Woman, 29", one line, one
  button. The rules for who is listed are pure functions in
  `room/tonight.js`, with unit tests in `tools/e2e/unit/tonight.test.mjs`.
- The person sheet: one white Knock; Block and Report quiet below.
- Knocks: a toast "leo knocked" with See; the floating tray is gone
  (`room/knocks.js`).
- Chat: Leave in the header opens the Leave sheet ("Leave and block",
  Report, a letter for members). The 3-step ladder is now the closer bar:
  one sentence, at most one button (`room/thread.js`).
- Lounge: the first room the server picks, no photo or GIF buttons
  (`room/rooms.js`). It had no picker at first; the Rooms sheet came
  later (see "Changed after build").
- Me: My card, Who can knock, Sounds (2 switches), Blocked people, Save my
  card (guests) or Account (change password, delete account), the desk for
  staff, Leave Drift with a confirm (`ui/me.js`).
- Enter: name, age and I am, one Enter button, the 18+ line, and Sign in
  in a sheet (`session/enter.js`). The login review later made it one
  card with three tabs, Guest, Sign in and Create account, and a Terms
  box ([../login/README.md](../login/README.md)).
- Removed for good: notes to self, "pick this up tomorrow", the closeness
  glow and heart, openers, the "you talked before" line, the people
  filters, halos on cards (`room/closeness.js` is gone). The room picker
  was removed too, but came back as the Rooms sheet.
- The black and white look (v2) is now the default. Since 2026-12-06 it
  is the only look: v1 and the `?ui=` switch were removed, and
  `web/index.html` always loads `v2.css`.

### Server

See [../../tonight-server.md](../../tonight-server.md): the city on
cards, `hide_city`, `knocks_from` women and men, text-only rooms,
`POST /auth/upgrade`, `DELETE /me`, `POST /me/password`.

### Second round (same day): the rest

- Share: one word button in a close chat, with Photo and Voice note
  (`media/media.js` `shareButton`). GIFs are gone from chats (question 5).
- Photos in private chats were always view once. A view-once photo opens
  with a tap and closes after 10 seconds; no press and hold. Later the
  Open once switch came (see "Changed after build"): it is on by default,
  and with it off the photo stays in the chat, blurred, and shows while
  held.
- A letter after a chat ended: "Write a letter" on the ended chat for
  members, for 24 hours (`hello.letter_to`, `door_closed.letter_until`).
- Busy hours: "London is busiest from 9 PM to 1 AM." on Tonight, in your
  own time, only after the server has a week of real counts
  (`hello.busy`, `internal/busy`).
- The desk menu marks the open page with a straight line and bold text;
  tags no longer spill over on a phone.

### Still open

- Turning "Hide my city" off, or adding a tag, puts you in that room only
  at the next connect (docs/review-notes.md, note 45). Turning it on, or
  taking a tag off, takes you out of the room at once.
- A guest who saves their card after a chat ended gets no letter chance
  for that chat (docs/tonight-server.md).

## Changed after build

These came after the build on 2026-12-05:

- **The login page** (2026-12-06): one card with Guest, Sign in and
  Create account tabs, optional tags, the unticked 18+ Terms box, and red
  errors with an icon ([../login/README.md](../login/README.md),
  [../form-states.md](../form-states.md)).
- **The Rooms sheet:** the Lounge title opens it. People switch rooms,
  join rooms, or leave them; place and tag rooms are listed there
  (`web/room/rooms.js`, drawn in [lounge-rooms](lounge-rooms.html)).
- **The Open once switch** on the send sheet: on by default, and
  remembered on the device. With it off, the photo stays in the chat,
  blurred, and shows only while held (`web/media/media.js`,
  `web/media/shots.js`).
- **Blur the whole photo and Blur by hand:** after Blur faces runs,
  blurring the whole photo is one tap away. Blur by hand paints a blur
  over anything (`web/media/media.js`).
- **Pass with Undo:** a pass can be taken back for 30 seconds. The
  knocker hears only when the time runs out (`web/room/knocks.js`).
- **Nicknames:** a name for someone that only you see, on this device.
  Their real name stays beside it (`web/core/nicknames.js`).
- **Swipe right to close a chat on a phone**, as in WhatsApp. Back still
  works (`web/room/swipe.js`).
- **Delete my account switches the account off** instead of removing it.
  Signing in with the email and password, then Keep my account, brings it
  back ([flows.md](flows.md), flow 8;
  [../../account-deletion.md](../../account-deletion.md)).
- **The offline page** (2026-12-15): opening Drift with no signal shows
  Drift's own page, with the name and its dot and Try again, instead of
  the browser's error page. A small service worker keeps only that page,
  its script, the two stylesheets and the two fonts; never chats, photos
  or names. Drift opens by itself when the signal is back
  ([offline](offline.html), `web/sw.js`, `web/offline.html`). The first
  of three steps towards an installable app; push notifications and the
  "Add to Home Screen" hint come next, each shown as a mockup first.
- **The boards match the app** (2026-12-08): every board was checked
  against `web/` and the server's words, and redrawn where it differed.
  The biggest changes: a knock is written in the chat itself, not in a
  sheet. Chats is one list, with "Knocked:" on a knock's row and no state
  word or time. A Tonight card reads "Open chat" once a chat has started;
  there is no "Knocked". A refused knock is a toast with the server's
  words. Offline is a pill with "Try now". When they step away, a toast
  says so and the box stays open. Every form shows a refusal in a red box
  with the alert icon. The person card, Nickname, My card and Report are
  cards in the middle of the screen. Only the photo send sheet has a
  close X. An ended chat's row is not faded: only its face and name turn
  grey, so its words stay easy to read. The icons are the app's own (1.8
  stroke).

### Left for the owner to decide

In these places the app breaks one of "The owner's rules" above. The app
was not changed. The last column says what the board draws.

| Where | The app | The rule | The board |
| --- | --- | --- | --- |
| Enter | 9 taps: 3 tabs, Name, Age, I am, Here to, Terms box, Enter | Rule 2: at most 5 | As built since the login review |
| Lounge | 7 taps: Me, the room title (opens Rooms), box, Send, 3 tabs | Rule 2: at most 5 (the design had 6) | As built since the Rooms sheet came |
| Knocked on you | Leave in the header too: 6 taps | Rule 2: at most 5 | Keeps the design: no Leave ([knock](knock.html)) |
| Any chat on a phone | Keeps the top bar (Me) and the 3 tabs: 9 taps in a chat | Rule 2: at most 5 | Keeps the design: a chat without them ([chat](chat.html), [redlines](redlines.html)) |
| Messages, voice notes, Lounge lines | A flag button with no word, to report | Rule 2: no flags. Rule 3: only back, close and send are icon-only | Keeps the design: no flags. Report is in the Leave sheet and on the card |
| Stop (voice note), Report photo | An icon inside the button | Rule 2: no icons inside buttons | Keeps the design: words only ([photos](panels-photos.html)) |
| Block from a card or a knock | A toast without Undo: "Blocked. You will not see each other. Undo it in Me, Blocked people." | Rule 6: blocking always has Undo for 10 seconds | Keeps the design: Undo in the toast ([safety](panels-safety.html)) |
| Tonight while loading | No loading frame: Tonight is drawn once the server says hello | Not a rule: designed but not built | Keeps the design, marked "not built" ([states](states.html), Skeleton in [components](02-components.html)) |
