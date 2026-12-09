# Review notes (2026-12-04, deeper review 2026-12-05)

A review of what Drift does today. Every item below was checked against
the code, or seen in the running app; nothing here is a guess. Each says
what is wrong, why it matters, and the fix.

## Review of the 2026-12-08 fixes

A review of the two commits that fixed notes 20 to 31, 59, 64, 65 and 68
(3015319 and 3dda7f1) kept 25 findings, each checked by a second reader
against the code, most with a scratch test. What became of them:

- Fixed, server: the door card showed the staff badge before two-step
  (F103); a ban left the live row unbanned while its socket closed
  (F107); a Leave or kick after a drop wiped the repeat count (F105);
  turning two-step on, or its reset, ended staff chats (F102); the email
  ban was answered before the sign-up limits, and no test ran the real
  lookup (F104); password tries were keyed by the email as stored (F108);
  the same browser started the 7 days for a similar device again (F106).
- Fixed, words: SPEC.md and requirements said staff are never banned on
  arrival, never hidden by reports and never acted on, which now holds
  only once their two-step is on; SPEC.md said a guest asking for an
  online member's name hears "that name belongs to a member" (it hears
  "someone here is using that name"); the `BanCache` comment said bans
  come only through `BanIP`; a test comment said a guest may use a
  deleted member's name; the test plan's move counts were old.
- Added to note 54: two more cases of the same gap.
- Fixed, page: a tab still holding an earlier guest wrote that guest's
  chats back (F110); a role an admin took away from staff with two-step
  on reached the page only after a reconnect (F111); a sign-in in one
  tab left another tab signed in as the guest it removed (F112); a tab
  whose session ended removed the login another tab had saved since
  (F113); a refused network (a VPN, a banned network) dropped a guest's
  login for good (F114).
- Fixed, words: the privacy page said everything a guest kept goes at
  the next sign-in, but the faces it saw stay in the browser's cache
  (F115).
- Found while fixing them: Try again resumed the login the tab held,
  not the one saved in the browser, so after a new card in another tab
  it brought back the old guest with its chats gone (F116, fixed).

A review of those server fixes, before they were committed, kept five
more findings, each checked by a second reader with a scratch test:

- Fixed: after an admin's two-step reset, the card heading the staff
  member's waiting chats still showed the badge (F109); the network time
  the moderation service hands the device store had no test (the F106
  row names the new one).
- Fixed, words: note 54's new paragraph said a socket that passed
  `Resume` before a ban was fixed; SPEC.md said nobody can ask about
  emails without end.
- New notes: 78 (a same-browser copy keeps a ban a moderator later
  shortened or lifted; the owner decides, with note 76) and 79 (on IPv6
  the sign-up limits counted each address; fixed since, F117).

## The owner's report: a mention note opened a chat (2026-12-08)

A tap on the note "Uma mentioned you in the room" went through the note
to the page under it. On a phone's Chats tab that is the first chat
row, so the tap opened that private chat instead of the Lounge (F118,
fixed). The note now takes the tap: it puts the Lounge, the right room
and the line on screen, and rings the line for a moment. If the line is
no longer kept, it says so. Smaller tap problems found on the way are
note 80.

## Fixed (2026-12-08)

Items keep their numbers from the lists below.

29. **Earlier guest visits stayed in the browser until Leave.** A guest
    who came back after the 24-hour login was a new account, and the old
    account's chats, nicknames, blocked list and opened photos stayed, one
    more account each day, until the browser's storage was full and new
    chats were no longer kept. Now the saved card keeps the account id,
    and when another account signs in after a guest, the page removes that
    guest's keys (`forgetEarlierGuest` in `web/session/profile.js`,
    `isKeyOf` in `web/core/keys.js`). Nobody can be that guest again: a
    guest has no password, and its login is gone from the browser. A
    member's keys stay, as the member can sign in again. A card saved by
    an older build has no id, so its keys stay until Leave. The privacy
    page says so (finding F97, ENTRY-41).

31. **A stranger with the same phone on a shared address was banned
    again and again.** The owner chose both fixes on 2026-12-08. (a) A
    similar device on a banned account's network now bans on arrival only
    in the first 7 days of the ban, or until the ban ends if that is
    sooner (`network_until` on `banned_devices`; `NetworkMatchFor`,
    `ModeratorTerms` and `AutoTerms` in `internal/device/device.go`).
    After that it is only a hint on the desk. An automatic ban on a
    similar device starts no 7 days of its own, so a chain of look-alikes
    cannot stretch the first, and one on the same browser keeps the 7
    days of the ban it matched (F106); a moderator's ban starts them
    again. Bans that were already
    running got their 7 days from the upgrade (schema version 17). (b) A
    moderator's Unban now keeps that account from being banned on arrival
    for a similar device again (table `devices_cleared`, written by
    `Unban`; `AutoBan` now tells `Match` whose browser it is). The same
    browser still bans an unbanned account: see item 76. The match still
    uses the network the account signed up from: see item 77 (findings F98
    and F99).

64. **The final erase ended a ban that was still running.** The owner
    chose on 2026-12-08: when a banned account is erased, keep a keyed
    hash of its email until the ban ends, and ban its network for at most
    7 days. Now the erase does both in the same transaction
    (`keepRunningBans` in `internal/janitor/janitor.go`, table
    `banned_emails`). Register and upgrade refuse that email with "you
    are banned" (`checkEmailBan` and `HashEmail` in `internal/auth`; the
    hash is the same whatever the case of the email), and the janitor
    deletes the hash once the ban ends. A network ban already longer
    stays longer. The network ban counts within a minute, when the ban
    cache next reads the bans. The name becomes free again, as before.
    The privacy page says so next to `{keep_deleted}`, and a janitor
    store test covers a banned deleted account (finding F100).

65. **A guest could use the name of a member who was offline, or
    deleted.** The owner chose on 2026-12-08: a member's name is theirs
    while the account exists. Now guest sign-up refuses a name a member
    owns, online or not, deleted or not (`IsMemberName` in
    `internal/user/repository.go`, one lookup on the `member_key` index,
    called by `screenedFreeName`). Signing in, or saving a card, takes the
    name back from any guest still using it (one who joined before this
    fix): that guest's login ends, they leave at once, and their next try
    says "that name belongs to a member, pick another" (`claimName` and
    `sessionEndReason` in `internal/auth/service.go`). A guest keeps a
    name across devices by saving the card. Common names run out sooner,
    which the owner accepted (finding F101).

20. **A Mute could cut a longer mute short.** Mute set the end to 30
    minutes from now even when a longer mute was running, so "Mute 30
    min" on a report about someone the spam guard had muted for 24 hours
    let them write again in 30 minutes. Now the later end wins, in the
    database and on the socket (`MuteEnd` in `internal/user/model.go`,
    used by `Mute` in `internal/moderation/service.go` and in
    `internal/chat/moderation.go`). Unmute is the way to end a mute
    early (finding F90).

21. **A kicked or banned person could still send for a moment.** The
    server ran their commands until the socket really closed, which an
    app built to stop reading can hold off for about 10 seconds. Now a
    closed client's commands are dropped: `handle` in
    `internal/chat/client.go` checks `closed` first, which is now an
    `atomic.Bool`, so the check takes no lock (finding F91).

22. **A ban left the banned person's chats and letter offers in
    place.** Now a ban, by a moderator or on arrival on a banned person's
    browser, ends the person's chats at once with no letter offer, and
    takes back every letter either side could still write after an
    earlier chat (`Ban` on the moderation `Live` interface,
    `chatsEndQuietly` in `internal/chat/lifecycle.go`; finding F92).

23. **Leave and a kick kept the person's chats waiting for 10
    minutes.** The other side saw them "stepped away", and every message
    to them was refused, though they were gone. Now Leave (`POST
    /auth/logout`) and a kick end the chats at once, with the usual
    letter offer between members. A new password still keeps them, as
    that tab comes straight back: the auth `Presence` interface now has
    `Leave` beside `SignOut` (finding F93).

28. **A browser that blocks site data got a blank page.**
    `readStore` and `writeStore` (`web/core/store.js`) read
    `localStorage` in a default parameter, before their `try`. Now they
    read it inside it, and the parameter no caller passed is gone. Drift
    works with nothing saved, and the person signs in on each visit
    (finding F94, ENTRY-40).

52. **The Rooms sheet did not count a line that came while it was
    open.** `openRooms` in `web/room/rooms.js` drew the rows once, when
    the sheet opened. The browser test `rooms: the Rooms sheet switches,
    leaves and joins a room` hit it once in a full run on 2026-12-07,
    and again in the second nightly run on GitHub on 2026-12-08. Now a
    line updates its row's count while the sheet is open, and the sheet
    draws itself again when rooms open or close, when places or tags
    change, and after a reconnect, keeping focus where it was. The test
    opens the sheet before the line is sent, so the old code fails it
    every time (finding F83).

59. **A staff account whose two-step sign-in was not on yet still
    looked and counted as staff.** Now, while `STAFF_TWO_STEP` is on,
    such an account is like anyone else until it turns two-step on:
    others see no staff badge on its card, any moderator can mute, kick
    or ban it, reports hide its lines, and it is banned on arrival on a
    banned person's browser. The socket works it out at connect
    (`staffReady` and `shownUser` in `internal/chat/client.go`), and
    moderation asks `auth.IsStaffReady` through a new `StaffCheck`
    dependency (`actingRole` in `internal/moderation/service.go`). The
    page takes its own role only from its `Self`, never from its own
    card, which now says `user` (finding F95).

68. **The server still took a "tomorrow" frame that no client
    sent.** The owner chose (a) on 2026-12-08: take it out for now. The
    command, its event, `PromiseKept` and their tests are gone, and
    SPEC.md no longer lists it. A `tomorrow` frame is now refused as
    "unknown message type". A TODO in `internal/karma/rules.go` says
    what bringing it back needs (finding F96).

69. **An ended chat in the Chats list was too faint to read.** The whole
    row was drawn at 55% opacity (`.convo-item.gone` in `web/style.css`).
    So its grey line ("amara left. This chat ends when either of you
    leaves.") came out rgb(79, 79, 79) on the black page, 2.55:1, and
    2.43:1 when the chat was open. Its red unread count was 2.42:1. WCAG
    AA needs 4.5:1, and the row is still a button that opens the chat.
    Now only the face fades, to grey, as in the chat's header, and the
    name turns grey (`--muted`), so the row still looks ended. Every text
    in it is 4.5:1 or more: the name and the line 6.49:1 (5.91:1 when the
    chat is open), the unread count 6.16:1. The new browser check
    `readable` (tools/e2e/lib/check.mjs) works out the colour each text
    is drawn in, with every opacity and background, and checks it. Two
    tests run it on an ended row (finding F89, tests CHATS-10
    `chats: two knocks head the list; a knocker who leaves` and
    `chats: they leave, the chat ends and stays readable; they come
    back`).

79. **On IPv6 the sign-up limits counted each address, not the
    network.** A home line, or a cheap server, gets a whole IPv6 /64 and
    can send from any address in it, so each address started with an
    empty limit: a review of the 2026-12-08 fixes made 300 sign-ups from
    one /64, none limited, so a bot farm did not stop at 3 accounts a
    day, and anyone could ask about many emails (note 55, F104). The
    sign-in limit of 20 tries per network had the same gap. Now all three
    limits count the /64 on IPv6 and the address on IPv4 (`limitNetwork`
    and `limitKey` in `internal/auth/service.go`); bans and the address
    kept with an account stay the whole address (finding F117).

## Fixed (2026-12-07)

Items keep their numbers from the lists below.

6. **"Enter the room" was below the fold** on the desktop enter screen.
   The login page redesign took Location and About off the card. The
   button, now "Enter", shows without scrolling on every tab, on a phone
   and on a 1366x657 laptop (test ENTRY-28). While checking, a small bug
   turned up and is fixed: the tag hint ("Tags use letters, numbers...")
   stayed on screen after the tag was fixed, and sending a half-filled
   card removed it for good (finding F23, test ENTRY-34).

7. **Undo after Leave and block brought back only the block.** The block
   still works at once, but now the server keeps the chat for 15 seconds
   and the page keeps it for the 10 seconds its Undo shows, so Undo
   brings the chat back as it was on both sides; to the other person it
   mostly looks like a step away (item 37 lists how they can still
   tell). Without Undo, their chat ends 15 seconds after the
   block; if it cannot come back (a page reloaded, or they left), Undo
   brings it back ended, with Knock again. Blocks from a card or a knock
   stay final at once. Each Leave and block now has its own toast
   (finding F31), and an old toast does nothing for the next person to
   sign in on that page (finding F32). Tests:
   `TestUndoneLeaveAndBlockKeepsTheChat` and six more in
   internal/chat/blocks_test.go, and five browser tests in
   tools/e2e/tests/04-closeness.mjs, from `closeness: Leave and block;
   Undo brings the chat back as it was` (BLOCK-9) to `closeness: an Undo
   left by someone who left Drift does nothing for the next person`
   (BLOCK-13).

8. **A stranger could take the name of someone whose connection
   dropped.** The server now holds a person's name for the rejoin grace
   (10 minutes) after their connection drops, as it holds their chats,
   so nobody else can sign up with it, whatever the case or accents.
   Leave, a new password, a deleted account, a kick or a ban free the
   name at once, so "Continue as" after a kick still works, and the load
   tester and the bot simulator no longer ask for names an earlier run
   left held. Tests: `TestNameWaitsForItsOwnerThroughTheGrace`,
   `TestNameIsFreeOnceTheGraceEnds` and `TestLeavingOnPurposeHoldsNoName`
   (internal/chat), `TestBotLogsOutWhenItsRunEnds` (cmd/simulate), and
   the browser tests `room: a name waits for its owner while they are
   away` (SESSION-12), `room: Leave frees the name at once` (SESSION-13)
   and `staff: a kicked guest comes straight back with Continue as`
   (SESSION-2).
   A name is held only after a visit of at least a minute
   (`NAME_HOLD_AFTER`). At first every drop held it for 10 minutes, so a
   script that connected for a moment every few minutes could keep any
   name for good without ever being seen in the room (finding F35). A
   shorter visit keeps only a hold that was already running, until its
   old end, so a reload stays safe. Tests: `TestOnlyARealVisitHoldsTheName`
   (internal/chat) and `TestNameHoldAfter` (internal/config); the
   trade-off is in item 24.

9. **A similar phone on the same network could be banned for good,
   automatically.** Now only the same browser copies the first ban's
   end; a similar device on the banned network is banned for at most 7
   days, like a network ban. The desk's evasion box lists that short ban
   with "banned automatically until", and "Same ban as X" lets a
   moderator give the whole ban, permanent when X's is (the database,
   now version 14, keeps which ban it matched). Tests:
   `TestAutoBanCopiesTheWholeBanOnlyForTheSameBrowser`
   (internal/moderation), `TestSuspectsListsAnAutomaticBanOnASimilarDevice`
   (internal/device), `TestUpgradeAddsMatchedUser` (internal/database),
   `TestPrivacySaysASimilarDeviceBanIsShort` (internal/site) and the
   browser test `desk: an automatic ban on a similar device is listed and
   can get the full ban` (DESK-48, finding F30). The match itself still
   works for the whole first ban; that is item 31. A moderator's ban now
   also reaches the rows of browsers the janitor forgot after the
   automatic ban, so the box drops the account once a moderator has
   decided, and no row outlives the new ban (finding F33, tests
   `TestModeratorBanReachesBrowsersNoLongerRecorded` and
   `TestSuspectsIgnoresTheMarkOfAnEndedAutomaticBan`).

10. **Letters from a banned person still arrived.** A ban, by staff or
    automatic, now deletes the letters the person wrote that have not
    arrived yet, and they stay deleted even if the ban is lifted. The
    server also refuses a letter from anyone banned, so none slips in
    while their connection closes; only a letter being handed over at
    that very moment still arrives. Tests: `TestBannedWritersLetters`
    (internal/letters) and `TestBanDropsLettersOnTheirWay`
    (internal/moderation). If deleting the letters fails, the ban still
    counts in karma, closes the reports and writes its audit row, where
    before it stopped after the kick; and no letter from someone banned
    is delivered while the ban runs (finding F34, tests
    `TestBanKicksEvenWhenLettersFail`, `TestAutoBanIsLoggedEvenWhenLettersFail`
    and `TestDueHoldsBackABannedWritersLetters`). Item 41 deletes the
    letters such a failure leaves behind.

11. **The repeat rule skipped anything without words.** Now a message
    with no letters (a photo, a voice note, or only emoji, numbers or
    punctuation) is compared by its exact text and photo, and, like
    "lol", counts only when it is sent again in a row; rooms have been
    text only since 2026-12-06, so the same photo again can only happen
    in a close private chat. Emoji are no longer part of a line's words
    either: a heart and a victory hand were one line (four in turn muted
    the sender) and six hearts were a pitch, and the app held back a
    fourth different emoji with "You already sent that" (finding F28).
    Tests: `TestLineShapeNeedsALetter`, `TestRepeatHash`,
    `TestWordlessRepeatsMute` and `TestSamePhotoOverAndOverMutes`
    (internal/chat), and the browser tests `room: lines without words
    count by their exact text` (COMPOSER-14) and `images: the same photo
    over and over mutes the sender` (PHOTO-18).
    `BenchmarkPrivateSpamChecks` went from 1,222 to 1,271 ns a message
    (median of 6 runs; 824 B and 6 allocations both times).

12. **The privacy page left out past chats kept on the device.** "Stored
    in your browser" now lists what Drift keeps in the browser: up to 30
    past chats with their last 100 messages, letters, nicknames, blocked
    people, opened view-once photos, the settings, the tab's place and
    the device number. It says Leave removes all of it, earlier visits
    too, except the device number and the settings, and now Leave really
    does: it had missed the old notes key since nicknames came, the tab's
    place, and earlier guest visits, which are other accounts (finding
    F29). Tests: `TestPrivacyNamesWhatTheBrowserKeeps` (internal/site),
    the browser test `entry: a guest saves the card, leaves, and signs
    in` (SESSION-14) and tools/e2e/unit/keys.test.mjs.
    The list first said it was all the browser keeps, but the browser's
    own cache also keeps a face for everyone the person saw, for up to a
    year, with the name in its web address, and Leave did not touch it.
    Now Leave, and a delete that worked, ask the browser to empty Drift's
    cache (`Clear-Site-Data: "cache"`; a delete refused for a mistyped
    name does not, since the person is still signed in), and the page
    lists the faces (finding F36, tests `TestLogoutRevokesEveryToken`
    and `TestDeleteAccount` in internal/auth, `TestClearSiteCache` in
    internal/httpx). A browser that does not support the header keeps
    them until this site's data is cleared, and the page says so. The
    page also said face blurring runs on our server and fonts come from
    Google Fonts; faces are blurred in the browser and the fonts are
    Drift's own, and the page now says so (finding F37, test
    `TestPrivacyNamesOnlyTheOtherServicesUsed` in internal/site).

14. **Long staff names broke apart on a phone.** The staff badge fell to
    a row of its own under a long name, the chat list and chat header
    hid it, and the person sheet's name ran off the sheet. Now a long
    name is cut with "..." and the badge always shows whole beside it,
    on room lines, in the @ list, the chat list and the chat header; the
    person sheet shows the whole name. A long name also no longer makes
    a chat wider than a phone screen, which pushed Leave off it (finding
    F24, test PHONE-14 `phone: a long staff name is cut, never its
    badge`).

15. **Staff could not unmute from a person's card.** The card sheet now
    asks the server who is muted each time it opens, and for someone
    muted it shows "Muted until" with Unmute in place of Mute, as the
    desk's people list does (the two share one loader). Mute stays off
    until the answer comes, so it can no longer cut a 24-hour spam mute
    to 30 minutes by mistake (finding F25, test PERSON-12 `card sheet:
    staff see Unmute in place of Mute on someone muted`).

16. **An open card sheet kept an old Knock.** The Knock on a card sheet
    is now drawn again from what the app knows whenever that person
    changes who can knock, leaves, comes back or knocks on me, on any
    tab, and again when a dropped connection comes back. Once they leave
    it reads "Not here now", and the sheet stays open with Block and
    Report (finding F26, tests PERSON-13 `card sheet: Knock follows
    their setting, their leaving and coming back, and their knock` and
    PERSON-14 `card sheet: Knock is right after my connection drops and
    comes back, and Block keeps their name`). Block on that open sheet
    saved them as "?" in Blocked people when we had no chat, because the
    app no longer knew their name. Now the sheet passes on the name it
    shows (finding F38, checked at the end of the PERSON-14 test).

25. **The Tonight design notes said a chat waits 45 seconds.** The
    rejoin grace is 10 minutes. flows.md, README.md and figma-handoff.md
    in docs/design/tonight now say 10 minutes, and so do the mockup pages
    flows.html and states.html (rebuilt with `node build.mjs`). Their
    .png pictures were shot again with `node shot.mjs` on 2026-12-08, and
    they show 10 minutes too: flows and states at 375 and 1280 px, and
    thumbs/away.png. SPEC.md gave 45 seconds as the default of
    `REJOIN_GRACE` too; it now says 10 minutes, as the code does
    (`internal/config/config.go`).

41. **Letters a failed delete left behind arrived once the ban ended.**
    When deleting a banned person's letters failed, the ban still ran
    (item 10), and `Due` held their letters back, but only while the ban
    ran. So when a shorter ban ended, or staff lifted it, the letters
    arrived after all. The moderator also got an error, and sending the
    ban again counted it twice in karma and the audit log. Now a failed
    delete does not fail the ban: the server logs it, and the moderator
    sees the ban go through. Every janitor sweep (every 10 minutes) now
    deletes the letters not yet delivered from anyone banned, so a failed
    delete is tried again (finding F34, tests
    `TestBanKicksEvenWhenLettersFail` and
    `TestAutoBanIsLoggedEvenWhenLettersFail` in internal/moderation,
    `TestDropPendingFromBanned` in internal/letters, `TestSweep` in
    internal/janitor). Only a ban that ends, or is lifted, before the
    next sweep still lets them through.

44. **A leave was remembered for any room id** (`leaveCmd` in
    `internal/chat/hub.go`). A leave for a made-up id, or for a room the
    person was not in, still went into their list of left rooms. That
    list lives in memory with no limit, and every leave copied all of it
    under the hub's lock. Each such leave also tried a write to
    `room_choices`, which failed for an id with no room and logged a
    warning. A script could add 20 ids every 10 seconds (the command
    limit), 172,800 a day. Now a leave is remembered, and saved, only
    when it took the person out of a room, so the list holds only rooms
    they could pick (finding F54, test
    `TestLeavesOfRoomsOneIsNotInAreNotRemembered`).

48. **`BenchmarkRoomMessage` failed.** Its lines differed only in a
    number, and the repeat check ignores digits, so the sender was muted
    after a few lines. Its lines now differ in a word (`wordLines`, now
    next to the other benchmark helpers in
    `internal/chat/hub_bench_test.go`).

58. **Deleting an account removed the photos its open reports point
    to.** Someone could delete the account to wipe a reported photo,
    then sign in to keep it, and the report card showed a broken image.
    Now the delete keeps what an open report still needs: the image a
    report names, the image of a message a report names, and the
    original or blurred copy linked to either (`MediaReportsNeed` in
    `internal/moderation/repository.go`). Each is taken down and its
    files hidden. Staff can still open it from the report. The owner and
    the people it was sent to cannot, also after Keep my account, until a
    moderator decides. Dismissing the reports leaves it down while the
    account is deleted, also when the delete happens during the
    dismissal: the restore checks the owner in its own write (finding
    F72). The final erase still deletes it. Everything else goes, also
    an image already taken down that no open report needs. The first fix
    kept those too, with the original behind them, so the unblurred
    original behind a copy a moderator removed stayed on disk with
    nothing to delete it (finding F71). The privacy page and
    docs/account-deletion.md say so (findings F62, F71 and F72, tests
    `TestDeleteKeepsWhatReportsNeed`, `TestRestoreAfterTheDeleteLeavesThePhotoDown`
    and `TestEraseRemovesKeptImages` in internal/janitor,
    `TestRestoreLeavesTheFilesHiddenWhenTheRowStaysDown` in
    internal/media, `TestMediaReportsNeed` and
    `TestDismissKeepsADeletedAccountsPhotoDown` in internal/moderation,
    `TestPrivacySaysWhatDeletingAnAccountDoes` in internal/site). Item 60
    lists what is still left.

## Fixed (2026-12-05)

1. **Repeated blocks lowered karma each time.** A block now counts only
   when it is new, and karma counts the people who blocked someone, not
   their blocks: one person blocking ten times counts once. Each karma
   event now keeps who caused it (`actor_id`, database version 6).
   While testing this, a second bug turned up and is fixed: on shutdown
   the karma queue was written in one statement with more values than
   SQLite allows, so the last events were lost.

2. **ffmpeg guessed the voice note's format.** It is now told the format
   the upload check found (`-f matroska` or `-f mov`) and may open only
   files (`-protocol_whitelist file`).

3. **The phone composer was cramped.** On a phone the microphone now
   takes Send's place until there is something to send, as in WhatsApp,
   and the room hint is now "Message the room", which fits even on a
   375 px phone. Text put in the box by the app (a restored draft, a
   suggested opener, "Edit" after a refused message) counts as typing, so
   Send shows for it too. Checked on screen at 375 px.

4. **Gender was shown by colour alone.** A people card now always starts
   its second line with gender in words ("Woman · Loves long walks..."),
   unless the person hides it.

5. **The privacy page was behind.** The date is updated, and "How long we
   keep it" now lists device signals and the karma record.
   **Still open:** "[to be added]" stands for the operator's name until
   the company name is chosen (`SITE_OPERATOR`). This blocks launch.

## Fix (deeper review)

76. **A moderator's Unban of an automatic ban on the same browser is
    undone at the next connect** (`Unban` in
    `internal/moderation/service.go`, `Match` in
    `internal/device/device.go`). Unban takes the unbanned account's own
    devices off the list, but the banned account whose browser it matched
    is still banned, and that browser's id is still on the list. So when
    the unbanned account connects again from that browser, it is banned
    on arrival again, until the first ban ends. Item 31 (b) keeps an
    unbanned account from a similar device match only, as the owner's
    decision named the similar device. It matters when a moderator
    decides that two people really share one browser, such as a family
    computer. Fix, if the owner wants it: let `devices_cleared` skip the
    same-browser match too for that account, or let Unban ask whether to
    trust this browser.
    **Owner's decision (2026-12-09): no change.** A family computer is
    taken to be one person, so a browser on the banned list stays banned
    while the ban it came from runs, even for an account a moderator
    unbanned.

77. **A similar device is matched against the network the account
    signed up from, not the one it connects from** (`AutoBan` in
    `internal/moderation/service.go`, `checkDevice` in
    `cmd/server/main.go`). `users.ip_hash` is set only at sign-up, and
    `AutoBan` passes it to `Match`. So a member who signed up on a campus
    network with a common phone is banned on arrival from home too, if
    someone with the same phone model on that campus network was banned
    in the last 7 days. Item 31 keeps this to the first 7 days of that ban
    and lets a moderator's Unban end it for good, so it matters much less
    now. Fix, if it is seen: pass the connecting address to `Match` (the
    socket handler has it), instead of or as well as the sign-up one.

78. **A same-browser copy keeps a ban a moderator later shortened or
    lifted** (`Repository.Ban` and `Match` in `internal/device/device.go`,
    `AutoTerms`). An automatic ban on the same browser copies the end and
    the 7 days of the ban it matched onto the new account's own list. A
    moderator's later, shorter ban of the first account, or an Unban,
    changes only that account's list, never the copies. So the next
    arrival on that browser, the first account's owner too once the
    shorter ban ends, matches the copy and is banned again until the copy
    ends, maybe for good; and a stranger with the same phone on that
    network is banned on arrival for up to 7 days after the moderator
    ended it. Neither account shows on the evasion list, since a
    same-browser ban names no match. It was so before F106 too (found by
    the review of the 2026-12-08 fixes). Fix, if the owner wants it,
    together with note 76: record which ban a copy came from (a new
    `source_user_id` on `banned_devices`, not `matched_user_id`, so the
    evasion list stays as it is), and let a moderator's ban or Unban of
    that account carry its new end to the copies, or drop them.
    **Fixed (2026-12-09, owner's decision: the moderator decides),
    finding F125.** A same-browser copy now keeps `source_user_id`, and
    a moderator's later ban of that account gives the copies its new end;
    an Unban drops them.


80. **Notes still have smaller tap problems, found while fixing F118**
    (`toast` in `web/core/dom.js`). (a) A note with a button (See on a
    knock, Undo on a pass or a Leave and block) still lets taps on its
    words through to the page under it, for 8.4 to 30 seconds, since a
    stray tap must never undo and a note that only blocked would hide
    the first chat row or Back that long; a small close button on those
    notes would fix it. (b) The notes about a chat (stepped away, asks to
    get closer, a photo captured) and about a letter only close when
    tapped; they could open that chat or the letters, as the mention
    note opens its line. (c) A note drawn under an open sheet is under
    its backdrop, so a tap on it closes the sheet, and an unsaved letter
    or My card edit with it. (d) Notes outlive the session that showed
    them (`endSession` leaves `#toasts` as it is). (e) Putting another
    room on screen (`showRoom` in `web/room/rooms.js`) zeroes the count
    of unseen lines before the feed is redrawn, so a jump button that
    was showing stays on screen with an old count; dropping that line
    fixes it.
    **Fixed (2026-12-09), finding F126.** (a) A note with a button now
    takes taps on its words too, and has a small close button. (b) The
    stepped away, get closer and screenshot notes open that chat, and the
    letter note opens the letters. (c) While a sheet is open the notes
    live inside it (`placeToasts`), so they show over it and a tap on one
    leaves the sheet open. (d) Leave Drift clears the notes
    (`clearToasts`). (e) The line is gone.

## Improve

13. **Karma can be farmed, or turned on someone, with extra accounts.**
    Nothing acts on karma yet, so this matters once something does. With
    today's placeholder numbers: idling two hours a day reaches "trusted"
    in 5 days from time online alone; a person with a second account can
    reach it in about a day (knocks answered, long chats and getting
    closer, all with their own second account); and seven brand-new
    accounts blocking someone push them to "low" in a day. Fix, when the
    rules are set: record the other person for knock answered, long chat
    and got closer, and count each person once, as blocks now are; give
    time online far fewer points than what other people do for you; and
    let blocks from brand-new guests count less, as auto-hide already does
    for reports (it ignores guests younger than 30 minutes).

17. **A waiting knock cuts off a long name on a phone**
    (`web/room/thread.js` knockPanel, `.knock-from b` in style.css). Its
    first line ("You knocked on {name}", or "{name} knocked") cannot
    wrap, because names have no spaces, so the end of a long name is
    hidden at the edge of the screen. Seen with a 32-character name at
    375 px. Fix: let that line break anywhere (`overflow-wrap: anywhere`),
    as the person sheet's name now does.

18. **A second room line from the same person starts 4 px to the right
    of the first** (`web/v2.css:238-239`). v2.css makes both the face
    (`.line .avatar`) and the space that stands in for it on later lines
    (`.avatar-gap`) 36 px. But feed.js draws the face with an inline size
    of 32 px (`avatar(person, 32)`), which wins, and the space stays 36
    px. Measured with the app's CSS: the text starts at 60 px on the first
    line and 64 px on the next. Fix: one size for both.

19. **Unmute on someone who is not muted still tells them a mute was
    lifted** (`internal/moderation/service.go` Unmute,
    `internal/chat/staff_hooks.go` Hub.Unmute). The server does not
    check that a mute is running: the person gets "A moderator lifted
    your mute. You can write again." and the audit log gets an Unmute
    row. The card sheet and the desk now offer Unmute only while a mute
    runs, so this happens only when a mute ends between loading the list
    and the tap. Fix: when no mute is running, send no notice and write
    no audit row.

24. **Someone can be kept from their own name for up to 10 minutes.**
    The server now holds a name while its owner may come back (item 8),
    and it cannot tell the owner from a stranger. So a guest who starts
    again as a new card with the same name is refused with "someone here
    is using that name" until the rejoin grace ends: after their 24-hour
    login ran out and their connection then dropped, on a second device,
    or after clearing the browser. Before, they got the name at once and
    their old session ended. Fix idea: let "Continue as" send the old
    login, even one that has run out, as proof that this is the person
    the name waits for, and give the name to them.
    The other side of `NAME_HOLD_AFTER` (item 8, finding F35): a first
    visit shorter than a minute holds no name, so if that first
    connection drops, a stranger can take the name before its owner is
    back. A reload later in the visit stays safe: a new tab or socket
    that takes over goes on with the same visit, and a short return
    after a drop keeps the hold that was running. Staff cannot see which
    names are held; a count on the desk's overview page would help.

26. **Finding a line's words is most of the cost of the spam checks**
    (`lineShape` in `internal/chat/safety.go`). Every room line, private
    message and letter runs it. For a 14-word pitch it takes about 890 ns
    of the 1,271 ns that `BenchmarkPrivateSpamChecks` measures, and 5 of
    its 6 allocations: `filter.Normalize` lowers the case and splits the
    words, then `strings.Map`, `strings.Fields` and `strings.Join` go
    over the line again. Fix idea: one pass that writes the words
    straight into one buffer, checked with that benchmark.

27. **The repeat rule can still be dodged by a client that is not the
    app.** It can change a line a little (two fire emoji, then three),
    take turns between two lines, or upload the same picture again to
    get a new id (uploads are limited to 20 per 10 minutes). Lines with
    words have the same weak spot ("lol", "loll"), and the rate limit
    still holds everyone to 30 lines a minute. Fix idea, only if this is
    seen: compare pictures by a hash of the file; that needs the
    picture's row before the rate limit, so one more database read for
    every photo sent. And if a "send again" photo button ever comes
    back, it needs the same check as the message box, or people will be
    muted with no warning.

30. **The Leave Drift sheet does not say what this browser forgets**
    (`leaveDriftHelp` in `web/core/words.js`). It says "Your chats end
    for everyone. A guest can't come back to this card, and Drift deletes
    it later." (until F87 on 2026-12-08 it said the card was "gone for
    good", which was not true). But Leave also removes
    past chats, nicknames, the blocked list and the letters a member
    received, which the server never sends again. Since item 12 it does
    so for every card kept in this browser, so someone who shares a
    computer can lose letters when another person presses Leave. Fix: add
    one plain line, such as "This browser forgets your past chats,
    letters, nicknames and blocked list."

32. **Lifting a ban leaves the automatic bans it caused** (`Unban` in
    `internal/moderation/service.go`). Unban drops only that account's
    devices. Accounts Drift banned by itself for matching it stay banned:
    a similar device for up to 7 days, the same browser until the old
    end, which can be forever. The similar-device ones also leave the
    desk's evasion box, which lists them only next to a running ban. So a
    ban lifted as a mistake still keeps the same person, or a stranger
    with the same phone, out, and only the audit log shows it. Fix idea:
    keep which ban every automatic ban came from, and when a ban is
    lifted, offer to lift those too.

33. **A ban through an alt's browser does not show in the evasion box**
    (`Match` in `internal/device/device.go`). A browser that matches the
    copied browser id of an alt Drift banned for at most 7 days gets
    that alt's short ban, with nothing to say which first ban it came
    from. Match prefers a browser id over a similar device, so this
    happens even on the first account's own network. The ban shows only
    in the audit log, so "Same ban as" cannot reach it. Fix idea: when
    the matched row names a first ban, the new ban names the same one,
    so the box lists it too.

34. **"Same ban as" counts a second karma ban** (`Ban` in
    `internal/moderation/service.go`). An account Drift banned by itself
    gets karma "banned" (-100). When a moderator then gives it the whole
    ban, it gets a second one: -200 for one ban. Nothing acts on karma
    yet, but the desk shows the score. Fix idea: do not count "banned"
    again for an account that is banned already.

35. **"Same ban as" works out the length on the moderator's clock**
    (`banLike` in `web/desk/moderation.js`). The desk turns the first
    ban's end into minutes with the browser's clock, and sends anything
    longer than the server's longest timed ban (a year) as permanent. A
    clock that is off by some minutes moves the end by that much, and a
    ban of almost exactly a year can become permanent. If the first ban
    ends while the confirm is open, the server's raw "send minutes (1 to
    525600)" message shows. Fix idea: a server route that copies the
    matched ban itself, from `banned_devices`.

36. **A moderator's ban writes its end in the server's local time**
    (`Ban` in `internal/moderation/service.go`). The audit log says
    "until 2026-12-14 14:22:48" with no time zone. A timed ban and the
    network ban use the server's own zone, while a permanent ban and an
    automatic ban use UTC, as the database does. On a server set to UTC
    they agree; on any other they are hours apart. Fix: write every end
    in UTC.

37. **While Leave and block can be undone, the person blocked can still
    tell it was a block** (`internal/chat/blocks.go`,
    `internal/chat/private.go` and `register` in
    `internal/chat/lifecycle.go`). For those 15 seconds their page says
    the blocker stepped away, but four things are not like a real step
    away. This is not new: before item 7, the chat ended at once. Each
    needs its own fix:
    - A message gets "this person is not available", and Get closer gets
      "you need an open chat with them first". After a real step away,
      both get "they stepped away for a moment". Fix: give the
      stepped-away refusal (`errAway`) in `reachableLocked` and
      `openPeerLocked` while `Hub.held` has their chat.
    - A reload shows the chat ended, because `register` lists only the
      chats in `h.doors`. After a real step away, the chat is listed as
      away with their card. Fix: list a kept chat to the person blocked
      the same way, from `Hub.held`. Then Undo could also take the
      person blocked back on a new connection, which item 39 rules out
      today.
    - If they block back, `settleHold` sends them `door_closed` (`left`)
      at once. A block on someone who really stepped away sends only a
      leave. Fix: do not send it when their own block took the kept
      chat; their page has already ended it.
    - The chat ends exactly 15 seconds later and, between members, with
      no letter offer. A real step away ends 10 minutes after the drop,
      and between members it offers a letter. This one cannot be hidden
      without keeping the chat for the whole rejoin grace and, between
      members, offering a letter.

38. **Undo after Leave and block does not bring back a letter from an
    earlier chat** (`block` in `internal/chat/blocks.go`). A block drops
    the notes that let two members write one letter after a chat ended
    (`forgetEndedLocked`), and Undo does not put them back. This only
    matters when the same two members had another chat that ended less
    than a day before. Fix: drop the notes only when the kept chat really
    ends (`settleHold`). Also, if the server stops during the 15 seconds,
    that block is never counted in karma. Counting it at shutdown first
    needs a new shutdown order. `run` in cmd/server/main.go does not wait
    for `Hub.Close`: net/http starts it in a goroutine and moves on, and
    the database closes when `run` returns. The karma recorder also stops
    on the signal, before the hub closes. So the recorder needs its own
    context, stopped and drained after the hub has closed and before the
    database closes, like `message.Writer` and `user.LastSeen`, and `run`
    must wait for `Hub.Close`. Only then can `Hub.Close` count each kept
    block that was new (`takeHoldLocked` and `karmaBy`; not
    `settleHold`, which takes `h.mu`, and `Close` already holds it). The
    same order already loses the time-online karma of everyone still
    connected when the server stops: their sockets close, and the time is
    counted after the recorder has stopped.

39. **Undo after the blocker's own connection came back brings the chat
    back ended** (`unblock` in `internal/chat/blocks.go`). The server
    gives the chat back only to the same two connections. If the
    blocker's phone loses its connection and gets it back within the 10
    seconds, the page still has the chat, but Undo brings it back ended
    and they must knock again. Fix idea: match the blocker by user, not
    by connection. The other side must stay the same connection, since a
    reload there has already drawn the chat as ended.

40. **A block from a card or a knock still has no Undo on its toast**
    (`blockPerson` in `web/room/people.js`). The design says "Blocking
    always has Undo for 10 seconds" (docs/design/tonight/README.md, rule
    6, and "Undo toast (block-card)" in flows.md), but that toast says
    "Undo it in Me, Blocked people." Fix: give the card block the same
    kept chat and Undo as Leave and block (`undo` on `block`).

42. **A private chat still marks any name that is online as a mention**
    (`richText` in `web/room/thread.js`). Room lines now mark only the
    people in their room (finding F40), but a private chat gives no room,
    so "@name" there is drawn as a mention for anyone online, though only
    two people read it. Fix: in a private chat, mark only its two people.

43. **The room box's repeat check uses the room shown when the page was
    drawn** (``guarded(`room${state.roomId}`, ...)`` in
    `web/room/shell.js`). Switching rooms in the Rooms sheet does not draw
    the box again, so the same line sent in two rooms counts as a repeat,
    and the page can answer "You already sent that" where the server,
    which counts per room, would take it. Fix: read the room when the
    line is sent.

45. **Turning Hide my city off does not put the person back in their
    city's room until they reconnect** (`UpdateUser` in
    `internal/chat/presence.go`). Turning it on now takes them out at once
    (finding F42). SPEC.md says so. Fix: on turning it off, open the
    city's room again (`placeRoomsFor`), join it, and send `places`.
    A tag added to the card waits for the next connect the same way,
    while taking one off now leaves its room at once (finding F53). The
    same fix works for it: open the tag's room (`tagRoomsFor`) outside
    the hub lock, add it to the person's tag rooms, join it, and send
    `places`.

46. **The Lounge's title has no "38 here"** (`roomHead` in
    `web/room/rooms.js`). The design wants "London lounge, 38 here"
    (docs/design/tonight/README.md, Lounge). The page now knows who is in
    each room (`web/core/roompeople.js`), so the count is the size of the
    room on screen's list, or everyone online in the main room. It must
    not be built from cards, which would count people who left the room.
    Count yourself in: the list a joiner gets can leave them out, and
    others who joined in the same second, until the next batch (finding
    F55).

47. **Tonight's "here now" counts people the list hides** (`hereCount` in
    `web/room/tonight.js`). With no place, it counts every card, including
    people set to "Nobody right now", whom the list leaves out. With a
    place it counts by the city and country on cards, which is by design
    (Tonight is about the city), but it is not the city room's count:
    people who left the city room are counted. Fix: count the people the
    first section shows.

49. **Room calls come back plain after a restart** (`entryEvent` in
    `internal/chat/images.go`). The room's history is loaded again from
    the database, which keeps no `call` mark (nor `filtered`). SPEC.md
    and docs/room-calls.md say so. Fix, if it matters: a `call` column on
    messages.

50. **Old accounts may already be called "any", "all", "everyone" or
    "here"** (`isReserved` in `internal/user/model.go`). The new rule
    (ENTRY-35) only stops new names. Such a name looks like a call in the
    @ list and in lines that name the person. Nothing is faked, since the
    page draws calls only from the server's mark, but it reads oddly.
    Fix: find these accounts and ask them to pick a new name, or rename
    them on their next sign-in.
    The look-alike rule for I, l and 1 (finding F59) refuses more names,
    such as `AII`, `OfficiaI` and `ALI`, and old accounts may have them
    too. A member keeps such a name, since nothing checks it again after
    sign-up. A guest removed after a day away signs up again, so a
    returning guest with such a name is asked to pick another. Finding
    F74 refuses a few more spellings of "official" the same way, such as
    `Offic1aI` and `Drift_OffIciaI`.

51. **Most of a room line's allocations are its frame** (`roomLineFrame`
    in `internal/chat/protocol.go`). Of the 21 allocations of a plain
    line, about 12 are the frame: each field is boxed into a `[]any`, and
    `encoding/json` allocates again for each field by reflection. About 5
    more are the repeat check (`lineShape`: `filter.Normalize`,
    `strings.Fields`, `strings.Join`). A call adds 5 more, for its three
    extra fields. Profile: docs/perf/data/room-calls.txt. Fix: write the
    frame with `strconv.AppendUint` and a JSON string writer into a
    buffer the hub reuses, and test it against `encode` for every kind
    of text; measure with `BenchmarkRoomLineCalls`.

53. **The audit log calls an erased account's actions automatic**
    (`actorName` in `web/desk/desk.js`; `mod_actions.actor_id` is `ON
    DELETE SET NULL`). When an account is erased for good (a guest the
    sweep removes, or a deleted account once `DELETED_ACCOUNT_DAYS` runs
    out), its audit rows lose their actor, and the desk shows a missing
    actor as "Drift, automatically". So a "Deleted account" row then reads
    "By Drift, automatically", and so do the bans of a staff member who
    was erased. It was the same before accounts were kept. Fix: store the
    actor's name on each row when it is written, as `target_name` is, and
    say "a former member" when the actor is gone.

54. **A socket that connects during a delete can stay open**
    (`Accounts.Delete` in `internal/janitor/accounts.go`, `register` in
    `internal/chat`, `Resume` in `internal/auth/service.go`). The delete
    revokes the token in the database first, then the hub ends what it
    holds. A connection that passed `Resume` just before the commit and
    registers just after `EndAccount` is not ended. The hub then holds
    the account's row as it was before the delete, and `Resume` answers
    anyone online from that copy. So until the socket drops, the old
    token works again, for HTTP and for another connect, and the account
    can still chat, knock and change its card. Uploads, letters, a new
    password and Save my card check the table, so they are refused
    (findings F60 and F61). Once the socket drops, the next request reads
    the table and is refused. A ban and Logout have the same gap. Fix:
    check the token version again when the hub registers a connection,
    under the hub lock, or let the hub remember ended accounts for a
    minute.

    The review of the 2026-12-08 fixes found two more cases of the same
    gap. A member who signs in takes their name back from a guest
    (`claimName`, note 65), but a guest whose reconnect passed `Resume`
    just before the revoke registers after `Leave` ran, and stays online
    with the name until that socket drops. And any ban, Leave or name
    take-back that lands between a socket's `Resume` and its `register`
    is lost the same way. The fix above covers all of them. A `Resume`
    that comes after a ban, while the banned socket is still closing, is
    now refused (F107). A socket that passed `Resume` before the ban
    still gets in, as above.

55. **Create account and Save my card tell anyone that an email belongs
    to a deleted account** (`explainTakenEmail` in
    `internal/auth/account.go`). This is the owner's choice (decision D2
    in docs/account-deletion.md): most people who see it deleted the
    account themselves. The old words, "email already registered",
    already said that an account has the email; the new ones also say it
    was deleted. Fix, if it matters: say "This email is taken. If it is
    yours, sign in." in both cases.

56. **A restored account's old room lines come back after a restart**
    (`Recent` in `internal/message/repository.go`). The delete takes the
    account's lines out of each room's memory, and `Recent` skips the
    lines of deleted accounts. After Keep my account, `Recent` takes them
    again, so the next restart shows lines the room had already dropped.
    They were public lines, so nothing private comes back, but it is odd.
    Fix: hide the room lines (`hidden_at`) at the delete, which keeps them
    for reports, and leave them hidden on a restore.

57. **The evasion box does not say an account is deleted**
    (`GET /admin/evasion` in `internal/moderation/handler.go`,
    `evasionItem` in `web/desk/desk.js`). A deleted account that matches a banned device
    is still listed under "Possible ban evasion", with no word that it is
    switched off. Report cards say so (DESK-49). Fix: send `deleted_at`
    with the rows and show "Deleted by its owner" there too.

60. **An image a delete kept for a report can outlive the report**
    (`keepForReports` in `internal/janitor/accounts.go`, `restoreImage`
    in `internal/moderation/service.go`). The delete keeps what an open
    report still needs (item 58, finding F62). Once the moderators close
    those reports, nothing clears it up. While the account stays deleted,
    a dismissed report, or one acted on without removing the image
    (Remove message, say), leaves the image, row and hidden files, until
    the final erase, which never comes while `DELETED_ACCOUNT_DAYS` is 0.
    After Keep my account, a dismissal brings back only the image the
    report names: the original behind a reported blurred copy stays down,
    so its owner cannot open it, and an image kept for a report on its
    message stays down too. That keeps personal data no report needs, and
    takes a cleared photo away from the people it was sent to. Fix: when
    the last open report about such an image closes, delete it and its
    linked rows and files if the owner is still deleted, or bring them
    back with it if the owner kept the account. Or let the janitor delete
    the hidden images of deleted accounts that
    `moderation.MediaReportsNeed` no longer names. The retention job
    (finding F64) leaves them alone too: it never deletes an image that is
    taken down, so the moderators decide what happens to it.

61. **The terms still say every image is deleted after the retention**
    (section 6 of `terms` in `internal/site/legal.go`). A card photo is
    kept while it is on the card, and an image sent again stays until
    the retention after that send (finding F64). The privacy page and the
    /anonymous-chat page now say so. The terms were left as they are: a
    change to the terms means a new date and asking everyone to agree
    again (their section 11, `user.TermsVersion`), which is the owner's
    call. Fix: with the next change to the terms, write "Messages and
    letters are deleted automatically after {retention}, and the photos,
    voice notes and GIFs you send {retention} after you last sent them.
    Your card photo stays while it is on your card.", and update the date
    and `user.TermsVersion`.

    Owner's decision (2026-12-08): images are kept as they are for now,
    and the terms stay as they are; the owner will come back to it
    later. Nothing to do until then.

62. **A message that sends an old image again can lose its saved row**
    (`PurgeMedia` in `internal/janitor/janitor.go`, `Writer` in
    `internal/message/writer.go`). Messages are saved in the background,
    up to 20 ms after they go out. The retention job keeps an old image
    while a saved message from after the cutoff shows it, but it cannot
    see a message still waiting in the writer's queue. The app always
    uploads a photo afresh, but the API lets a person send one of their
    own images again by `media_id`. If such a message names an image
    older than the retention just as the job deletes it, the message
    still reaches the other person, but its insert fails on the image's
    foreign key and the writer drops the row, with an error in the log.
    The other person then cannot report it ("message not found"). Fix: let
    `Attach` refuse an image older than the retention minus an hour, so
    no new message can name an image the job may delete; or let
    `InsertBatch` store a missing image as NULL, as the foreign key does
    when an image goes after its message.

63. **A photo a moderator removed can be sent again by its owner**
    (`Attach` and `AttachBlurred` in `internal/media/service.go`,
    `RemoveMedia` in `internal/moderation/service.go`). Remove takes down
    only the image it names, and bans its hash. A blurred copy carries
    its original's hash, but removing the copy leaves the unblurred
    original live. `Attach` checks only that the image is the sender's
    and not taken down, and `AttachBlurred` makes a new copy after the
    same check. Neither checks the hash ban: only uploads do. So the
    owner can send the original again by `media_id`, unblurred, or a new
    blurred copy of it. Someone else's earlier upload of the same file
    can be sent again the same way. The app always uploads a photo
    afresh, so this needs the API. It matters because the ban is meant to
    stop the image coming back (SPEC: "the image's hash banned forever"),
    for example a photo shared without consent. Fix: let `Attach` and
    `AttachBlurred` refuse an image whose hash is banned (`IsHashBanned`,
    one lookup per image sent); or let a removal with a hash ban take
    down every image with that hash, the original included.

66. **A restore and an account delete that cross can leave a hidden file
    with no row** (`Service.Restore` in `internal/media/service.go`,
    `Accounts.Delete` in `internal/janitor/accounts.go`). To bring back an
    image that reports took down, Restore moves its files back to the
    served folder one by one, and then updates the row (finding F72). The
    owner's Delete my account may delete the row at that moment. It then
    deletes the files by name, folder by folder, also one by one. The two
    can cross: the delete looks in the served folder before Restore moves
    a file there, and in the hidden folder after Restore moved it out.
    Restore then finds the row gone and hides the file again. The file
    stays on disk with no row, and nothing ever deletes it. Nothing can
    serve it either, since every read needs the row. It needs a
    moderator's dismissal and the owner's delete within the same few
    microseconds. Fix: a lock per file key in `media.Service`, taken by
    Restore, Hide and the file delete, or a job that deletes files with no
    row.

67. **A place room can close between the connect and hello**
    (`placeRoomsFor` in `internal/chat/places.go`, `register` in
    `internal/chat/lifecycle.go`). The socket handler finds the person's
    place and tag rooms open, then reads their room choices and upgrades
    the socket before it registers. If the sweep closes one of those rooms
    in that gap (nobody was in it for 10 minutes), hello leaves it out and
    the server does not put the person in it. The room is still theirs
    (`c.places`), so a join is let in once it opens again, but the page
    does not know the room until the next connect. The gap is a few
    milliseconds and the sweep runs once a minute, so this is rare, and it
    was there before F75. Fix, if it matters: have `placeRoom` move an
    empty room's `emptySince` to now when it hands the room out, so the
    sweep waits.

70. **A removed message still counts in "N new".** `forgetLine` in
    `web/room/rooms.js` takes a removed line out of the rooms not on
    screen, but does not lower `unseen`. So the Rooms sheet keeps saying
    "1 new" for a line that is gone, also after it is opened again. The
    review of F83 found it (a line to #cricket, then a `removed` frame
    for it). Fix: when a removed line is one of the counted ones (the
    newest `unseen` lines of that room), lower the count and redraw that
    row's note with `showUnseen`.
    **Fixed (2026-12-09), finding F127.** `forgetLine` lowers the count
    when the removed line was a counted one, and the row's note goes at 0.

71. **The page does not undo a Leave or Join the server refuses.**
    `leaveRoom` and `join` in `web/room/rooms.js` change `joined` before
    the server answers. When the server refuses one (for example "slow
    down" above 20 commands in 10 seconds), the page and the server
    disagree: the sheet shows a room as joined that the server has left,
    and a line sent there gets "join the room before sending to it". A
    held Enter on Leave made this easy until the F83 fix; fast tapping
    can still do it. Fix: send them with `sendForReply`
    (`web/core/socket.js`) and put the room back when the answer is a
    refusal.
    **Fixed (2026-12-09), finding F127.** Leave and Join go with
    `sendForReply`; a refusal (too fast, or a room no longer theirs) puts
    the room back as the server has it.
    **Follow-up (2026-12-09), finding F128.** The review of that fix found
    the page took any refusal with those codes as the answer, such as a
    refused message, and undid a Leave or Join the server had made. A
    refused join or leave now names its `command` and `room_id`, and the
    page waits for that frame only.

72. **Socket refusals show the server's words as they come.**
    `web/session/frames.js` shows an `error` frame with `toast(f.error,
    true)`, so a refusal reads in lower case with no full stop ("rooms
    are text only; send photos in a private chat", "they only take knocks
    from members"). F85 fixed the same for photos, voice notes and the
    desk with `toastError`. Fix: pass the words through `asSentence`, and
    check one refusal's exact words in a browser test (Playwright's
    `hasText` ignores case; use `exactToastSeen`).
    **Fixed (2026-12-09), finding F127.** The words go through
    `asSentence`; a browser test checks one refusal exactly.

73. **A photo that cannot be fetched says "Failed to fetch."**
    `fetchImage` in `web/media/private-image.js` does not catch a network
    failure, so the browser's own words reach the toast. `web/core/api.js`
    says "Could not reach Drift. Check your internet connection and try
    again." for the same case. Fix: catch it the same way.
    **Fixed (2026-12-09), finding F127.** `fetchImage` says the same words
    (`NO_NETWORK`, now shared from `web/core/api.js`).

74. **The Blur faces help for GIFs is not in words.js.** `media.js` has
    "GIFs can't be blurred" written in the code and picks it by file type.
    For a GIF the server turns into a still photo, blur works, but the
    help still says it cannot. Fix: move the words to `web/core/words.js`
    and pick them by the upload's `animated`, as F86 does for the Open
    once line.
    **Fixed (2026-12-09), finding F127.** The words are `gifNoBlur` in
    words.js, and the upload's `animated` picks them: a GIF that arrives
    still says nothing and can be blurred.

75. **The design boards have no moving-GIF case.** The send-sheet board
    (docs/design/tonight, panels-photos) shows only a still photo, with
    "every copy carries their name". Since F86 a moving GIF says it does
    not carry their name, and the viewer says "Marked with your name"
    only on a still photo someone else sent. Fix: add the GIF state to the
    board when it is next redrawn.
    **Fixed (2026-12-09).** The board has the send sheet for a moving GIF
    and a moving GIF open in the viewer.

## Checked and fine

- The new `/admin/karma` endpoint is staff-only, and its ids are checked.
  Scores appear nowhere else.
- Every new query uses placeholders; the desk builds the karma tag as
  text, so nothing from the server can run as script.
- Text colours pass WCAG AA (4.5:1) on the black page. The lowest are
  the red accent, 6.2:1 (the dot in "Drift." and the black numbers on
  the red unread badges), and the grey `--muted` (#8F8F8F), 6.5:1. The
  7.5:1 first written here was the old grey on the old dark background
  (#0E0F13), before the black look of 2026-12-06. One place drew text
  fainter than its colour, an ended chat's row; that is fixed (item 69).
- Every karma event was seen working live with bots; a guest and a member
  doing the same thing get the same score.
- Every staff page and action needs a moderator or admin, nobody can act
  on someone of their own rank or above, and a role change reaches a live
  connection at once. One part waits: a new moderator's room calls
  (`@all`, and `@any` without limits) start at their next connect.
- Sign-in: an unknown email takes as long as a wrong password, logins are
  limited by address and by email, and tokens must be signed and unexpired.
- One report per person per item (the database enforces it), and a report
  that is already closed cannot be dismissed again.
- The sign-in token in the socket's address never reaches a log (the
  server logs no requests), and the profiler and metrics may only listen
  on the machine itself.
- GIFs are fetched only from the library's own hosts (redirects too),
  with a size cap and a timeout.
- Photos are measured before they are decoded, and animations have frame
  and pixel caps, so a small file cannot blow up memory.
- The vendor file route cannot leave its folder.
- The shared sender drops a socket that falls 256 lines behind, so one
  slow reader cannot hold memory.
- The browser app builds every screen from text nodes: nothing the server
  sends becomes HTML.
- Database upgrades run in one transaction, so a failed one changes
  nothing.
- The retention job (finding F64) does not keep the images in a report's
  earlier lines, only the one the report is about. That is fine: the desk
  shows earlier lines as text only (a photo without words shows as
  "Photo"), so the moderators never see those images.
