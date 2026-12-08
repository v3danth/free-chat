# Drift: requirements

This is the list of features we want. Each one says what it is, whether
it is built, and what is still open.

Status words:

- **Built**: it works today.
- **Partly built**: some of it works; the rest is listed.
- **Not built**: nothing yet.
- **Needs a decision**: it clashes with an earlier choice, so someone has
  to pick before we build it.

The API itself is in [SPEC.md](../SPEC.md).

## Summary

| # | Feature | Status |
|---|---|---|
| 1 | Karma (trust score) | Skeleton built; rules to set |
| 2 | Knock first before a private chat | Built |
| 3 | Hide phone numbers, UPI IDs and outside links | Built |
| 4 | Ban by device | Built: automatic on a strong match |
| 5 | VPN blocking | Built |
| 6 | Nudity detector | On hold; placeholder in code; decided: blur until tap |
| 7 | Chats that leave no record | Not built; decided: memory plus copy on report |
| 8 | Age and liveness check | On hold until the market is chosen |
| 9 | Panic exit and Safe mode | Panic exit: built (two taps, with Undo). Safe mode: not built |
| 10 | Voice notes | Built |
| 11 | VIP passes (no ads, faster matching, verified only) | On hold until the market is chosen |
| 12 | Rooms admins make, rooms people make, gift stickers, room boosts | Admin rooms: built. Rooms people make: next. Paid parts on hold |
| 13 | Deleting an account that can come back | Built; how long a deleted account is kept: to set before launch |

---

## 1. Trust and spam

### 1. Karma (trust score)

**Want:** good behaviour raises a person's trust score. People with a low
score (spammers, abusive people) are quietly moved into their own pool,
where they mostly meet each other.

**Status: skeleton built; the rules are placeholders.**

- Built before: a "trusted person" is a member, or a guest whose account
  is at least 30 minutes old. Only trusted people's reports can hide a
  message on their own. Repeats and links mute automatically.
- Built now (internal/karma): every event below is recorded where it
  happens, off the hot path, and a score is the sum of the last 30 days'
  events, each capped per day so nothing can be farmed. Only the events
  are stored, not points, so changing a number in `karma.Rules` changes
  every score at once.
  - Raises it: time in the room, a knock answered, a long conversation
    (both wrote 20+ lines), getting closer, a profile photo, a photo or
    voice note shared, a report of theirs upheld.
  - Lowers it: a report against them upheld, a spam mute, a link or
    blocked word refused, being blocked, a knock declined, sending faster
    than a person, sending the same long message to many people in
    private, being kicked or banned, a report of theirs dismissed.
  - Taken out: "came back as promised" (`PromiseKept`), with the
    "tomorrow" frame it would have counted. No client sent the frame
    after 2026-12-06, and the server only passed it on and kept nothing,
    so both went on 2026-12-08. A TODO in `internal/karma/rules.go` says
    what it needs to come back: a chat that can make the promise, and a
    server that keeps it (who, to whom, by when)
    ([review-notes.md](review-notes.md), note 68).
- The desk's People page shows each person's score and band, and why.
- Not built: anything that acts on the score (the separate pool, looser
  limits for trusted people). It waits for the rules.

**Open (the rules):** the points, caps and bands in `internal/karma/rules.go`,
the long-conversation length (`longChatLines`), the 30-day window, and what
each band changes.

### 2. Knock first before a private chat

**Want:** a stranger sends one short request before a 1-on-1 chat opens.
This stops inbox spam.

**Status: built.** Knocks have a rate limit (6 per 10 minutes by
default). See "Knocking" in SPEC.md.

### 3. Hide phone numbers, UPI IDs and outside links

**Want:** for new accounts, hide phone numbers, UPI IDs and links to
other apps (Telegram, WhatsApp) so scammers cannot move people off Drift.

**Status: built.** It applies to everyone, not only new accounts: the
same rule as app names is simpler and safer.

- Other apps' names (Instagram, Snapchat, Telegram, WhatsApp and more,
  including tricky spellings), phone numbers (9 digits or more, also
  spaced out or written as words), UPI IDs (like `name@okbank`) and
  email addresses become `[hidden]`. They are allowed only in a private
  chat where both people chose to get closer.
- Links to other websites (`https://...`, `www.`, `pics.com`, `t.me/...`,
  `pics dot com`) are refused everywhere, also in close chats. The sender
  gets a warning; the third link within 10 minutes mutes them. The first
  spam mute lasts 10 minutes. Spam again within a day of the last mute
  earns 1 hour, then 24 hours each time after that.
- `cmd/spambot` attacks a local server like a real spammer and reports
  what got through. Run it after changing any of these rules.

### 4. Ban by device

**Want:** recognise a banned person's browser or device, so they cannot
come back after changing network or using a VPN. Hands-off: no moderator
needed.

**Status: built.**

- The browser sends two signals with its socket: a random id it keeps in
  three places (strong, but gone after clearing all site data or in a
  private window) and a
  hash of coarse traits (survives clearing, but two people with the same
  phone model can match).
- The server stores only keyed hashes. A ban keeps the banned account's
  device hashes and network hash until the ban ends, even after the account
  is deleted; an unban drops them. An unban also keeps that account from
  being banned on arrival for a similar device again: a moderator has
  looked (review note 31).
- **Automatic ban:** the same browser id, or the same traits from the
  banned account's network, bans the new account before it gets in. The
  same browser is banned until the first ban ends. The same traits on
  that network are banned for at most 7 days, like a network ban,
  because two people with the same phone model can share one address,
  and only in the first 7 days of the first ban; after that they are a
  hint (review note 31). Coming back on the same browser never starts
  those 7 days again; only a moderator's ban does.
  The desk's People page lists that short ban with "Same ban as X", so a
  moderator who sees it is the same person can make it as long as the
  first ban. Its own devices join the list, so a chain of new accounts is
  caught too. The audit log marks it automatic. Staff are never banned
  this way, once their two-step sign-in is on (staff must turn it on
  first, while the server asks for it).
- **Hint only:** the same traits from another network ban no one (it could
  be another person with the same phone). The desk's People page lists
  these as "Similar device to banned X".
- Tested with real bots against a server: same browser, similar device on
  the banned network, and a chain were banned on arrival; a similar device
  elsewhere and an unrelated one got in.
- The privacy page names both signals, the automatic ban and how long the
  hashes are kept.

### 5. VPN blocking

**Status: built.** VPNs, proxies, Tor and data-centre addresses are
blocked for everyone at sign-up, sign-in and on every request. iCloud
Private Relay is allowed.

### 6. Nudity detector

**Want:** find nude images automatically.

**Status: not built.** Today people can report an image for "nudity",
and faces can be blurred before sending.

**Needs a decision:** Drift is for adults, and the tags it suggests
include kink words (dom, sub, kink curious). The nudity rule had three
choices (go-to-market.md, decision 5):

- block nude images everywhere;
- allow them only in private chats where both people chose to get
  closer, and block them in public rooms;
- only warn and blur them until the viewer taps.

The detector was meant to run in the face-blur sidecar, so images never
leave our server. That sidecar was removed on 2026-12-06, and face blur
now runs in the sender's browser. A detector still has to run on our own
server, so it needs a new home there.

**Decided (2026-11-28):** blur until tap, everywhere. A detected nude
image is never refused; it arrives blurred with a warning, and the
viewer taps to see it.

**On hold (2026-11-28).** The behaviour above is decided, but automatic
detection waits. The plug-in point is `NudityDetector` in
`internal/media/nudity.go`; nothing calls it yet. Until then, people
report nude images by hand.

## 2. Privacy and control

### 7. Chats that leave no record

**Want:** chats live only in memory and are gone when the session ends.

**Needs a decision.** Today messages are kept for 7 days
(`DATA_RETENTION`) and then deleted. They are kept so that reports have
evidence a moderator can check. If chats vanish at once, a reported
harasser leaves no proof.

A middle path: keep messages only in memory, and save a copy only when
someone reports them. Private photos are already view once by default;
the sender can turn Open once off to let one stay.

**Decided (2026-11-28):** memory plus a copy on report. Messages live
only in memory and are gone when the chat ends. Reporting a message
saves a copy of it, and the messages around it, as evidence.

### 8. Age and liveness check

**Want:** an optional check (one-time code, or an age check on the
person's own device) that keeps minors out and unlocks "Verified only"
rooms, without storing ID documents.

**Status: not built.** Today people type their own age (18 to 99), and
nothing checks it.

**Needs a decision:** some places (UK, Australia) may require real age
checks for adult sites. This is still open in go-to-market.md. The
choice of market decides whether this is optional or required.

**Decided (2026-11-28):** skip for now. Age stays self-declared until
the first market is chosen.

### 9. Panic exit and Safe mode

**Want:**

- A button that is always visible. One tap clears the chat and blocks
  the person.
- A Safe mode switch: meet only verified, high-trust people.

**Status: partly built.** Block and report work. The panic exit is
built: Leave is always in the chat header, and "Leave and block {name}"
in its sheet blocks the person and ends the chat at once. For 10
seconds, Undo brings the chat back as it was. It was one tap when first
built (2026-12-03). The Tonight design made it two taps on purpose, so
one slip cannot end a good chat. Not built: Safe mode. Safe mode needs
items 1 and 8 first.

### 13. Deleting an account that can come back

**Want (2026-12-07):** Delete my account switches the account off
instead of removing it, because people change their minds. Signing in
with the email and password brings it back.

**Status: built.** At the delete, the chats end at once for the other
side, and the photos, voice notes and letters are deleted. An image an
open report still needs is kept, taken down, for the moderators. The
card, settings, blocks, room choices, karma, reports and bans stay with
the switched-off account. The email and the name stay taken, from guests
too, as every member's name does (review note 65).
Signing in says "You deleted this account on (date)." and offers Keep my
account; once `DELETED_ACCOUNT_DAYS` is set, it also says when the account
is erased for good.
Moderators can still ban a deleted account. The research and every
decision are in [account-deletion.md](account-deletion.md).

**Open:** how long a deleted account is kept before it is erased for
good (`DELETED_ACCOUNT_DAYS`, 0 keeps it). It must be set before launch:
the GDPR, UK GDPR, India's DPDP Act and the app stores all want a stated
limit. 28 days is suggested.

## 3. Voice

### 10. Voice notes

**Want:** record and send short voice messages.

**Status: built.**

- Only in private chats, once both chose to get closer, like photos.
  Rooms are text only since the Tonight design (docs/tonight-server.md,
  section 4).
- Up to 60 seconds. The sender can make a note play once.
- Stored privately like photos, deleted with the same retention, kept for
  moderators when reported; the desk plays them.
- The browser records clean speech (one channel, echo and noise
  cancelled, 24 kbit/s). The server re-encodes every note with ffmpeg to
  small Opus (about 180 KB a minute) and measures its length itself.
  Without ffmpeg, notes are stored as recorded.

## 4. Money and engagement

All paid items share one open question.

**Needs a decision: how people pay.** UPI is India only. Drift is planned
as a global, English-only app and the first market is not chosen yet.
India first means UPI; elsewhere means cards or app-store payments. We
also need a payment provider, refunds, and receipts.

**Decided (2026-11-28):** wait. Build the free parts (rooms people make)
now, and the paid parts after the market and gateway are chosen.

### 11. VIP passes

**Want:** a cheap weekly pass, paid with UPI. It gives:

- **11a. No ads.** There are no ads today, so this only matters if ads
  are added. Ads would also need a decision.
- **11b. Faster matching.** VIP people are shown first in the people
  list and their knocks are seen sooner. This must not get round knock
  limits, blocks or the trust pool (item 1).
- **11c. "Verified only" filter.** Meet only people who passed the age
  check. Needs item 8 first.

**Status: not built.**

**How paying with UPI works (popup):**

1. The person taps "Get VIP".
2. Our server asks a payment gateway (Razorpay, Cashfree, PhonePe PG or
   similar) for a new order with the price.
3. A popup opens:
   - on a computer: a QR code made for this one order, with the amount
     filled in, to scan with GPay, PhonePe or Paytm;
   - on a phone: a "Pay with UPI app" button that opens the person's UPI
     app (you cannot scan your own screen).
4. The gateway tells our server when the payment succeeds. Only then
   does VIP switch on and the popup close. The page never decides that a
   payment worked.

**Do not** use one fixed QR to a personal UPI ID. The server cannot tell
who paid, people can fake a payment screenshot, banks can freeze a
personal account used for business, and there are no refunds or
receipts.

**Open:**

- Gateway approval: gateways check what the business does, and many
  refuse adult content. Our kink tag ideas (dom, sub, kink curious) may
  get Drift turned down. Check each gateway's rules before building.
- Renewal: start with paying once each week. UPI AutoPay (a weekly
  mandate the person approves once) can come later.
- Price, what happens when a pass runs out (features switch off; chats
  stay), and whether VIP shows on a person's card.

### 12. Gifts and room boosts

**Want:**

- **12a. Gift stickers.** Paid stickers sent inside a chat.
- **12a2. Rooms admins make (built).** An admin opens, renames
  and closes chat rooms (for example by topic or language) from the
  desk (Rooms page). New rooms appear for everyone at once, without a
  restart. Only admins can do this; moderators moderate inside rooms.
  People switch rooms in the Rooms sheet (the Lounge title opens it),
  where they can also join admins' rooms and leave the rooms they do not
  want. The server remembers each Join and Leave (the `room_choices`
  table), across reconnects and restarts. When a room closes, the people
  in it move to the main room. At most 30 admins' rooms are open. Tonight
  lists people by place, not by room (see Open below).
- **12b. Rooms people make.** Anyone can create a public room. Today
  people cannot make rooms. There are the main room, the rooms admins
  open, and, since 2026-12-05, the rooms the server opens by itself: one
  for each country and city, and one for each tag on a card. So this
  comes first.
- **12c. Room boosts.** Pay to show your public room to more people for
  a set time.

**Status:** rooms admins make are built. The rest is not built.

**Open:**

- Should "Here now" show only the people in your room? Answered by the
  Tonight design: the "Here now" list is gone. Tonight lists people by
  place, not by room: your city first; when your city is quiet (fewer
  than 5 people), your country below it; with nobody in either, everyone
  online. People who chose "Nobody right now" are left off for everyone
  except staff (`web/room/tonight.js`).
- Rooms people make need rules: a name filter, an owner who can remove
  people, a cap on rooms per person, and moderator tools to close them.
- Whether the person who gets a gift receives anything (money, points,
  karma). Paying out money to users brings tax and fraud work; points
  or karma are simpler.
- A boost must not lift a room that breaks the rules or has open
  reports.
