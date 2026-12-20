# Drift: HTTP and WebSocket API

All request and response bodies are JSON. Every error looks like
`{"error": "<message>"}`, with a status code that matches the problem. If
something breaks inside the server, it returns `500` with a general message.

Calls that need a login send `Authorization: Bearer <token>`. A token lasts
24 hours. The server cancels (revokes) a token at once when the person is
banned, presses Leave (`POST /auth/logout`), changes their password, turns
on two-step sign-in or deletes their account, or, for a guest, when someone
else takes their name (see 1). A request with a revoked guest token gets `401` with the message
"that name belongs to a member, pick another" when a member now owns the
name (a member signed up with it, or signed in and took it back), or
"someone took your name while you were away, pick another" when a newer
guest took it. Any other
revoked token gets "session ended, please join again". So does every
token of a deleted account, even one made after the delete, until its
owner signs in to keep it (see DELETE /me).

The web client keeps the token and the card in `localStorage`. So if you
close the tab and come back within 24 hours, you are still logged in.
After that, the page offers "Continue as <name>". For each account it
also keeps past private chats (up to 30, with the last 100 messages of
each, shown for 7 days), received letters (30), nicknames, blocked people
and opened view-once photos. It keeps the device id and the sound and
photo settings too, and in `sessionStorage` the tab and the open chat,
for a reload. `web/core/keys.js` lists every key. The saved card has the
account id, so when another account signs in after a guest, the page
removes what it kept for that guest (all but the faces in the browser's
cache, below): nobody can be that guest again, as a guest has no
password and its token is gone from the browser. A member's keys stay
(review note 29). Tabs share that one login. When another account signs
in, or makes a card, in one tab, every other tab still holding an older
account ends its session ("Another tab is now using a different
account."), and only the account the saved card names writes what the
browser keeps, so nothing of an earlier guest comes back. A tab whose
session ends removes the saved login only while it is its own. The page
drops the saved login only when the server refuses it (`401`); a refused
network (`403`: a VPN, a banned network) keeps it, with Try again, since
a guest has no other way back. Try again, like a reload, resumes the
login saved in the browser at that moment. Leave, and deleting the
account, remove all of it from the browser, for every account kept
there, except the device id and the settings, and call
`POST /auth/logout`. Leave does not wait for that call; if it fails, the
token still runs out within 24 hours. The browser's cache also keeps a
face for everyone the page drew, with the name in its address
(`/avatar/v3/...`), so every answer to `POST /auth/logout`, even a
refusal (the page leaves anyway), and the `204` of `DELETE /me` carry
`Clear-Site-Data: "cache"`. A refused delete does not, since the person
is still signed in. The browser then empties Drift's cache, where it
supports the header.
Only the cache: `localStorage` keeps the device id.

Every answer to a signed-in call, and every sign-in answer, has
`Cache-Control: no-store`, so no cache keeps a token or an email.

---

## 1. Joining

The server refuses some networks with `403`: VPNs, proxies, Tor exits and
hosting providers. This applies to every way in (guest, register, login) and
to every later request with a token. `BLOCK_ANONYMIZERS` turns this on. The
lists are in `internal/anonymizer` and are updated daily. iCloud Private
Relay is allowed. The server never checks local and private addresses.

### GET /auth/challenge → 200
`{ "challenge": "...", "difficulty": 20, "expires": 1800000600 }`

This is a small puzzle (a signed proof of work) for one sign-up. It makes
mass sign-ups slow for bots. The browser must find a decimal `nonce` so that
SHA-256(`challenge + ":" + nonce`) starts with `difficulty` zero bits. The
browser solves it in `web/pow-worker.js` while the person fills in the form.
The server accepts each challenge once, for 10 minutes. With
`POW_DIFFICULTY=0` the challenge is empty and no proof is needed.

During a sign-up surge the puzzle gets harder. The server counts sign-up
attempts across the whole site over the last 10 minutes. Past 50, each
doubling adds one bit (twice the work), up to 22 bits (4 times the normal
work; the normal work is 20 bits since 2026-12-20, about 2 seconds on a
phone, and was 18). So a thousand bots from many clean addresses still pay more for
every card (`internal/auth/surge.go`).

### POST /auth/guest → 201
Creates a profile card for one visit. No email, no password.

```json
{ "name": "rahul", "gender": "male", "age": 24, "tags": ["night owl", "cricket"],
  "about": "cannot sleep, can talk", "location": "Delhi",
  "accept_terms": true, "proof": { "challenge": "...", "nonce": "143218" }, "website": "",
  "automated": false }
```

- `accept_terms` must be true. The server stores which terms version the
  user agreed to, and when (see `user.TermsVersion`).
- `proof` must solve a new, unused challenge.
- `website` is a hidden field that people never see. Only bots fill it in.
  If it has any text, the sign-up is refused.
- `automated` is what the page found when it looked for signs that a
  program drives the browser (`web/session/automation.js`). One sure sign
  is enough: `navigator.webdriver`, a headless name, what Selenium and the
  like leave behind, no language at all, a screen of no size. Weak signs,
  which a few real browsers show too, count only two together: an 800 by
  600 screen (the headless default), a window with no outer size, a
  phone's name with no touch screen, a page that is exactly the whole
  screen on a desktop. With `BLOCK_AUTOMATED` on (the default), a sign-up that says
  `true`, or whose `User-Agent` names a headless or automation browser, is
  refused with the same 400 as a bad proof ("the human check failed"), so
  a bot cannot tell which check caught it. This stops the cheap bots that
  drive a real browser to solve the puzzle for them. A careful bot hides
  these signs, so the puzzle and the limits per network still matter. Leave
  out or `false` otherwise.

Each failure returns `400` with a message to show to the user.

| Field | Rule |
|---|---|
| name | 2–32 of `A-Z a-z 0-9 . _ -`. No spaces and no other letters or signs: a name is easy to @mention and cannot copy someone with look-alike letters. Spaces around it are dropped. Staff words (admin, moderator, ...) are reserved anywhere in a name. So are the words that call a room (see Calling the room), as the whole name: any, all, anyone, anybody, everyone, everybody, here, channel and room, also written with look-alikes (`4ll`, `Every.one`). A capital I, a lower-case l and the digit 1 look alike, so each of them may stand for an i or an l, in each place on its own: `AII`, `channeI`, `OfficiaI`, `Officia1`, `ADMlN` and `Offic1aI` (1 for i, I for l) are refused, and so is `ALI`, which reads as `ALl`, that is `all`. A lower-case i has its dot and a capital L its foot, so neither is a stroke: `Ali` and `admLn` are free. `Sally` and `Al1ce` are free too. Two names are the same name when their letters look the same: case and accents aside, i and l read as one stroke (a capital I and a lower-case l are the same shape in Drift's font), and dots, dashes and underscores do not count. So `Bill`, `BiII` and `b.ill` are one name, and so are `Maya` and `Maya_` (`text.NameLook`, F186). Nothing else counts: `N0va` and `Nova` are two names, and so are `Bi11` and `Bill`, and `Ernma` and `Emma`. Every check below compares names this way. If someone here already uses the name, the server returns `409` "someone here is using that name". That is anyone online, and anyone whose connection dropped less than `REJOIN_GRACE` ago (10 minutes) after a visit of at least `NAME_HOLD_AFTER` (1 minute), since they may still come back. A shorter visit holds no name of its own: if it began while the name was held, its drop keeps that hold only until it would have ended anyway. So a reload keeps the name, but connecting for a moment again and again cannot keep it. Leave, a new password, a deleted account, a kick or a ban end this hold at once. A member's name is theirs while the account exists, deleted or not, online or not: a guest who asks for it gets `409`, "someone here is using that name" while the member is here or their name is held, and "that name belongs to a member" otherwise (review note 65). A guest name becomes free once its owner is gone. The next guest or member who takes it revokes the old owner's token, and the old owner leaves at once. A member who signs in takes their name back the same way from a guest still using it, one who joined before members' names were kept (see login). A guest keeps a name across devices by saving the card (`POST /auth/upgrade`) |
| gender | male, female, non-binary, femboy, other, couple |
| age | 18–99 |
| tags | "Here to": up to 3 tags of your own choice. Each is 1-20 letters, numbers, spaces, `_` or `-`, in any script. Duplicates (ignoring case) are removed. Optional |
| about | up to 140 characters |
| location | optional, up to 40 characters ("Mumbai", "St. John's, NL") |

All text goes through the live word filter. If a name or tag matches it,
the server rejects it. In about and location, the server hides the word
with stars (masks it). If the word is a blocked word, the server rejects it.

Response: `{ "token": "...", "user": Self }`

### POST /auth/register → 201
Takes the same fields as guest sign-up (including `accept_terms`, `proof`,
`website`), plus `email` and `password` (8–72 bytes). Member names are
unique. Returns `Self`. After this, the member logs in.

The email must be at a mainstream provider: Gmail, Outlook (and Hotmail,
Live, MSN), Yahoo, iCloud or AOL (`internal/auth/email.go` has the list).
Any other domain gets `400` "use an email from Gmail, Outlook, Yahoo,
iCloud or AOL". Upgrade (`/auth/upgrade`) has the same rule. Sign-in does
not check it, so older accounts still work. `EXTRA_EMAIL_DOMAINS` adds
domains for a test server.

Register, guest sign-up and upgrade share one limit: 5 new profiles per network per
10 minutes (`SIGNUPS_PER_NETWORK`, 1 to 10000; raise it only on a test
server). After that, the server returns `429`. A new account (register
or upgrade) also has a tighter limit: 3 per network per day ("too many new
accounts from your network today, try again tomorrow"). Guests come and go,
but an account is kept, so a bot farm on one clean network stops at 3.
A network is one address on IPv4, and one /64 on IPv6: a home line or a
server gets a whole /64 and can send from any address in it (review
note 79). Bans and the address kept with an account stay the whole
address.

The email of a banned account that was erased for good while its ban
ran cannot sign up again until the ban ends: register and upgrade answer
`403` "you are banned" (see DELETE /me, review note 64). They ask only
after the limits above, so each answer uses one of the network's 3
accounts for the day.

If the email already has an account, register says so ("email already
registered"). If its owner deleted that account, register and upgrade say
"this email belongs to an account that was deleted. Sign in with it to
bring the account back" instead (review note 55). This tells a stranger that the email has an account. We accept
this risk: there is no email check, so a vague message would confuse real
people, and the limit above keeps anyone from testing many emails from
one network.

### POST /auth/login → 200
`{ "email": "...", "password": "...", "accept_terms": true, "code": "123456", "restore": false }` → `{ "token": "...", "user": Self }`

`code` is only for staff who turned two-step sign-in on. Without it, a
right password gets `401` with `"code": "code_needed"`, and the card shows
a code box. A wrong or already-used code gets `401`. A code is checked only
after the password, and each code works once.

`restore` is for an account its owner deleted (see DELETE /me). Once the
password, a ban and a staff code have been checked, such an account gets
`403` with `"code": "account_deleted"` and `"at"`, when it was deleted
(RFC 3339). With `DELETED_ACCOUNT_DAYS` set it also has `"erase_at"`, when
the account is erased for good (`at` plus that many days); while the
setting is 0, `erase_at` is left out. The card says "You deleted this
account on <date>.", then "It is erased for good on <date>." when
`erase_at` came, and offers
Keep my account, which signs in again with `"restore": true`: the account
is switched back on, the audit log gets `restore_account`, and the answer
is a normal sign-in. A wrong password still gets only "invalid
credentials", so a stranger learns nothing. Staff whose two-step sign-in
is on type a fresh code for the second try, since each code works once.
Staff without it come back with the password alone, and their staff tools
stay locked until it is on (`STAFF_TWO_STEP`).

`accept_terms` is required. So a member who joined before the current terms
must agree to them the next time they sign in.

A member who signs in takes their name back from any guest using it (a
guest who joined before members' names were kept): that guest's tokens are
revoked, they leave at once, their chats end, and their next request gets
`401` "that name belongs to a member, pick another" (review note 65).

The limit is 3 attempts per email and 6 per network (one IPv4 address,
or one IPv6 /64, as for sign-up) in 10 minutes. A right password gives
its attempt back, so only wrong ones use the limit up. After that, the
server returns `429`. This happens even with the right password,
until the 10 minutes end.

### POST /auth/upgrade → 200
Needs a guest's login. Body: `{ "email": "...", "password": "..." }`, with
the same rules as register (a valid email; a password of 8–72 bytes). It
turns the guest into a member and keeps everything: the same user id,
name, card, settings and open chats. The answer is `Self`, like register,
now with `"kind": "member"` and the email. The token keeps working (a
token names the account, not the kind), so there is no new token. Everyone
online gets a `presence` `update` with the member flag. Any other guest
using the name loses their login and leaves at once, as at register.

Errors: `409` "you already have an account" (already a member), `409`
"email already registered" (the same as register, with the same words for
a deleted account's email), `409` "that name
belongs to a member" (a guest who took a member's name before members'
names were kept cannot keep it), `403` "you are banned" (the email of a
banned account erased while its ban ran, see register), `400` a bad email or password, `429` the shared sign-up limit
below (upgrades count in it too), `404` "user not found" (the account was
deleted while the request ran; nothing changes).

### POST /me/password → 200
Needs a member's login. Body: `{ "old_password": "...", "new_password": "..." }`.
The new password follows the register rule (8–72 bytes). On success the
server cancels every token the account has and closes its live
connection, then answers like login: `{ "token": "...", "user": Self }`.
Save the new token and reconnect with it.

Errors: `403` "only members have a password" (a guest), `403` "your
current password is not right", `400` a bad new password, `429` too many
tries (the same per-email limit as login: 3 wrong in 10 minutes), `404` "user
not found" (the account was deleted while the request ran; nothing
changes, and no token is made).

### DELETE /me → 204
Needs a login, guest or member. Body: `{ "name": "..." }`, the account's
own name typed again (case and spaces at the ends do not matter). The
account is switched off, not removed, so its owner can bring it back by
signing in (see login; docs/account-deletion.md). In one transaction the
server sets `deleted_at`, cancels every token, deletes the account's
images and voice notes (rows and files) except those a report still
needs (below), deletes every letter to or from it, and writes
`delete_account` to the moderation log. Then the hub closes
the live connection, ends every open chat, knock and Leave and block
waiting for Undo at once for the other side (`door_closed` "left", with
no `letter_until` and no wait for a rejoin), and forgets the account's
lines in the rooms' recent history; after a restart the history skips
them too. Everyone online sees a `leave`. The `204` has
`Clear-Site-Data: "cache"` (see the top); an error does not.

Images and voice notes that an open report still needs are kept, so a
reported person cannot wipe the evidence by deleting and then keeping
the account. These are the image a report names, the image in a message
a report names, and the original or blurred copy linked to either. Every
other image is deleted, also one already taken down that no open report
needs, such as a blurred copy a moderator removed and the original
behind it. The kept ones are taken down, as reports hide an image: any
files they still have move where nothing serves them, staff still open
them at `/media/own`, and the owner and the people they were sent to get
`403` "this image was removed", also after Keep my account. A
moderator's Remove deletes their files. Dismissing the reports on such
an image leaves it down while the account is deleted, also when the
delete happens during the dismissal, and brings it back once the owner
has kept it. The original or copy linked to it, and an image kept for a
report on its message, stay down. The final erase deletes them with the
account.

A request that passed the login check just before the delete and finishes
after it changes nothing: an upload (photo, blurred copy, voice note or
GIF import) gets `404` "user not found" and its files are removed, and so
does a new password or Save my card.

Kept with the switched-off row: the card and settings, blocks, room
choices, the staff two-step secret, karma, device signals, reports, room
messages (for reports, until the data retention) and the moderation log.
The email stays taken: register or upgrade with it says to sign in
instead. Nobody else can take the name, not even a guest. A deleted
account gets and sends no letters, leaves `GET /admin/staff`, and is not
counted in the overview's members. It can come back, so moderators
still act on its reports: Remove message, Remove photo or voice note (the
image is kept, above) and the bans work. Its report cards say "Deleted by
its owner on <date>." and leave out Mute and Kick, which do nothing while
it is switched off. The retention job
erases it for good `DELETED_ACCOUNT_DAYS` days after the delete (365 by
default, the owner set 365 days on 2026-12-10; 0 never erases it). The page is told, so its words never
promise more: hello's `keep_deleted_days`, and the `account_deleted`
answer's `erase_at` (see login). The erase removes the row with all that
hangs on it, kept images included. A ban still running outlives it in a
smaller form: a keyed hash of the email (the same hash whatever its case),
until the ban ends, so register and upgrade refuse that email, and a ban on
the network the account signed up from, for at most 7 days, as networks
are shared (review note 64). A network ban already longer stays longer. The
network ban counts within a minute, when the server next reads the bans. The reports about it stay, with their
evidence, and so does the moderation log, with its name, except on its
own `delete_account` and `restore_account` rows, which lose the name.
The page offers Delete to members only; a
guest deleted through the API is switched off the same way, and the guest
sweep removes it later.

Errors: `400` "type your name exactly to delete your account".

### POST /auth/logout → 204
Needs a login. Cancels every token the account has, on every device, and
closes its live connection. A second call with the same token gets `401`.
Every answer has `Clear-Site-Data: "cache"` (see the top).

### GET /me → 200, PATCH /me → 200
PATCH can change only these fields: `tags`, `about`, `location`, `photo_id`
and the settings below. `photo_id` is an image you uploaded; `null` removes
it. Fields you do not send keep their value. Name, age and gender cannot
change during the visit. Only members can set a photo. Guests get `403`, and
others always see their face instead. Everyone online receives a `presence`
update. Taking a tag off works at once: the server takes you out of that
tag's room and sends you `places`, whose `tag_rooms` no longer has it. A
tag you add gets its room at the next connect.

| Setting | Values | Effect |
|---|---|---|
| knocks_from | anyone (default), members, women, men, nobody | Who can start a private chat with you. `women` lets in only people whose stored gender is female, `men` only male. The server checks the gender given at sign-up, also when the knocker hides it. Everyone else (non-binary, femboy, other, couple) is refused under both |
| hide_gender | true, false | Cards that strangers see do not include `gender`. People you talk to still see it |
| hide_city | true, false (default) | Your card leaves out `city`, and the server does not put you in your city's room: only your country's room. Turning it on works at once: the server takes you out of your city's room and sends you `places` without it, also when that room is closed at the time. Turning it off puts you back in at the next connect |
| city | a city name from `GET /cities`, or `""` | The city you picked for yourself, in place of the one guessed from your address. It must be a city of the country your address is in, or the answer is 400: you can move yourself inside your country and never out of it. `""` goes back to the guess. It takes effect when your socket next connects (the page reconnects at once), and holds only while you are in that country |
| read_receipts | true (default), false | Read receipts, both ways: off, you send no `seen` and get none. Stored as `no_receipts` so older accounts have them on |

### Card and Self
A Card is what other people see about you. Self is what you see about
yourself.

```json
{
  "id": 7, "kind": "guest", "role": "user",
  "name": "rahul", "gender": "male", "age": 24, "tags": ["night owl", "cricket"],
  "about": "...", "location": "Delhi",
  "country": "IN", "city": "Mumbai",
  "has_photo": true,
  "online_since": 1791490000
}
```
- There is no face address: the client draws the face from `name` and
  `gender` (`GET /avatar/v3/{gender}/{name}`, section 2b; `unset` when the
  gender is hidden).
- `country` is a two-letter code (ISO 3166-1 alpha-2). The server finds it
  from the visitor's IP at sign-up. It is empty when unknown. Show it as an
  SVG flag, not an emoji.
- `city` is the name of the person's city room, the same as the city
  entry in their own `hello.places`. The server finds it from the address
  each socket connects from and never stores it. It is missing when
  unknown, or when the person turns on `hide_city`.
- `gender` is missing when the person hides it from strangers. It comes in
  the `door` event once a chat opens. Clients colour names by gender only
  inside an open chat. This way nobody can search the room for women.
- Clients draw a halo round the face from `gender`: blue for male, pink
  for female, none for other genders or when `gender` is missing.
- `knocks_from` is `members`, `women`, `men` or `nobody` when the person
  limits who can knock. It is missing when anyone can. Clients turn off
  Knock and say why ("Not taking knocks", "Takes knocks from members",
  "Takes knocks from women"), so nobody writes a knock that will be turned
  away.
- `role` is `user`, `moderator` or `admin`. Clients show a moderator's or
  admin's name in the staff colour (lime, `--staff`) everywhere, with a
  shield and the word "Moderator" or "Admin" next to it. The staff colour
  replaces the gender colour. While `STAFF_TWO_STEP` is on, staff whose
  two-step sign-in is not on yet show as `user` in every card other
  people get (their own `Self` and the admin's staff list keep the real
  role): they cannot use staff powers yet, so they must not look like
  staff. The badge comes with the first connect after it is on.
- A Card never includes a photo. Everyone is shown as their face.
  `has_photo` says that a member has a photo. `photo_url` appears in `Self`,
  and in a `closer` event once both people choose to get closer. With it
  comes `photo_id`, the photo's image id, so the viewer can report the
  photo (`target_type: media`).
- `Self` also includes `knocks_from` (always, `anyone` too), `hide_gender`
  and `hide_city`. `Self.city` is your own city even when `hide_city` is
  on, so the settings screen can name what it hides. `GET /me` and
  `PATCH /me` include it while you are connected.
- `Self` also says where the city came from: `city_country` (the country
  you may pick a city in, absent when the server cannot place you),
  `city_picked` (true when `city` is your own pick and not the guess) and
  `city_was` (a city you picked that does not hold because you are in
  another country now).

### GET /cities?q=pu → 200

The cities you may pick, for the City row on My card. Signed in only.
Answer: `{country_name, cities}`: your country by name (from your
address, `""` when unknown) and up to 6 of its cities whose name starts
with `q`, case and accents aside, the biggest first. An empty `q` gives
the biggest cities. Another country's cities are never listed. The list
is every city of more than 15,000 people (GeoNames, see
`internal/cities/NOTICE`).

---

## 2. Images

### POST /media/upload → 201
Send `multipart/form-data` with one field, `image`. It must be JPEG, PNG,
GIF or WebP, up to 10 MB, and at most 40 megapixels. The server re-encodes
the image (saves it again as a new file). This removes EXIF and GPS data.
If a phone photo's EXIF says to turn it, the server turns it first, so it
shows the right way up.

```json
{ "id": 12, "url": "/media/own/12/full", "thumb_url": "/media/own/12/thumb",
  "width": 1280, "height": 960 }
```
Errors: 413 too large, 415 not an image, 403 a banned image, 429 more than
30 uploads in 10 minutes (an admin has no rate limits anywhere: messages,
knocks, calls, uploads, GIFs, reports; an admin's first private line
opens the chat with no knock; and a report against an admin is
refused with 403), 404 "user not found" when the account was
deleted while the upload ran (nothing is kept; the same for every upload
below). A 415 for a HEIC photo says "HEIC photos are not
supported yet. Choose a JPEG or PNG." A 415 for a moving (animated) WebP
says "Moving WebP images are not supported. Send it as a GIF."

"Too large" also covers images that would take too much memory to open,
even when the file is small. A progressive JPEG counts about 4 bytes more
per pixel for each colour channel, so a colour progressive JPEG can be at
most about 10 megapixels (about 17 for a normal phone photo's colour
layout).

An animated GIF (two or more frames) stays animated. The server re-encodes
it as a GIF. It keeps only the frames, colour palettes and timing; it drops
comments and extra bytes at the end. The response adds `"animated": true`.
Some animated GIFs become a still JPEG of the first frame: those over 1280
px on a side, over 600 frames, or over 64 megapixels when you add up all
frames. You can send an image you uploaded before again (by `media_id`).

**No image has a public URL.** Every image request needs
`Authorization: Bearer`. Every response has
`Cache-Control: no-store, private`. To show an image, fetch it and draw the
bytes. An `<img src>` cannot send the token. If the viewer is not the owner,
the server adds a faint mark across the image (a watermark). The mark
repeats the viewer's name, account id and the time. Animated GIFs do not
get the mark. We cannot block screenshots, but the mark shows who leaked an
image.

### POST /media/{id}/blurred → 201
A multipart upload with one `image` part: a copy of one of your photos that
the app blurred in the browser. The app finds faces on the device with
MediaPipe, served from this server at `/vendor/mediapipe/` (`make
mediapipe`), so the photo never goes to a face service. The copy points
at the original, which only you and staff can open; blurring a copy again
starts from the original. It must be the same size as the original's full
image. It counts as one upload. The response is the same as an upload
response.

Errors: 403 not yours or removed, 415 a GIF, 400 a different size.

### POST /media/voice → 201
Uploads a voice note: a multipart form with `duration_ms` (the recorder's
measure) and then a `voice` file, Opus in WebM (Chrome, Firefox, Android)
or MP4 (Safari), at most 640 KB. With ffmpeg (`VOICE_FFMPEG`, default
`ffmpeg`) the server re-encodes it to mono Opus at 24 kbit/s in WebM,
speech settings, low rumble and hiss cut, every tag dropped, cut at 60
seconds, and measures its length itself; a file ffmpeg cannot decode is
refused. Without ffmpeg it is stored as recorded and `duration_ms` must be
1 to 60,000. It counts as an upload (the same limit as photos).

```json
{ "id": 9, "url": "/media/own/9/full", "voice": true, "duration_ms": 4200 }
```

It is sent like a photo: `media_id` in a `dm` (a room takes no voice notes), with `view_once`
to make it play once. A message's `image` then has `voice: true` and
`duration_ms`, and no `thumb_url`. Voice notes follow the photo rules:
only after both people choose to get closer in a private chat, and
reported, hidden and removed the same way. They are not watermarked.

Errors: 415 not a recording, 413 longer than 60 seconds (or over the
size), 400 no recording.

Blur happens only in the browser: there is no server blur. A browser that
cannot run the detector says so, and nothing unblurred is sent instead.

### GET /media/own/{id}/{full|thumb|original} → 200
Your own image, without a mark. `original` is the photo behind a blurred
copy. One that is taken down (by reports, by a moderator, or kept for a
report when you deleted your account) gets `403` "this image was
removed". Staff can open any image, including hidden ones. While
`STAFF_TWO_STEP` is on, that waits until their two-step sign-in is on;
before that they get `404` for anyone else's image, as everyone does.
A staff copy has their name on it. The server writes each such open to
the moderation log as `view_media`. Anyone else gets `404`.

### GET /media/t/{ticket}/{full|thumb} → 200
An image someone shared. Message events and revealed profile photos include
these URLs. The ticket is signed. It names who can open it:

- a room image (a room GIF, or a photo from before rooms stopped taking photos): everyone who is signed in;
- a private chat image: the two people in the chat;
- a profile photo: the one viewer.

A message's ticket lasts as long as the message (`DATA_RETENTION`). A
profile photo's ticket lasts 24 hours, and the client gets a new one at
every reconnect. If someone forwards the URL, it opens nothing for anyone
else.

When a moderator removes the message (or reports hide it), its image no
longer opens through the message's ticket, for anyone, the sender included:
`410` ("this message was removed"). The sender can still open it at
`/media/own/{id}`. If the reports are dismissed, it opens again.

A **view-once** image (`image.once`) has no thumbnail. Each viewer can open
its `full` one time. The sender can always open their own. The first open
sends `viewed` to the sender. Any later open returns `410` ("already
opened"). An open counts once it starts, even if the download stops.

### POST /media/t/{ticket}/captured → 204
The viewer's browser saw a screenshot shortcut, PrintScreen or a print
while a private photo was on screen. This works only for private-chat
tickets, and only from the other person in that chat (otherwise `404`). The
sender gets a `captured` event
(`{ "type": "captured", "id": message id, "by": viewer }`).

### GET /gifs?q=&next=&room= → 200
Searches a GIF library. When `q` is empty, it returns trending GIFs. It
works only when the server sets `GIF_PROVIDER` (giphy; Tenor
shut its API down on 2026-06-30) and `GIF_API_KEY`. Otherwise it returns `404`. Each
person can search 60 times a minute.

`room=1` asks for GIFs a public room may show. A private chat gets the
library's rating r and milder. A room gets pg-13 and milder, because
everyone in a room sees the GIF without asking for it.
```json
{ "results": [{ "id": "abc", "title": "...", "preview_url": "https://media.giphy.com/...", "width": 200, "height": 150 }],
  "next": "24", "provider": "giphy" }
```
Show the provider's name and logo (attribution) in the picker. The page
opens the picker from GIF, the third button beside a close chat's message
box (docs/design/tonight/gifs.html); after a `404` the GIF button goes.

### POST /gifs/import → 201
`{ "id": "abc", "room": false }`

With `"room": true` the server asks the library for the GIF's rating and
refuses one rated above pg-13, or with no rating, with `403` "that GIF
is not for rooms; send it in a private chat". A GIF imported this way is
the only kind of file a room takes (see the `chat` command).

The server downloads that GIF from the library's own media servers. It
stores it as your upload, with the same size limits and response as
`POST /media/upload`, but its own rate: 30 GIFs per 10 minutes, apart
from the 6 photo uploads. Send it with its `media_id` like any image. A
moving library GIF is public art, so its chat `image` has
`"library": true` and the page plays it openly; a GIF from someone's own
gallery stays a private photo.

### Sending a photo again
No new endpoint. A person may send a `media_id` they own in as many `dm`
commands as they like; the server checks the owner each time
(`NOT_OWNER` otherwise). The page uses this for "Send to someone else",
which sends one photo to up to 5 other close chats, each a `dm` of its
own.

The page also keeps the photos a person sent in the browser (IndexedDB
database `drift-gallery`, store `photos`, newest 24 for each account).
The server never sees this gallery. A photo picked from it goes through
`POST /media/upload` again, like a new photo. Leave Drift empties it. See
docs/private-images.md, "My gallery, on the device".

### How long images are kept
The retention job deletes a photo, voice note or GIF, rows and files, once
it was uploaded or last sent more than `DATA_RETENTION` ago (7 days by
default). So an image sent again stays until `DATA_RETENTION` after that
send. The job runs every `JANITOR_INTERVAL` (10 minutes) and deletes the
oldest first, 1,000 at a time. These stay:

- a card photo, while it is on a card;
- an image an open report still needs: the image a report names, the
  image in a message a report names, and the original or blurred copy
  linked to either;
- an image that is taken down, by reports or by a moderator, or kept for a
  report when its owner deleted the account (see DELETE /me).

Deleting an original deletes its blurred copies. So an original also stays
while a copy of it is a card photo, or was made or sent less than
`DATA_RETENTION` ago. A copy that is taken down does not keep its
original: it goes with it. A guest's images go with the guest, and a
deleted account's images go when it is deleted (DELETE /me).

---

## 2b. Faces

Every name has a face: a bust with an animal mask
(`GET /avatar/v3/{gender}/{name}`, SVG; `unset` for a hidden gender), made
from the card's name and gender. The same name always gives the same face.
Case, spacing and characters that look alike do not matter. Because of
this, the server stores nothing. Responses are cached for a year. The
`/faces` page uses it too: you type a name, pick a gender, and see the face.

Some V3 faces are rare. The name decides it, like everything else about the
face. A rare face keeps its animal, shape and colours, and gets a finish on
top:

| Finish | How often | Look |
|---|---|---|
| Gilded | 1 in 10 | gold edge and gold inlays |
| Pearl | 1 in 25 | a pale, shiny mask with a white-gold edge |
| Obsidian | 1 in 100 | a dark mask with a glowing edge in the gender colour |

Nothing else shows the rarity: no badge, no label. You see it in the face.

The older faces (V1 pixel animals and V2 society marks, with
`/avatar/rules` and `/avatar/parts`) were removed on 2026-12-10; their
links now answer `404`. They live on in the `drift-pixel` branch.

---

### A moderator's decision reaches same-browser copies

An automatic ban on the same browser copies the ban it matched, and
remembers whose ban that was (`banned_devices.source_user_id`). A
moderator's later ban of that account, shorter or longer, gives the
copies the same end, and an Unban drops them, so the browser is not
banned again through a copy (review note 78, finding F125). A browser on
the list stays banned while its ban runs even for an account a moderator
unbanned: a shared browser is taken to be one person (note 76, the
owner's decision).

### Slowing down after a ban

A new account keeps a keyed hash of the network it was made on (the
address on IPv4, the /64 on IPv6), in `users.net_hash`. A ban, by a
moderator or automatic, watches that network for 7 days
(`watched_networks`, internal/moderation NetworkWatch). While it is
watched, `GET /auth/challenge` from there is 4 bits harder (16 times the
work), and a new account made there cannot knock or send photos for its
first 30 minutes: it gets `FORBIDDEN` "new accounts from this network can
knock and send photos after 30 minutes". Text in a chat someone else
opened still goes. This works whatever way a banned person got around
the ban, and ends, as networks are shared (finding F123).

## 3. WebSocket: GET /ws?token=...&wire=3&device=...&print=...&parts=...

### Wire version

The socket's format has a version number (`wire.Version`, now 3). It
goes up by one whenever a frame the page already reads changes shape.
A new frame, a new field or a new command needs no new number: readers
skip what they do not know.

- The page says which version it reads when it connects: `wire=3`.
- The server says its version in `hello`, as `wire`.
- The page has the same number in its code (`web/core/wire.js`). A page
  that reads a lower one in `hello` loads itself again, once for each
  version. So a tab left open across a deploy gets the new code. A
  browser that blocks storage cannot remember that it tried, so there
  the page stays up.
- A page that connects with no `wire`, or with another number, was
  loaded before the format changed. It could not read one frame. The
  server upgrades it, sends one text message it can read,
  `{"type":"notice","code":"reload","text":"Drift was updated. Reload this page to keep chatting."}`,
  and closes the socket. That page never joins: nobody sees it online.

History: 2 (2026-12-20) made presence notices and history lines short
JSON arrays. 3 (2026-12-20) made every frame protobuf.

`device`, `print` and `parts` are optional device signals (internal/device):
`device` is a random id the browser keeps (16 to 64 letters, digits or
`-`) in local storage, IndexedDB and a cookie, putting it back wherever
it went missing (F121); `print` a 64-digit hex SHA-256 of coarse traits,
never the pixel ratio, which page zoom changes (F120); `parts` the same
traits in three groups (screen, locale, hardware), three such hashes
joined by `.`. The parts also hold traits the print never had (F124):
the screen space the taskbar leaves, the calendar and number system,
and a few maths results the engine rounds its own way. Two parts of three shared with a banned account list it
for a moderator as `parts`; parts alone never ban (F122). A fourth hash
may follow the three: the render print (F129), a hash of how the browser
draws a hidden canvas picture, the graphics chip and limits WebGL
reports, how it renders a short tone offline (nothing plays), and which
of a list of common fonts are installed. A page's first socket waits up
to 1.5 seconds for it. Alone it lists the account for a moderator as
`render`. The server stores
only keyed hashes of them and ignores values of the wrong shape. A ban
keeps the banned account's device hashes, with its network's, until it
ends; an unban drops them, and also keeps a similar device (`print`) from
ever banning that account on arrival again (review note 31). The same
`device` still does, while the ban it matches runs. Device rows not seen for the data retention are
deleted.

Before the upgrade, a strong match against a running ban bans the account
at once and answers `403` ("you are banned"): the same `device`; the same
`print` from the banned account's network; or the same render print with
two of the three parts, from any network (the owner's decision, F129;
it is banned like a `print` match: at most 7 days, listed for a
moderator, and never again after a moderator's unban). The same `device` gets a ban
that ends with the old one. The same `print` from that network counts
only in the first 7 days of the ban (or until it ends, if sooner), since
two people with the same phone model can share one address; after that
it is only listed, like a match from another network. Its ban lasts at
most 7 days, like a network ban, and starts no 7 days of its own, so a
chain of look-alikes cannot stretch the first; it is listed in `GET /admin/evasion` so a
moderator can make it longer. A ban on the same `device` keeps the 7 days
of the ban it matched, and none if that had none, so coming back on the
same browser, one's own or a look-alike's, never starts them again; only
a moderator's ban does. Such a ban is a copy, and remembers whose ban it
copied: a moderator who later shortens or lifts that ban gives the copy
the same end, or drops it (review note 78, F125). The audit log records it as automatic (no
actor), and the account's own devices join the list, so the next account
is caught too. As with any
ban, its letters that have not arrived are deleted. If that delete
fails, the ban still stands, and the retention job deletes them on its
next run (every `JANITOR_INTERVAL`, 10 minutes). Until then they are
held back while the ban runs; a ban that ends or is lifted before that
run lets them through (review note 41). Staff are
never banned this way, once their two-step sign-in is on while
`STAFF_TWO_STEP` is on (see Two-step sign-in for staff). A `print` match from another network bans no one; it
is listed for moderators (`GET /admin/evasion`).

When the server is too busy to take more people (its sender is a second or
more behind), it answers the upgrade with `503` and a `Retry-After` of 2 to
6 seconds, instead of taking you in and slowing everyone down. Try again
after that, with some randomness, so a crowd does not all come back at once.

### The format: protobuf

Everything on the socket is protobuf, in binary WebSocket messages. The
HTTP API stays JSON. The schema is one Go file, `internal/wire/schema.go`.
Two files are generated from it with `go generate ./internal/wire`:
`proto/drift.proto`, for any protobuf tool; `web/core/wire_schema.js`,
the schema as a table, which the page writes commands with; and
`web/core/wire_reader.js`, a reader function for each message, which the
page reads frames with. A test fails when any of them is out of date.

**Server to client.** One WebSocket message is one `Batch` message. Each
frame in it is one field: the field number says which frame it is, and
the field's bytes are that frame's message. So frames that wait for the
same client go out together with nothing between them, and a busy room
costs one write, not hundreds. A reader walks the fields in order and
skips a number it does not know.

| No. | type | No. | type | No. | type |
|---|---|---|---|---|---|
| 1 | `chat` | 9 | `dm` | 17 | `letter` |
| 2 | `presence` | 10 | `door` | 18 | `letter_sent` |
| 3 | `people` | 11 | `door_closed` | 19 | `viewed` |
| 4 | `hello` | 12 | `closer` | 20 | `captured` |
| 5 | `rooms` | 13 | `call` | 21 | `removed` |
| 6 | `places` | 14 | `link` | 22 | `notice` |
| 7 | `room_people` | 15 | `direct` | 23 | `error` |
| 8 | `history` | 16 | `seen` | 24 | `awake` |

**Client to server.** One WebSocket message is one `Command` message.
Its `type` is a number: 1 hidden, 2 join, 3 leave, 4 chat, 5 dm,
6 letter, 7 call, 8 link, 9 seen, 10 block, 11 unblock, 12 closer,
13 decline, 14 leave_chat. The other fields are `hidden` 2, `room_id` 3,
`to` 4, `user_id` 5, `content` 6, `media_id` 7, `view_once` 8,
`confirm` 9, `undo` 10, `call` 11, `signal` 12, `message_id` 13,
`reply_to` 14. Text must be UTF-8, or the command is refused.

The tables below name each frame's fields by the names in the schema.
Ids and counts are `uint64`, times are `sint64` (Unix seconds), lists of
ids are packed. As in proto3, a field with an empty value (0, "", false)
is not sent. A reader fills in the empty value for the fields the tables
do not mark with `?`, so a handler always finds them. An optional field
that was set on purpose is sent even when empty (a member's blank
`email`, the `ids` of an empty room).

The page reads frames into plain objects with the same names
(`web/core/wire_reader.js`), so the handlers read `f.room_id`, `f.you.name`
and so on. The Go client for bots and tests does the same
(`internal/botclient`). Both readers are tested against one file of the
server's real bytes (`internal/chat/testdata/wire_frames.json`).

The server writes to each connection at most once per time window. After a
quiet time, the first frame goes out at once. If more frames come soon
after, the server waits until the window ends and sends them together. The
window is 40 ms when up to 2,000 people are online. After that it grows by
20 µs for each extra person, up to 200 ms at 10,000 people. This keeps the
number of writes per second the same as more people join.

The server sends `presence` frames in a batch once a second. A batch has
each person's latest change in that second, for everyone, in one message.
For example, a card edit right after a join is still sent as a `join`. A
join and then a leave is sent as just the `leave`. A `leave` can name
someone the client never saw join; ignore it. The batch also goes to the
people it is about, so you may see your own `join` or `update`; treat it
like any other card update. Your own card edits also come back to you at
once. If someone knocks before their `join` was sent, the server
sends that `join` first.

### Server → client

| type | When | Payload |
|---|---|---|
| `people` | on connect, just before `hello` | `people`: everyone online (you included; leave yourself out), each a Card message: `id, name, gender?, age, online_since?, flags, tags?, about?, location?, country?, knocks_from?, city?`; `flags` adds 1 member, 2 has a photo, 4 moderator, 8 admin, and the page turns it back into `kind`, `role` and `has_photo`; `gender` is left out when hidden. Every newcomer in the same second gets the same bytes |
| `hello` | on connect | `wire` (the version of these frames, see Wire version below), `you` (Self), `rooms` (`[{id, name}]`), `rate_limit` (`{limit, window_seconds, remaining, reset_in_seconds}`: the per-minute message limit and where you are in it, so the page warns at 3 or fewer left), `doors` (`[{with, open, knocked_by_me?, knock?{id, from, content, ts}, asked_by_me?, asked_by_them?, close?, peer?, away?, card?}]`). `doors` lists your private chats that are still open or knocking, the waiting knock, and how far you are on the reveal ladder. Once close, `peer` is the other's Card plus `photo_url` and `photo_id`. `away` means they dropped off and the chat is waiting for them; `card` is their Card, since they are not in `online`. After a reconnect, rebuild the chat state from this. `places` (`[{id, name}]`, city first, then country; only the country when `hide_city` is on) and `tag_rooms` (`[{id, name}]`, one per tag on your card) are your own rooms, and `first_room` is the room to show first: the most specific place room with 5 people in it, else the main room. Right after hello the server puts you in the rooms listed in `in` (room ids) and sends a `history` for each: do not send `join` for them. `in` is the main room, your places and tag rooms minus any you left, plus other rooms you joined: the server remembers each `join`, and each `leave` that took you out of a room (in memory, and in the `room_choices` table, so across reconnects and restarts). The main room cannot be left; a `leave` for it is ignored. `letter_to` (`[{id, name, until}]`, left out when empty; members only): people whose open chat with you ended less than 24 hours ago, whom you may still send one `letter`; `until` is the Unix second the chance ends. `busy` (`{place_id, from_utc, to_utc}`, left out when there is no data): the busiest 4 hours of the first of your `places` (city, then country) with a week of samples; `place_id` is that room's id from `places`, and the hours are UTC hours of the day (0 to 23) from `from_utc` up to, not including, `to_utc`, which may wrap past midnight (`22` to `2`). See Busy hours. `staff_ready` (`true`, left out otherwise): this connection may use staff powers, such as `@all` (see Calling the room). You are staff and, while `STAFF_TWO_STEP` is on, your two-step sign-in is on. It is worked out when you connect: a role taken away counts at once, a role given counts from the next connect. `keep_deleted_days` (a number, left out at 0): how many days a deleted account waits before it is erased for good (`DELETED_ACCOUNT_DAYS`), so the delete sheet and the note after a delete say by when signing in still brings it back. `call_ice` (`[{urls, username?, credential?}]`, left out when calls are off): voice calls are on (`CALLS=on`); the page shows the call button in close chats and gives these to `RTCPeerConnection` as its `iceServers`. TURN entries carry `CALL_TURN_USERNAME` and `CALL_TURN_CREDENTIAL` |
| `rooms` | an admin opened, renamed or closed a room | `rooms` (`[{id, name}]`): the main room and every room an admin opened, in order. Place and tag rooms are not in it; each person gets their own in `hello`. If your room is gone, the server has already taken you out of it; show another (the main room) |
| `presence` | someone joins, edits, leaves (sent in a batch each second) | `card` (a Card message, as in `people`) when someone joins (also a reconnect) or changes their card; `left` (their id) when they leave. A join and a card change read the same: store the card. The page hands its handler `{type, event: join or leave, user_id, user}`. You get your own card change too. With `staff_ready` its role is your role, so a role taken away counts at once; without it, a staff card says `user`, so keep the role from `you`. A join is 74 bytes for a usual card (164 as a JSON object, 102 as a JSON array) |
| `history` | after `join` | `room_id`, `messages`: up to 20 lines, **oldest first**, each a `chat` message as below. A line that called the room keeps its `call`, but history plays no sound and counts no badge |
| `room_people` | when you join a room, just before its `history`; then in a batch each second, right after `presence` | Who is in a room you are in, so the @ list and the mention marks name only them. `room_id`, then either `ids` (the whole list, sent when you join: who was in the room when the list was built; it may leave out you and others who joined in the same second, who then come in the next batch's `in`) or `in` and `out` (user ids that came in and went out since the last batch; an empty side is left off). Only the people in the room get it, and never for the main room, which everyone online is in. People on either side of a block never see each other in it; lifting the block sends each an `in` for the rooms they share. A `presence` `leave` means out of every room |
| `places` | your own rooms changed during the visit: you turned on `hide_city`, or took a tag off your card | `places` and `tag_rooms` (`[{id, name}]`, as in `hello`), each the whole list (`[]` when empty). Each list also has your rooms that are closed for now, because nobody was in them for 10 minutes: they are still yours, and open again with the same id. The server has already taken you out of the rooms that are gone; if one was on screen, show another (the main room) |
| `chat` | a room message | `id, room_id, sender_id, name, content?, image?, filtered?, call?, reply_to?`; `reply_to` is the id of the earlier line this one answers (see Replies); `image` is `{media_id, url, thumb_url?, once?, animated?}`; `call` is `any` or `all` when the line called the room (see Calling the room). There is no time: it is in the id, `(id >> 12)` milliseconds after 2026-01-01 UTC, and the page works out `ts` from it. `history` lists its lines in this same form |
| `dm` | a private message (the sender gets a copy too) | `id, from, to, content, image?, ts, knock?, filtered?, reply_to?` (`image` as in `chat`; `reply_to` is the id of the earlier message this one answers, never on a knock; see Replies) |
| `door` | someone answered a knock | `with`: the other person's Card, gender included |
| `door_closed` | someone declined a knock, or a chat ended: they did not come back in time, or, at once, they pressed Leave, were kicked, were banned or deleted their account (the last two with no `letter_until`) | `with`, `reason` (`declined` or `left`), `by_me?` (true for the person who declined), `letter_until?` (Unix seconds; only when an open chat between two members ended because they did not come back, pressed Leave or were kicked: you may still send them one `letter` until then, even while they are offline) |
| `closer` | either side asks to get closer | `with`, `asked_by_me?`, `asked_by_them?`, `close?`; once `close`, `peer` is the other's Card plus `photo_url` and `photo_id` |
| `seen` | the other side of a close chat read up to a message, and both have read receipts on | `from`, `message_id`, `ts` (Unix seconds). Show "Seen" under your newest message with an id up to `message_id`. Each message of yours shows one tick once the server sent you its copy, and two ticks once it is read (an id up to `message_id`). Never stored |
| `call` | the other side of a voice call took a step | `from`, `call` (ring, answer, ice, decline, end, connected, failed, retry, restart, reanswer), `signal?` (the browser's offer, answer or ICE candidate, as JSON text) |
| `direct` | the server went over, or back under, `DIRECT_CHATS_OVER` people online | `on`. While on, two close people's pages may link to each other and send their private chat over the link, not through the server (docs/design-direct-chats.md). `hello` carries the same as `direct: true` |
| `link` | the other page took a step in setting up a direct link | `from`, `call` (offer, answer, ice, end), `signal?` |
| `letter` | it is time to deliver a letter, and you are online | `id, name, content, sent_at` |
| `letter_sent` | the server saved your letter | `deliver_at` |
| `viewed` | someone opened your view-once image (the viewer's own tabs get it too) | `id` (the message), `by` |
| `removed` | a moderator removed a message | `message_id` |
| `notice` | you were muted, kicked or banned, staff acted on a report you sent, or your `@any` went out without its highlight | `code` (`muted`, `kicked`, `banned`, `report_actioned`, `any_plain`), `text, until?` |
| `error` | a command failed | `error`, `code`: INVALID, FORBIDDEN, NOT_FOUND, RATE_LIMITED, CONFLICT, UNSUPPORTED, RECONSIDER, ...; a refused `join` or `leave` also has `command` and `room_id`, so the page puts that room back and takes no other refusal for it (F128); a RATE_LIMITED message also has `retry_in`, the whole seconds until sending works again (F134) |

### Client → server

| type | Fields | Notes |
|---|---|---|
| `join` / `leave` | `room_id` | Room 1 is the main room, and it cannot be closed. The app is in several rooms at once (`hello`'s `in`) and stays in each until it leaves it. You may join the main room, the rooms an admin opened, and your own place and tag rooms (`hello`'s `places` and `tag_rooms`, or the last `places` frame's); any other room, or one that is not open, answers NOT_FOUND. A room you hid your city from, or whose tag you took off your card, is no longer yours, even after it closes and opens again. A `leave` for a room you are not in changes nothing, and is not remembered |
| `chat` | `room_id`, `content` or `media_id`, `confirm?`, `reply_to?` | You must join the room first. `reply_to` makes the line an answer to an earlier one (see Replies). A room takes words, and one kind of file: a GIF imported for a room (`POST /gifs/import` with `room`). Send it as a `chat` with `media_id` and no `content` (words with it: `INVALID` "a GIF goes on a line of its own"). Any other file (a photo, a voice note, a GIF of your own, a library GIF imported for a private chat) is refused with `UNSUPPORTED` "rooms take words and GIFs from the GIF search; send photos in a private chat". A person may send one room GIF every 30 seconds (`RATE_LIMITED` "one GIF every 30 seconds in a room; words are fine now") and never one straight after their own GIF in that room (`RATE_LIMITED` "your last line here was a GIF; say something first"); staff with no limits are held to neither. Old room images in `history` still show. A line may call the room with `@any` or `@all` (see Calling the room) |
| `dm` | `to`, `content` and/or `media_id`, `view_once?`, `confirm?`, `reply_to?` | See Knocking. `reply_to` makes the message an answer to an earlier one (see Replies) |
| `closer` | `user_id` | Ask to go one step up the reveal ladder. Needs an open chat |
| `decline` | `user_id` | Say no to their knock. Only the person who was knocked on can do this, and only before the door opens (`NOT_FOUND`) |
| `leave_chat` | `user_id` | End the chat or the knock with them, without a block. Both receive `door_closed` with reason `left` (the sender's has `by_me`), both stay online for each other, and either may knock again. With no chat between them only the sender hears back |
| `call` | `to`, `call`, `signal?` | One voice call step, passed on unread to `to` (internal/chat/voicecall.go). Only when the server has calls on (`CALLS=on`; else `UNSUPPORTED`), in an open chat where both chose to get closer (else `FORBIDDEN`). `ring`, `answer`, `ice`, `restart` and `reanswer` need a `signal` of at most 8 KB (`restart` and `reanswer` are the one ICE restart a call gets when its first try does not connect, asked for with `retry`); the others must have none (`INVALID`). The audio goes browser to browser (peer to peer), so each side sees the other's IP address until a TURN relay is set in `CALL_ICE_SERVERS` |
| `link` | `to`, `call`, `signal?` | One step of a direct link, passed on unread to `to` (internal/chat/direct.go). Under the rule for calls: `CALLS=on`, an open chat, both close. `offer`, `answer` and `ice` also need direct mode on; `end` always passes. A refusal comes back as an `error` with `command: "link"` and `to`, and the page keeps that chat on the server. Messages on a link never reach the server: it does not check, store or count them |
| `seen` | `to`, `message_id` | I read their messages up to `message_id` with the chat on screen. Passed on as `seen` only in an open chat where both chose to get closer and both have `read_receipts` on; otherwise dropped without an error, so nobody learns the other turned them off |
| `letter` | `to`, `content`, `confirm?` | Members only, to a member you have an open chat with, or had one with (the door opened) that ended less than 24 hours ago, even if they are offline now (they are in your `letter_to`). It arrives `LETTER_DELAY` later (default 6 hours). One waiting letter per person (`CONFLICT`). Otherwise `FORBIDDEN`: no open or recent chat, a guest on either side, a block between you (a block also ends the 24 hours), they stepped away from an open chat for a moment, or either of you was banned or deleted the account (that ends the 24 hours too) |
| `block` / `unblock` | `user_id`, `undo?` | Works both ways. The other person is not told. `undo` is for Leave and block: the block works at once, but an open chat or a waiting knock is kept for 15 seconds instead of ending. An `unblock` with `undo` from the same connection in that time brings the chat back as it was. If it cannot (a page on either side reconnected, the other person left or blocked back, or the time ran out), you get `door_closed` (`left`), then their `join` only if they are online and neither of you blocks the other. A kept chat that does not come back ends for the other person with `door_closed` (`left`): when the 15 seconds run out, or at once on any other `unblock` or block between the two |
| `hidden` | `hidden` (bool) | The tab is hidden (true) or back (false). Send it on every connect. `hidden: false` is answered at once with an `awake` frame (no fields): a page coming back into view that gets no `awake` within 5 seconds treats the socket as dead (it can die without closing while a phone sleeps), closes it and reconnects. While hidden, the server writes to this socket at most once a second, so frames wait and arrive together; coming back sends what waited at once. Nobody is reading a hidden tab, and it would otherwise cost one write per write window |

### Replies

A `chat` or a `dm` may carry `reply_to`: the id of the earlier message it
answers. The server passes the id on and never the words. Each page draws
the quote from the messages it already holds (the room's lines, or the
chat's messages), so:

- a removed message, a message from someone the reader blocked, or one
  older than what the page holds shows as "A message that is no longer
  here";
- a made-up id shows the same and brings nothing back;
- a photo or a voice note is named in the quote ("Photo", "Voice note")
  and not shown again.

The server only checks that `reply_to` is smaller than the new message's
id (ids rise with time); any other value is dropped and the message goes
out plain. A knock never carries `reply_to`. In a room, a reply to your
own line is marked and counted like a mention of you; the page works that
out, the server sends no extra frame. `history` carries `reply_to` for
the lines the server still holds in memory. It is not stored in the
database, so after a server restart the lines of `history` come back
without it.

If a message has a masked word, the server refuses it once with
`RECONSIDER`. This gives the sender a chance to change it. If they send it
again with `confirm: true`, the server delivers it with the word masked.
The server still refuses blocked words outright.

### Calling the room (@any, @all)
A room line can call everyone in its room. The server decides and marks
the line with `call` (in `chat` and in `history`). The page draws a call
only from that mark, never from the words, so a line cannot fake one.
docs/room-calls.md explains why.

- `@any`, for anyone: the line is highlighted for everyone in the room,
  with no sound, no badge and no toast. Each person may use it once every
  10 minutes, and a room shows at most one highlighted line a minute.
  Over either limit the line still goes out, plain, and the sender gets a
  `notice` with code `any_plain`, the reason in `text`, and `until` (the
  Unix second they may try again).
- `@all`, for moderators and admins (while `STAFF_TWO_STEP` is on, only
  once their two-step sign-in is on, as for every staff tool; `hello`
  says so with `staff_ready`): everyone in the room gets what a
  mention of them gets: the mention chime (as their sound settings
  allow). Someone not looking at the room also gets a toast that names
  the room, and the red @ badge on the Lounge tab if it is the room the
  Lounge shows. Staff have no limit, but their call takes the room's
  highlight for that minute. `@all` from anyone else is a plain line,
  with no notice. That includes staff whose two-step sign-in is not on
  yet, and their `@any` has the limits too.
- The word may be in any case (`@ANY`). It starts the line or follows a
  space or sign, and ends at a space, a sign other than "_", or the end;
  "." or "-" may follow only if no letter or digit comes after them. So
  `@anya`, `@any_one`, `@all.night` and `me@all` are not calls. A staff line with both is an
  `@all`.
- The @ list on the page offers `@any` first while what you typed could
  still become it. It offers `@all` only with `staff_ready`, only once
  the whole word "all" is typed, and after the people whose names match,
  so completing a name such as "Alex" from "@al" never picks it.
- Private chats have no calls.
- The limits are kept in memory. The mark is kept in the room's history
  in memory, but not in the database, so after a restart the lines come
  back plain.

A mention of you, or a call, that comes while you are not looking at its
room shows a short note at the top. A tap anywhere on it opens the
Lounge at that line, in its room, with a ring around the line for a
moment; if you left that room since, or the line is no longer kept, the
note says "That message is no longer here." instead. Every note takes
the taps that land on it, so a tap never reaches the page under it: a
note without a button closes, and a note with Undo acts only from its
button (finding F118).

### Knocking (private chat)
1. Your first message to someone is a **knock**. It must be text. A knock
   follows their `knocks_from` setting (`FORBIDDEN`). Each person can start
   at most `KNOCK_RATE_LIMIT` chats per `KNOCK_RATE_WINDOW` (default 3 per
   10 minutes, then `RATE_LIMITED`).
2. Until they reply, you cannot send a second message (`FORBIDDEN`).
3. When they reply, both sides receive `door` with the other's Card. If
   they `decline` instead, both receive `door_closed`. Then the knocker
   cannot knock on them again until one of them leaves and does not come
   back within `REJOIN_GRACE` (`FORBIDDEN`).
4. **Reveal ladder:** first the face, then talk, then photos. Either side
   can send `closer`. When both have sent it, both receive `closer` with
   `close` and the other's `photo_url`. After that, photos can be sent in
   the chat. Before that, an image in the chat is `FORBIDDEN`.
5. **A short absence does not end a chat.** When someone's connection
   closes (a reload, a phone changing networks), everyone gets their
   `presence` `leave` at once. But their chats, waiting knocks, declines
   and repeat-spam count wait for them for `REJOIN_GRACE` (default 10
   minutes):
   - If they come back in time, their `hello` has the same `doors`, and
     both sides carry on.
   - While they are away, anything you send them in the chat (a message,
     `closer`, a letter) is refused with `FORBIDDEN` "they stepped away
     for a moment". Nothing is held for later.
   - If they do not come back in time, each person they were talking to
     gets `door_closed` with `reason: "left"`, and the chat has ended.
   - Someone who is not coming back gets no wait. Pressing Leave
     (`POST /auth/logout`) or a kick ends their chats at once with
     `door_closed` (`left`), and the letter offer below stands. A ban
     ends them at once with no `letter_until`, and takes back every
     letter either side could still write after an earlier chat: someone
     banned for harassing a person must not write to them once the ban
     ends. A new password signs the other tabs out, but they come
     straight back, so their chats wait as after a drop. So do turning
     two-step sign-in on and an admin's two-step reset: the staff member
     signs straight back in with a code. Only the repeat-spam count is
     still kept for `REJOIN_GRACE` after Leave or a kick, so leaving does
     not wipe it, also when the socket closed before the Leave or kick
     arrived.

   You get `NOT_FOUND` when you message someone who is offline with no
   chat waiting, or someone on either side of a block. Blocking ends the
   chat at once: the blocked person gets `door_closed` (`left`), then a
   `leave`, the same as if the blocker had gone. Leave and block (`undo`)
   sends only the `leave` and keeps the chat for 15 seconds, so Undo can
   bring it back; the `door_closed` (`left`) comes when that time is over.
   Meanwhile the blocked person sees the blocker as stepped away, and a
   message to them is refused (`NOT_FOUND`), as after any block. The page
   offers Undo for 10 seconds; the extra 5 cover a slow network.
6. **A letter after the chat.** When an open chat between two members
   ends because one did not come back, pressed Leave or was kicked, each
   may still write the other
   one `letter` for 24 hours, even while the other is offline. The
   server keeps only the two ids, the other's name and the end time, in
   memory: a restart forgets them, like the chats themselves. The person
   still online gets `letter_until` on `door_closed`; both find the other
   in `hello.letter_to` until the 24 hours are up. A block ends it, and
   so does a ban or deleting either account. Each
   person keeps at most 50 of these (the oldest go first).

### Busy hours
Early in every hour (UTC) the server counts the people in each city and
country room and adds the count to a running average for that place and
hour of the day, saved in the database (`place_hours`), so it survives a
restart. A place whose room has closed counts as zero for that hour. A
restart within the hour does not count it twice. Once every hour of a
place's day has at least 7 samples (a week), `hello.busy` shows its
busiest 4 hours (the highest sum of averages; the earliest start wins a
tie). A place that was always empty, or has less data, shows nothing:
the numbers are never made up. Windows are worked out once an hour, so
a hello reads them from memory.

---

## 4. Safety

### Automatic filtering (internal/filter)
Every message, card and letter goes through the word filter:

| Rule | Effect |
|---|---|
| Moderators' words (`banned_words`) | `mask` replaces the word with stars and asks the sender to confirm. `block` refuses the message |
| Built-in slurs | Refuse the message |
| Built-in words for rape and incest (`rape`, `rapist`, `incest`, ...) | Refuse the message everywhere, also in close chats |
| Built-in words and phrases about sex with children (`pedo`, `jailbait`, `loli`, `underage`, `child porn`, ...) | Refuse the message everywhere, also in close chats. Cuss words and sex words are not in any list |
| Built-in insults (bitch, slut, ...) | Replaced with a silly word ("biscuit", "sweet pea"), with the same upper or lower case. No confirmation is asked |
| Other apps' names (Instagram, Snapchat, Discord, Telegram, WhatsApp, ...) | Replaced with `[hidden]`. This includes look-alike spellings (`sn@p`, `1nsta`, `s n a p`). Allowed only in a private chat where both people chose to get closer |
| Phone numbers (9 digits or more, also spaced out, with `+` or brackets, or written as words), UPI IDs (`name@okaxis`) and email addresses | Replaced with `[hidden]`, the same as app names |
| Links to other websites (`https://`, `www.`, `pics.com`, `t.me/x`, `pics dot com`) | Refuse the message everywhere, also in close chats, with the warning "links to other websites are not allowed on Drift". The third link within 10 minutes mutes the sender for 10 minutes (`muted` notice). A card with a link is refused too |

If a moderator adds a rule for a word, it replaces the built-in rule.

### Repeat spam
Sending the same line (ignoring case, punctuation, numbers and emoji) to
the same room or person more than 3 times within 2 minutes counts as spam.
A line of 16 letters or more counts as a copy of any of the sender's lines
in those 2 minutes, so rotating a few pitches does not get past. A shorter
line ("lol") counts only when it is said again in a row. A message with no
letters at all (a photo, a voice note, or only emoji, numbers or
punctuation) is compared by its exact text and its photo or voice note,
and it too counts only when it is sent again in a row. Rooms are text
only, so the same photo again can only happen in a close private chat.
The server does not send the copy past 3. The sender gets a `muted` notice and is
muted for 10 minutes. The server saves the mute, so reconnecting does not
remove it. The count of repeats also survives a reconnect within
`REJOIN_GRACE`.

### POST /reports → 204
```json
{ "target_type": "message", "target_id": 123, "reason": "harassment", "note": "optional" }
```
`target_type`: message, media, user. `reason`: spam, harassment, nudity,
violence, hate, underage, scam, other.

You can only report what you could see:

- a private message: only from inside that conversation;
- an image: only if it was posted in a room, sent in one of your private
  chats, or is the profile photo of someone you both chose to get closer to.

Every image a client sees names its id: `media_id` in a chat or dm image,
`photo_id` on a closer card. The id alone opens nothing; only the ticket in
the URL does.

Otherwise the server returns `404`, the same answer as for a message that
does not exist, so nobody can learn that a private message exists. The
server keeps a copy (snapshot) of the evidence with the report.

When a message or image has 3 open reports (you can change this number)
from trusted people, the server hides it until a moderator reviews it. A
trusted person is a member, or a guest whose account is at least 30 minutes
old. This stops a few new guests from hiding anything they like. Reports
from new guests still go to the moderators. It is not deleted. If the
moderator removes it, it stays removed. If the moderator dismisses every
report, it comes back. Staff content is never hidden automatically, once
their two-step sign-in is on while `STAFF_TWO_STEP` is on. When a
moderator acts on a target, everyone online who reported it gets a
`report_actioned` notice.

---

### The same pitch to many people

A long message (16+ letters of shape, numbers aside) sent in private to 5
different people within 30 minutes costs karma (`pitch_spread`, -10, at
most 3 a day), which staff see on the trust score. To 10 different
people it mutes the sender for spam, like repeats. Short greetings never
count, and repeats inside one chat are counted by the repeat rule
instead (internal/chat/pitch.go).

## 5. Moderation (moderator or admin)

| Method and path | Body | Effect |
|---|---|---|
| GET /admin/reports?status=open | | Report list, oldest first. `target_deleted_at` is set when the reported person deleted their account. `target_user_id` is null once their account was erased for good; its lines and images went with it, so only Dismiss is left |
| POST /admin/reports/{id}/dismiss | | |
| POST /admin/messages/{id}/remove | | Hidden everywhere, right away. Its image stops opening by ticket too |
| POST /admin/media/{id}/remove | | Files deleted, the image's hash banned forever |
| GET /admin/users/{id}/messages | | Their recent messages |
| POST /admin/users/{id}/kick | | Disconnect them now |
| POST /admin/users/{id}/mute | `{"minutes": 30}` | `minutes` (1 to 525600) is required |
| POST /admin/users/{id}/unmute | | Ends a mute now, also for someone online. Written to the audit log |
| POST /admin/users/{id}/ban | `{"minutes": 1440, "ip": true, "reason": "..."}` | Send `minutes` (1 to 525600) or `"permanent": true`, never both and never neither: an empty body is `400`. IP bans last at most 7 days. Letters they wrote that have not arrived are deleted, and stay deleted after an unban. If that delete fails, the ban still goes through and the answer is still `204`, since sending it again would count the ban twice in karma and the audit log. The retention job then deletes those letters on its next run (every `JANITOR_INTERVAL`, 10 minutes), and none is delivered while the ban runs. A ban that ends or is lifted before that run lets them through (review note 41) |
| POST /admin/users/{id}/unban | | |
| PUT /admin/users/{id}/role | `{"role": "moderator"}` | **Admin only**. Works on members only |
| GET /admin/words | | Banned words |
| POST /admin/words | `{"word": "...", "action": "mask"}` | `mask` or `block`. Phrases can only use block. Works at once |
| DELETE /admin/words/{id} | | |
| GET /admin/audit | | Every moderation action, newest first. `actor_name` is the staff member's name. An owner's own `delete_account` and `restore_account` are logged too, with them as the actor |

Nobody can act on themselves, or on someone with the same or a higher role.
This includes removing their messages and images. While `STAFF_TWO_STEP` is
on, staff whose two-step sign-in is not on yet count as users here. `GET /admin/reports`
lists open reports oldest first, and closed reports newest first.

---

## 6. Control panel

| Method and path | Who | Returns |
|---|---|---|
| GET /admin/overview | moderator, admin | Live counts (online, guests, members, staff, open chats, knocks waiting, by country and top tags), sign-ups for 24h and 7 days, messages per hour for 24h, open reports, report reasons for 7 days, bans, mutes, device bans |
| GET /admin/mutes | moderator, admin | Everyone muted now: `[{"user_id": 7, "until": "..."}]`. Only staff see mutes, on the desk's people list and on a person's card sheet, which asks each time it opens; Cards never carry them |
| GET /admin/karma?ids=1,2,3 | moderator, admin | Trust scores for up to 200 users: `[{"user_id", "points", "band": "low"\|"normal"\|"trusted", "reasons": [{"event", "why", "count", "points"}]}]`, reasons largest first. A score is the last 30 days' karma events, each capped per day, worth what `internal/karma` Rules say now |
| GET /admin/evasion | moderator, admin | Possible ban evasion: accounts seen in the last 7 days on a device an account with a running ban used. Banned accounts are left out, except the short automatic bans below. `[{"user_id", "name", "last_seen", "banned_user_id", "banned_name", "banned_until", "signal": "id"\|"print"\|"render"\|"parts", "until"}]`, newest first, at most 200. `id` is the same browser (strong); `print` a similar device (weak: two people with the same phone model can match); `render` the same render print alone (weak, for the same reason; with two parts it bans, as below); `parts` two of the print's three parts (weaker: one setting changed, such as a new screen). `banned_until` is when the banned account's ban ends. The same browser is banned on arrival until then and never listed here. A similar device on the banned account's network, in the first 7 days of that ban, is banned on arrival for at most 7 days and listed here against that account, with `until`, its own ban's end, until a moderator bans it themselves; the desk offers "Same ban as X" when `banned_until` is later. The rest are the weak ones, a hint for a moderator, never acted on by itself |
| GET /admin/staff | admin | Every moderator and admin, with email. One who deleted their account is left out until they bring it back |
| POST /admin/staff | admin | Creates a staff account. Body: the member sign-up fields plus `"role": "moderator"` or `"admin"`. Written to the audit log |
| GET /admin/rooms | admin | Open rooms: `[{"id": 1, "slug": "main", "name": "Main Room", "people": 12}]`. `people` is how many are in it now |
| POST /admin/rooms | admin | `{"name": "Night owls"}` opens a room for everyone at once. A name is 2 to 32 letters, numbers, spaces or & ' -. Two names that differ only in case or punctuation are the same room (409). Opening the name of a closed room brings that room back. At most 30 open rooms. Written to the audit log |
| PATCH /admin/rooms/{id} | admin | `{"name": "..."}` renames it, same rules. Written to the audit log |
| DELETE /admin/rooms/{id} | admin | Closes it; the people in it move to the main room. The main room cannot be closed (403). Written to the audit log |
| GET /admin/switches | moderator, admin | `[{"name": "signups"\|"guests"\|"photos", "off": false, "changed_by": "name", "changed_at": "..."}]` |
| PUT /admin/switches/{name} | moderator, admin | `{"off": true}` pauses that way in at once, no restart; `false` turns it back on. Saved, so a restart keeps it. Written to the audit log. Paused: `signups` stops new accounts and guests saving their card; `guests` stops new guest cards; `photos` stops photo and voice uploads. The refused request gets `503` with a plain "paused for a short while" (no reason) |
| POST /admin/users/{id}/two-step/reset | admin | Removes that person's two-step secret (lost phone) and signs them out; their chats wait for them, as after a drop. Written to the audit log |

### Bundle updates as a difference (internal/dictcomp)

Bundle files (`/app.<hash>.js`, `/chunk-<hash>.js`) send
`Use-As-Dictionary` (`match="/app.*.js"`, `match="/chunk-*.js"`) and
`Vary: Accept-Encoding, Available-Dictionary`. A request with
`Available-Dictionary: :<base64 SHA-256>:` naming a kept past file, and
`dcz` in Accept-Encoding, gets `Content-Encoding: dcz`: the 8-byte dcz
magic, the dictionary's SHA-256, then a zstd frame using that file as a
raw dictionary (RFC 9842). The last 8 bundle files are kept in `bundles/`
beside the database. The delta is sent only when smaller than the plain
compressed copy.

### Page errors (internal/clienterrors)

`POST /client-errors` with `{"message": "...", "source": "/file.js line:col"}`
answers `204`. No login. 20 reports per network in 10 minutes. The server
keeps one line of each, at most 160 characters, counted by kind in memory
(at most 300 kinds; more count as "other"). It drops query strings and
any source that is not this site (browser extensions). `GET /admin/overview`
lists the 10 most reported as `page_errors` (`[{message, source, count,
last}]`). The page sends each kind once per page load, five at most, and
skips failed loads and refused requests.

### Tap counts (internal/uievents)

`POST /events` with `{"events": {"rooms_open": 2}}` answers `204`. No
login. 30 reports per network in 10 minutes. Only names on the server's
list count (`uievents.Names`, the same as `web/core/events.js`); each
name counts at most 50 per report. Counts are kept per hour for 24 hours,
in memory, with nothing about who sent them. `GET /admin/overview` has
them as `taps_24h` (`{"name": count}`). The page sends once a minute and
when the tab is hidden or closed.

### Metrics for alerts

Besides the capacity numbers, `/metrics` (on `METRICS_ADDR` only) has
`drift_signup_surge_bits` (above 0 is a sign-up surge),
`drift_open_reports` and `drift_memory_bytes`. `deploy/watch.sh` alerts on
them.

After them come the garbage collector's numbers (`cmd/server/memory.go`):
`drift_gc_cycles_total` (collections finished), `drift_gc_cpu_seconds_total`
(CPU the collector used), `drift_go_cpu_seconds_total` (CPU the Go runtime
counts for the whole server), `drift_alloc_bytes_total` and
`drift_alloc_objects_total` (memory and objects handed out since the
start) and `drift_heap_live_bytes`. The collector's share of the CPU over
a period is the rise in the second divided by the rise in the third. While
people only talk and listen the allocation counts should hardly move; they
climb when people join.

### Two-step sign-in for staff (internal/twostep)

Staff sign in with a password and a 6-digit code from an authenticator app
(RFC 6238: 30-second codes, SHA-1, one step of clock drift allowed). With
`STAFF_TWO_STEP=true` (the default), every moderator and admin route
answers `403` with `"code": "two_step_needed"` until the person turns it
on. The staff powers outside those routes wait for it too: `@all`, and
`@any` with no limit, on the socket (see Calling the room), opening
anyone's image at `/media/own`, the staff badge on their card (in every
card others get, the one that heads a private chat too, and the one held
for their waiting chats after their session was ended, as by a two-step
reset), and the
shield staff have from moderation: until it is on, a moderator may mute,
kick or ban them like anyone else, reports hide their lines, and they
are banned on arrival on a banned person's browser like anyone else.
Only these routes let staff in before that:

| Method and path | Returns |
|---|---|
| GET /staff/two-step | `{"on": false}` |
| POST /staff/two-step/start | `{"secret": "BASE32", "link": "otpauth://totp/Drift:email?..."}`. A new secret each time, until it is on (409 after) |
| POST /staff/two-step/on | `{"code": "123456"}` turns it on, then signs out every session, so the next sign-in uses the code; their chats wait for them, as after a drop. `204` |

The secret is kept in the `staff_two_step` table, not in `users`.

Staff cannot sign themselves up: `/auth/register` always creates a normal
member. To remove someone from staff, set their role to `user` with
`PUT /admin/users/{id}/role`.

### Capacity monitoring (internal/capacity)

`CAPACITY_USERS` is the largest number of people the server held in a test
for 5 minutes, with under 1% of requests failing. Run the test like this:

    go run ./cmd/loadtest -url http://localhost:8080 -soak   # server with BEHIND_PROXY=true

A request is a connection attempt or a room line (message). A request fails
when:

- the server refuses a proper connection from Drift's own page. A refused
  connection from another website, or a plain request that is not a
  WebSocket, is the caller's fault and does not count;
- the server drops a listener because it is too slow to keep up;
- a line is lost or takes over 5 s.

The server also counts these things itself: failed upgrades, slow-consumer
drops, and lines the database writer dropped. Every 10 s it compares these
counts, and the number of people in the room, with the limit:

| Level | When | Log |
|---|---|---|
| ok | under 80% of capacity and under 0.5% failing over the last minute | `capacity back to normal` (Info) |
| warning | 80% of capacity or more, or 0.5% failing | `capacity warning` (Warn) |
| critical | at capacity, or 1% failing | `capacity critical` (Error) |

The failure rate raises the level only when the last minute had at least
200 requests. In a quiet room one failure is not a real problem.

The server logs only when the level changes. `/admin/overview` includes the
same data as `capacity` (online, peak, capacity, utilization, failure_rate,
level). The control panel shows it as the Capacity tile. If `METRICS_ADDR`
is set (loopback only), the server also serves Prometheus metrics at
`/metrics`: `drift_online`, `drift_online_peak`, `drift_capacity`,
`drift_utilization`, `drift_failure_ratio`, `drift_capacity_level` (0 ok, 1
warning, 2 critical), `drift_requests_total`, `drift_failures_total`. Set an
alert on `drift_capacity_level >= 1`.

---

## 7. Public pages (internal/site)

The server builds these pages as HTML, for people and for search engines.
It never makes a new page for each search query.

| Route | What |
|---|---|
| `/chat-with-strangers`, `/anonymous-chat`, `/talk-to-strangers`, `/random-chat` | Landing pages with real content for those searches. Each has a title, description, canonical link, link-preview tags and schema.org data |
| `/terms`, `/privacy` | Terms of use and privacy policy. `SITE_OPERATOR`, `SITE_CONTACT`, `SITE_JURISDICTION` fill in who runs Drift (if empty, the page shows "[to be added]"). `DELETED_ACCOUNT_DAYS` fills in how long a deleted account is kept (while it is 0, the page says this is not set yet) |
| `/faces` | The face maker, `web/faces.html`, sent from disk as it is (`site.FacesPage`) |
| `/robots.txt` | Allows the pages. Keeps search engine crawlers away from `/auth/`, `/media/`, `/avatar/`, `/admin`, `/me`, `/ws` |
| `/sitemap.xml` | Home, every page above, and `/faces`, as full URLs from `PUBLIC_URL`. Without `PUBLIC_URL` there is no sitemap (`404`), and `robots.txt` does not name one |

The server never uses the request's `Host` header in a page: anyone can
send any host. With `PUBLIC_URL` set, canonical links are full URLs. Without
it, they are just the path (`/terms`).

### Security headers
Every response has these headers:

| Header | Value |
|---|---|
| `Content-Security-Policy` | `default-src 'self'`; images also from `blob:`, `data:` and the GIF host (`*.giphy.com`); `font-src 'self'`; `connect-src 'self'` plus the `wss://` address of `PUBLIC_URL`; `frame-ancestors 'none'`; `object-src 'none'`; `base-uri 'none'`; `form-action 'self'` |
| `X-Frame-Options` | `DENY` |
| `Referrer-Policy` | `same-origin` |
| `X-Content-Type-Options` | `nosniff` |
| `Cross-Origin-Resource-Policy` | `same-origin`: another site cannot embed Drift's files |
| `Cross-Origin-Opener-Policy` | `same-origin`: a page that opened Drift keeps no handle on its window. On pages only (see below) |
| `Permissions-Policy` | camera, place, payment, USB, screen capture and ad topics are off; the microphone and clipboard stay on for Drift's own page. On pages only |
| `Strict-Transport-Security` | `max-age=31536000`, only when `PUBLIC_URL` is `https://` |

"On pages only": a browser says what a request is for (`Sec-Fetch-Dest`).
The two headers are left off a script, an image, the socket and an API
answer, where they mean nothing. A client that does not say gets them.

**Other sites (CORS).** The page and the API are on one origin, so Drift
sends no `Access-Control-Allow-Origin`: a browser lets no other site read
an answer. A `POST`, `PUT`, `PATCH` or `DELETE` that a browser sent from
another site's page gets 403 (`RefuseCrossSiteWrites`), told by the
`Sec-Fetch-Site` header, or by `Origin` against `Host` in old browsers.
`GET` is let through, and so is a client that is not a browser. The
socket checks its own origin.

No inline script or style attribute is allowed. The schema.org blocks
(`<script type="application/ld+json">`) are data, not code, so the policy
does not block them.

## 8. The app files (internal/static)

The server sends the files in `web/` from memory, with an ETag. It
reads a file again when the file changes on disk.

Text files are packed smaller before they are sent. The server packs each
file once, in two ways: Brotli and gzip. Each browser gets the smallest one
it can read (Brotli for all modern browsers). Each way has its own ETag, so
a cache never mixes them up. Files up to 128 KB use Brotli's best setting;
bigger files use a faster one, so the first request for them is not slow.
Faces and the pages in `internal/site` are made while someone waits, so
they use gzip only.

`BUNDLE_WEB` decides how the app's JavaScript is sent. It is on by
default when `PUBLIC_URL` is set.

| Mode | `/app.js` | `/` (index.html) |
|---|---|---|
| Off | `web/app.js` as written. The browser then loads each module it imports | As written, with its `modulepreload` links |
| On | One small file: `app.js` and every module it imports, made at startup. It is also sent as `/app.<hash>.js` (see below). `/app.js.map` maps it back to the source files | The same page with the `modulepreload` links taken out, loading `/app.<hash>.js` |

When bundling is on:

- If the code has an error, the server does not start.
- The server checks the files at most once a second. If one changed, it
  builds the file again. If the new build fails, it keeps sending the last
  good one and logs the error.
- `web/pow-worker.js` and `web/faces.js` are not in the bundle. They are
  sent as written.
- The bundle's name holds a hash of its contents, like
  `/app.3fcc0d6b60.js`. The name changes only when the contents change, so
  browsers keep it for a year and do not ask again. `index.html` is always
  checked with the server, so after a change the browser sees the new name.
- `index.html` must have exactly one
  `<script src="/app.js" type="module"></script>` tag. If it does not, the
  build fails, so the page can never point at the wrong file.
- The server also keeps the build before the newest one. A page that got
  the old `index.html` just before a rebuild can still load its bundle.
  Older builds return 404. A restart forgets old builds, but the same code
  gives the same name, so a restart without code changes breaks nothing.
- `/app.js` still works for pages opened before this change. It is
  checked with the server on every load.
- The source map for `/app.<hash>.js` is `/app.<hash>.js.map`.
