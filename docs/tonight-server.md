# Tonight: the server changes

The "Tonight" design (docs/design/tonight) needed some things the server
could not do. This note lists what changed on the server, in plain words,
and the small things we found on the way. SPEC.md has the exact wire
format.

## What changed

### 1. The city is on the card

- The short card in `people` and `presence` has one more field at the
  end: `city`. The order is now
  `[id, name, gender, age, online_since, flags, tags, about, location, country, knocks_from, city]`.
- `city` is the name of the person's city room, the same name as the city
  in their own `hello.places`. So a client can count "people in my city"
  by comparing names.
- Empty fields at the end are still left off. An empty field before a
  set one keeps its place: a card with a city and no knock limit ends
  `..., "", "Mumbai"]`. This is how the encoder already worked for gaps.
- The city comes from the address the socket connects from. It is kept
  in memory only, never in the database.
- `Self` (in `hello`, `GET /me` and `PATCH /me`) has `city` too: your own
  city, even when you hide it.

### 2. "Show my city" (`hide_city`)

- A new setting, `hide_city` (default false), set with `PATCH /me` like
  `hide_gender`. It is stored in a new `users.hide_city` column.
- When it is on, the card leaves out `city`, and the server puts you only
  in your country's room, not your city's room.
- Turning it on or off changes the card for everyone at once. The room
  change (joining or leaving the city room) happens at the next connect.
  We chose this because being in a room shows nothing to others unless
  you write there, and moving people between rooms mid-visit would need
  new frames for the client.
- Changed on 2026-12-07: each room now lists who is in it to the people
  in it (`room_people`, docs/room-people.md), so being in the city room
  does show you there. Turning the setting on now takes you out of the
  city room at once, and a new `places` frame tells your page. Turning it
  off still waits for the next connect (review note 45).

### 3. Knocks: "only women" and "only men"

- `knocks_from` takes two new values: `women` and `men`.
- `women` lets in only people whose stored gender is `female`; `men` only
  `male`. The server checks the gender given at sign-up, so hiding your
  gender does not get you past.
- Everyone else (non-binary, femboy, other, couple) is refused under both.
- The refusal is the usual `FORBIDDEN`, with "they only take knocks from
  women" or "... from men".
- Staff follow the same rules as before (there were no staff exceptions).

### 4. Rooms are text only

- A `chat` frame to a room with `media_id` (a photo, GIF or voice note)
  is refused with code `UNSUPPORTED` and the message "rooms are text
  only; send photos in a private chat".
- Private chats did not change.
- Old room images already in history still show.
- Changed on 2026-12-18 (owner's choice, docs/design/tonight/lounge-gifs.html):
  a room now also takes a GIF from the GIF search that the library rates
  pg-13 or milder, on a line of its own, one per person every 30 seconds.
  Photos, voice notes and people's own GIFs are still refused, now with
  "rooms take words and GIFs from the GIF search; send photos in a
  private chat". See SPEC.md, the `chat` command.

### 5. Guest to member: `POST /auth/upgrade`

- A signed-in guest sends `{email, password}`. The same account becomes a
  member: same id, name, card, settings and chats.
- The answer is `Self`, like register. The token keeps working, because a
  token names the account and its version, not the kind.
- Everyone online gets a card update with the member flag.
- Errors: already a member (409), email taken (409, same text as
  register), the name belongs to a member (409), bad email or password
  (400), too many sign-ups from your network (429).

### 6. Delete account: `DELETE /me`

- Body `{name}`. The typed name must match the account's name (case does
  not matter), or 400.
- Since 2026-12-07 it switches the account off instead of removing it,
  so its owner can sign in and keep it (docs/account-deletion.md). The
  row is marked deleted and every token is cancelled; the account's
  photos, voice notes and letters (both ways) are deleted, except an
  image an open report still needs, which is kept, taken down; the hub
  ends the live session and every chat and knock at once, and forgets
  the person's lines in the rooms' recent history.
- While the account is switched off, its email and its name stay taken.
  A guest cannot take a member's name either, deleted or not (review
  note 65).

### 7. Change password: `POST /me/password`

- Members only. Body `{old_password, new_password}`.
- The old password must be right (403 if not). The new one follows the
  register rule (8 to 72 bytes).
- It ends every session (the token version goes up) and closes the live
  connection, then answers like login with a new token. The client saves
  it and reconnects.
- Tries count against the same per-email limit as sign-in (8 in 10
  minutes), so a stolen token cannot be used to guess the password.

## Small findings

- SQLite cannot change a `CHECK` rule. Rebuilding the `users` table would
  delete rows in every table that points at it (cascades). So the upgrade
  edits the table's stored SQL in place to allow `women` and `men`, the
  way the SQLite docs describe for changes that keep every row valid.
- The database connection that ran that edit kept using the old rule
  until we raised `PRAGMA schema_version`. Every upgrade now raises it.
  A test with a single connection checks this.
- Tokens do not hold the account kind, so an upgrade needs no new token.
- A guest cannot pick the name of a member, online or not, deleted or
  not (409; review note 65). The message is "someone here is using that
  name" while the member is here or their name is held, and "that name
  belongs to a member" otherwise. A guest who
  took one before that rule cannot upgrade with it, and loses it when the
  member signs in.
- Upgrade shares the sign-up limit, because it says when an email is
  taken, just like register.
- A password change also closes the socket of the tab that asked. That
  tab reconnects with the new token within the rejoin grace (now 10
  minutes), so its chats survive. Its name is not held meanwhile, since
  the server ended that session on purpose; the tab is back within a
  second.
- The `media` frame type was only ever used for room images, so it is
  now always refused.
- The bot simulator (`cmd/simulate`) no longer posts pictures to the
  room. Bots still send pictures in close private chats.
- Room images no longer earn the "image shared" karma, since rooms take
  none. Private images still do.

## Not done here

Left to the client or for later: hiding `knocks_from: nobody` people from
the @ list (`web/ui/mentions.js`), which still shows them. The lists are
done: Tonight hides these people from everyone except staff
(`web/room/tonight.js`). Busy hours and letters after a chat ends are
done in the second round below.

## Second round

### 8. A letter after a chat has ended

- Before, a `letter` needed an open chat. Now a member may also write one
  letter to a member they had an open chat with (the door opened), for 24
  hours after that chat ended, even if that person is offline now.
- A chat "ends" here when one side does not come back within the grace
  period (`door_closed` with `reason: "left"`). A declined knock, or a
  knock nobody answered, never opened a door, so it gives no letter.
- All the other letter rules stay: members only, one waiting letter per
  person (`CONFLICT`), the word filter, and blocks. A block also wipes the
  24-hour chance at once.
- Chats leave no record, so this is kept in memory only: for each person,
  who the chat was with, that person's name and when the 24 hours end.
  The name is public on the card; it is kept so `hello` can name someone
  who is offline without a database read on every connect. Nothing said
  in the chat is kept. A restart forgets it all, like the chats.
- Bounds: at most 50 per person (the oldest go first), at most 200,000
  people in all. A sweep every 10 minutes drops what has expired.
- The client learns it two ways, because each covers a case the other
  cannot:
  - `door_closed` has `letter_until` (Unix seconds) when a letter may
    follow. That shows "Write a letter" on the chat that just ended.
  - `hello` has `letter_to: [{id, name, until}]`. A reload forgets ended
    chats on the client, so this brings the list back. It is left out
    when empty. The person who did not come back also finds the other
    here when they return.
- Code: `internal/chat/ended.go` (the notes), `letters.go`
  (`letterRefusalLocked`), `lifecycle.go` (`endChatsLocked` makes the
  notes). Tests: `internal/chat/ended_test.go`.

### 9. Busy hours per city

- A new package, `internal/busy`. Every 5 minutes it checks the clock;
  in each new UTC hour it takes one sample: how many people are in each
  city and country room (tag rooms are not places, so they are left out).
- The samples go into a new table, `place_hours` (schema version 10,
  with an upgrade from 9): per place ("IN", "IN/Mumbai") and UTC hour of
  the day, the number of samples and the total people. The running
  average is people / samples. Only counts are stored, never who.
- One transaction an hour. A place seen before that has no room open
  now (empty rooms close after 10 minutes) gets a sample of zero, or
  every place would look busy all night.
- A restart within the hour does not count that hour twice: each row
  keeps the hour of its last sample, and a sample for an hour already
  done is skipped.
- When every hour of a place's day has at least 7 samples (a week), the
  busiest 4 hours are worked out (the highest sum of averages; on a tie
  the earliest start). They are kept in memory and refreshed after each
  sample, and once at start-up, so a `hello` never reads the database.
- `hello.busy = {place_id, from_utc, to_utc}` for the first of the
  person's places with data, city first, then country. `place_id` is the
  room id from `hello.places`. Left out when no place has a week of data,
  or a place was always empty. No numbers are ever made up.
- Code: `internal/busy` (`busy.go` the maths, `store.go` the table,
  `run.go` the loop), `internal/chat/busy.go` (`PlaceCounts`, `SetBusy`,
  the hello field). Tests in both packages and `internal/database`.

### Small findings (second round)

- The hub already has a method called `busy` (the "server is too busy,
  try later" check), so the busy-hours field on the hub is `busyHours`.
- A place is keyed by its place text, not its room id: a place room
  closes when empty and may come back with a new id.
- Empty place rooms close after 10 minutes, so the sampler cannot just
  read the rooms that are open; it fills in zeros for places it has seen
  before. A city first seen today has no zeros for the hours before it
  was seen; the 7-samples-for-every-hour rule covers that, because such
  a city needs a full week from then.
- If an account is deleted inside the 24 hours, the delete ends the
  letter chance on both sides, so the hub refuses a letter to it
  (`FORBIDDEN`), and the letter store refuses one too ("this person is
  not available", finding F47 in docs/test-plan.md). Before 2026-12-07
  it failed with an internal error.
- A guest who becomes a member after a chat ended does not get the
  letter chance for that chat: the note is made only when both are
  members at the moment the chat ends.
- A kick ends a member's chats at once, as Leave does, and the other
  side gets the 24-hour letter chance. Before 2026-12-08 a kick, Leave
  and a ban kept the chats waiting for the grace period, like a dropped
  connection (review note 23).
- A ban ends the chats at once with no letter chance, and takes back
  every letter chance either side still had from an earlier chat, so a
  short ban never leaves one to use once it ends (review note 22). A ban
  also deletes the letters they wrote that have not arrived, and the
  server refuses a letter from anyone banned.
- A person who stepped away from an open chat (in the grace period) is
  still refused with "they stepped away for a moment", as before.
