# Deleting an account

Written 2026-12-07. This page says what happens when someone deletes their
Drift account, why it works this way, and what must be decided before
launch.

## In short

- Delete my account switches the account off. It does not remove it.
- The person can bring it back by signing in with their email and
  password, and tapping Keep my account.
- Their chats end at once, and their photos, voice notes and letters are
  deleted at once. Those never come back. The one exception is a photo or
  voice note that an open report still needs: it is kept, taken down, for
  the moderators.
- How long a switched-off account is kept before it is erased for good is
  a setting, `DELETED_ACCOUNT_DAYS`. Today it is 0, which never erases it.
  **It must be set before launch.** We suggest 28 days.

## What happens at the delete

The person opens Me, then Account, then Delete my account, and types
their own name. The sheet says, before they type: the account is switched
off at once; its photos, voice notes and letters are deleted, but a photo
or voice note that a report still needs is kept, hidden, for the
moderators; signing in with the email and password brings it back; if
they forget their password, it cannot come back (Drift has no password
reset yet). Once `DELETED_ACCOUNT_DAYS` is set, the sheet and the note
after the delete also say that signing in brings it back only within that
many days, and that after that it is erased for good.

**Ends or goes at once:**

- Every session. The token stops working, and the browser forgets the
  account, as Leave Drift does.
- Every open chat and every knock. The other person sees the chat end at
  once, as if they left. Nobody waits the usual 10 minutes for a rejoin.
  No letter is offered, either way.
- A chat set aside by Leave and block, waiting for Undo.
- Photos, voice notes and files they uploaded: the rows and the files,
  except those an open report still needs (below).
- Letters they sent and letters sent to them.
- Their lines in the rooms. A restart does not bring them back.

**Kept, switched off, with the account:**

- The card and settings, blocks, room choices, the staff two-step secret,
  karma, device signals, reports and the audit log.
- Room messages stay in the database for reports, and are deleted on the
  usual schedule (`DATA_RETENTION`).
- The email stays taken. Create account or Save my card with it says:
  "this email belongs to an account that was deleted. Sign in with it to
  bring the account back". No new member can take the name. A guest still
  can, as with any member who is offline (review note 65).
- A photo or voice note that an open report still needs: the one a report
  names, the one in a message a report names, and the original or blurred
  copy linked to either. Each is taken down: any file it still has moves
  where nothing serves it. Staff can still open it from the report. The
  owner and the people it was sent to get "this image was removed", even
  after Keep my account, until a moderator decides. Remove photo deletes
  its files. Dismissing the reports on an image leaves it down while the
  account is deleted, also when the delete happens during the dismissal,
  and brings it back once the owner has kept the account. The original or
  copy linked to it, and an image kept for a report on its message, stay
  down. Without this, a person could wipe the evidence by deleting the
  account and keeping it again. An image already taken down that no open
  report needs is deleted with the rest, such as a blurred copy a
  moderator removed and the original behind it: nothing else would ever
  delete it (review note 58).

**Others:**

- A deleted account cannot get or send letters.
- A token of a deleted account never works, even one made after the
  delete. Only Keep my account brings the account back.
- A request that started just before the delete and finishes after it
  changes nothing: an upload (photo, blurred copy, voice note or GIF) is
  refused and its files are removed, and so is a new password or Save my
  card.
- Moderators can still act on its reports, since it can come back:
  Remove message, Remove photo or voice note (the image is kept, above),
  and ban it, so it stays out if it comes back. Its report cards say
  "Deleted by its owner on (date)." and leave out Mute and Kick, which do
  nothing while it is switched off. Once it is erased for good, a card
  about it offers only Dismiss: its lines and images went with it.
- A deleted staff member leaves the staff list. They come back with their
  password, and with a two-step code if their two-step sign-in is on.
  Staff tools stay locked until it is on (`STAFF_TWO_STEP`).
- The audit log records the delete and the bring-back
  (`delete_account`, `restore_account`), with the owner as the actor.
- The control panel does not count a deleted account as a member.

**Guests:** the page offers Delete to members only. A guest's way out is
Leave Drift. If a guest is deleted through the API, it is switched off
the same way, and the guest sweep removes it later.

## Bringing it back

Signing in to a deleted account with the right password, after the ban
check and the staff code, says "You deleted this account on (date)." with
a Keep my account button. Once `DELETED_ACCOUNT_DAYS` is set, it goes on:
"It is erased for good on (date)." Nothing comes back until the button is pressed:
a sign-in alone never brings an account back by accident. X warns that
linked-app logins once brought accounts back by mistake, and Facebook uses
a "Cancel deletion" button for the same reason (sources below).

Keep my account signs in again with `restore`. The account is back with
its name, card and settings. A wrong password says only "Wrong email or
password", so a stranger learns nothing. Staff whose two-step sign-in is
on type a fresh code for that second sign-in, since each code works once.

## How long a deleted account is kept

The janitor sweep erases a deleted account for good
`DELETED_ACCOUNT_DAYS` days after the delete. 0 (the default) keeps it
until the owner of Drift decides. Before launch there are only test
accounts, so 0 is fine. **Before launch it must be set.** The privacy page
follows the setting: while it is 0, the page says the time "is not set
yet" and that it will say before Drift opens to the public; once it is
set, the page says the number of days. So does the app: hello sends the
days (`keep_deleted_days`), and the delete sheet and the note after the
delete say "within (days)"; the `account_deleted` answer sends `erase_at`,
and the sign-in note says on which day the account is erased. While the
setting is 0 they name no limit.

Why it must be set:

- **EU GDPR:** erase "without undue delay" ([Art. 17](https://gdpr-info.eu/art-17-gdpr/)),
  keep data no longer than needed ([Art. 5(1)(e)](https://gdpr-info.eu/art-5-gdpr/)),
  and tell people how long you keep it
  ([Art. 13(2)(a)](https://gdpr-info.eu/art-13-gdpr/)). In its 2025 report
  the EDPB named apps that let people delete an account but kept it
  inside as a problem ([EDPB report, Feb 2026](https://www.edpb.europa.eu/system/files/2026-02/edpb_cef-report_2025_right-to-erasure_en.pdf), pages 13, 19, 22).
- **UK GDPR:** the same rules. The ICO suggests a 28-day period, so the
  answer is always inside one calendar month
  ([ICO, right to erasure](https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/individual-rights/individual-rights/right-to-erasure/)),
  and says "You must not hold personal information indefinitely, 'just in
  case'" ([ICO, content moderation](https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/online-safety-and-data-protection/content-moderation-and-data-protection/how-long-should-we-keep-personal-information-for/)).
- **India, DPDP Act 2023:** erase when consent is withdrawn or the purpose
  is served, unless a law needs it kept (section 8(7); section 12(3),
  [text](https://dpdpa.com/dpdpa2023/chapter-3/section12.html)). The main
  duties start on 13 May 2027
  ([PIB](https://static.pib.gov.in/WriteReadData/specificdocs/documents/2025/nov/doc20251117695301.pdf)).
- **California, CCPA:** say how long each kind of data is kept, and keep
  it no longer than reasonably necessary
  ([statute](https://cppa.ca.gov/regulations/pdf/ccpa_statute.pdf),
  s.1798.100(a)(3)). Drift is probably too small to be covered at first.
- **App stores:** Apple says "only offering to temporarily deactivate or
  disable an account is insufficient"
  ([Apple](https://developer.apple.com/support/offering-account-deletion-in-your-app)).
  Google Play says switching an account off "does not qualify as account
  deletion" ([Google Play](https://support.google.com/googleplay/android-developer/answer/13327111?hl=en)).

28 days is suggested: it follows the ICO, and matches Bumble (28 days) and
Grindr ("generally deleted within 28 days"). 30 days can run past one
month when the request comes at the end of January.

## What other apps do

| App | Wait before it is final | How to undo |
|---|---|---|
| Instagram, Facebook | 30 days | Sign in ("Cancel deletion" on Facebook) |
| Snapchat | 30 days (180 in India) | Sign in; support cannot do it for you |
| X | 30 days | Sign in and confirm |
| Discord | 15 days | Sign in, Restore Account |
| Bumble | 28 days | Through support |
| Tinder, Hinge, Grindr | none | No undo; "pause" is for breaks |
| Reddit, Telegram | none | No undo |

Social apps wait 15 to 30 days and undo by signing in. Dating apps have no
undo, but offer a pause. Almost all keep a small record so banned people
cannot come straight back.

Sources: Instagram ([delete](https://www.facebook.com/help/instagram/139886812848894?locale=en_US),
[cancel](https://help.instagram.com/1236964017529717)),
Facebook ([help](https://www.facebook.com/help/224562897555674?locale=en_US)),
Snapchat ([delete](https://help.snapchat.com/hc/en-us/articles/7012328360596),
[reactivate](https://help.snapchat.com/hc/en-us/articles/7012367354132)),
X ([reactivate](https://help.x.com/en/managing-your-account/how-to-reactivate-x-account),
[deactivate](https://help.x.com/en/managing-your-account/how-to-deactivate-x-account)),
Discord ([restore](https://support.discord.com/hc/en-us/articles/115003114091)),
Bumble ([help](https://support.bumble.com/hc/en-us/articles/28784017124381-Deleting-your-account)),
Tinder ([delete](https://www.help.tinder.com/hc/en-us/articles/6956972185229-Delete-your-Tinder-account)),
Hinge ([delete](https://help.hinge.co/hc/en-us/articles/115004020968-How-do-I-delete-my-account)),
Grindr ([privacy](https://trust.grindr.com/en-US/privacy)),
Reddit ([what happens](https://support.reddithelp.com/hc/en-us/articles/360043047932)),
Telegram ([FAQ](https://telegram.org/faq)).

## Decisions (owner, 2026-12-07)

1. **Keep deleted accounts until the owner decides.** The final erase
   waits for `DELETED_ACCOUNT_DAYS` (0 keeps them). A launch checklist line
   says it must be set (docs/production-readiness.md, docs/go-to-market.md).
2. **The name and email stay taken** while the account is switched off.
   Added after review: in the code, no new member can take the name, but a
   guest still can, as with any member who is offline (review note 65).
3. **At the delete:** sessions end; chats end at once for the other side
   ("left", no wait, no letter); knocks go; photos, voice notes and files
   are deleted; letters both ways are deleted; the browser forgets the
   account; room lines are forgotten, also after a restart. Kept: the row
   with the card and settings, blocks, room choices, the staff two-step,
   karma, device signals, reports and the audit log. Added after review:
   an image an open report still needs is kept too, taken down, for the
   moderators (review note 58).
4. **Guests:** no change on the page; the API does the same soft delete;
   the guest sweep removes them later.
5. **Bring it back by signing in:** the server says when it was deleted,
   and the page offers Keep my account. There is no "Erase now" button.
6. **Staff may delete.** They leave the staff lists, and come back only
   with their password and a two-step code. Added after review: only
   staff whose two-step sign-in is on are asked for a code; for the
   others, staff tools stay locked until it is on (`STAFF_TWO_STEP`).
7. **Moderators can still ban** a deleted account. Report cards say
   "Deleted by its owner on (date)" and keep the ban buttons. Added after
   review: they keep Remove message and Remove photo too, since the
   account can come back.
8. **The delete and the bring-back go in the audit log.**
9. **One Delete button.** Its words say the account is switched off, that
   signing in with the email and password brings it back, and that a
   forgotten password means it cannot come back. Added after review: they
   also say that a photo or voice note a report still needs is kept, and,
   once `DELETED_ACCOUNT_DAYS` is set, within how many days it can come
   back.

## Open questions

- **Erase now.** Apple allows a delete that finishes later only if there
  is also a way to delete at once, for apps with subscriptions
  ([Apple](https://developer.apple.com/support/offering-account-deletion-in-your-app)).
  Drift has no subscriptions and is not in the stores, so there is none.
  Revisit this before an app store release.
- **What is kept after the final erase.** The erase removes the row and
  everything linked to it: images and their files (kept ones too),
  letters, the messages it sent and the chat messages sent to it, blocks,
  room choices, the staff two-step, karma and device signals. It keeps
  the reports about the account and the ones it made, with their
  evidence (a copy of what was reported), and the moderation log. Log
  rows keep the name, so a ban still says who was banned, except the
  account's own `delete_account` and `restore_account` rows, which lose
  it. A banned account's device hashes stay for as long as the ban. A ban
  record for an erased banned account (a keyed hash of the email, as
  device signals already are) is not built. In India there is no
  "legitimate interests" ground, so ask a lawyer whether such a record
  may be kept for plain rule breaking.
  So at the erase the email and the name become free again, and a ban
  still running on the account ends with the row: the ban is a column of
  the row (`banned_until`), so sign-up and sign-in no longer see it. Only
  its device marks (`banned_devices`) stay until the ban would have
  ended, and a new browser gets past them. Someone banned, even for good,
  who deleted their account can then sign up again with the same email
  and name. The choices: erase a banned account only once its ban has
  ended (it keeps the whole row that long, for good with a permanent
  ban); keep only a keyed hash of its email (the record above); or accept
  it. The owner and a lawyer must decide before `DELETED_ACCOUNT_DAYS` is
  set (review note 64).
- **India's IT Rules 2021** ask an intermediary to keep a user's
  information for 180 days after they cancel their registration (rule
  3(1)(h)). Ask a lawyer before launching in India.
- Review notes 53 to 57 (docs/review-notes.md) list the gaps found while
  building this: the audit log names an erased actor "Drift,
  automatically", a socket that connects during the delete, what the
  deleted-email message reveals, old room lines after a restore, and the
  evasion box. Note 58, reported photos removed by a delete, is fixed;
  note 60 says what is left: an image kept for a report can outlive the
  report. Note 64 is the ban that ends at the erase (above), and note 65
  the guest who uses a deleted member's name.

## Where it is in the code

- `internal/janitor/accounts.go`: `Accounts.Delete` and `Restore`, and the
  SQL for both (one transaction each). `keepForReports` keeps the images
  a report still needs, using `moderation.MediaReportsNeed`
  (`internal/moderation/repository.go`), and `deleteUnneededImages`
  deletes all the others, taken down or not.
- `internal/media/repository.go`: `Create` refuses an upload once its
  owner has deleted the account, and `ClearRemoved` brings back an image
  reports took down only while its owner's account is not deleted
  (`Restore` in `service.go` hides the files again when it does not).
  `internal/user/repository.go`: `SetPassword` and `UpgradeGuest` change
  nothing for a deleted account.
- `internal/chat/accounts.go`: `Hub.EndAccount`, what the hub ends at once.
- `internal/auth/account.go` and `service.go`: `DeleteAccount`, the
  `restore` step of `Login`, the deleted-email message, and the
  `account_deleted` answer with its `erase_at` (`Service.KeepDeleted`).
- `internal/chat/lifecycle.go`: hello's `keep_deleted_days`
  (`Deps.KeepDeleted`).
- `internal/janitor/janitor.go`: `Sweep` erases deleted accounts after
  `Config.KeepDeleted`.
- `internal/config/config.go`: `DELETED_ACCOUNT_DAYS` (0 to 365).
- `internal/site/legal.go` and `site.go`: the privacy page's lines on a
  deleted account; `{keep_deleted}` follows the setting.
- `internal/database/sqlite.go`: upgrade 14 adds `users.deleted_at` and
  widens the audit log's actions; upgrade 15 adds `idx_reports_open`, the
  index of open reports that `MediaReportsNeed` reads.
- `web/session/enter.js`: the "You deleted this account" note and Keep my
  account. `web/ui/me.js`: the delete sheet, with its words from
  `deleteHelpText` and `deletedText` (`web/core/words.js`).
  `web/desk/desk.js`: the report card.
- Tests: docs/test-plan.md rows ACCOUNT-5, -6, -10 to -12, ENTRY-36 to
  -38, DESK-49 to -51, and findings F47 to F49, F60 to F63, F65 to F69
  and F71 to F73.

## How to test it

**Automatic.** `make ci` and every push on GitHub run these. To run them
alone:

| What | Command |
|---|---|
| The delete, Keep my account and the final erase, in the database | `go test -race ./internal/janitor/ ./internal/auth/ ./internal/user/` |
| What the live chat ends at once | `go test -race -run 'DeletedAccount' ./internal/chat/` |
| The upgrades (`deleted_at`, the open reports index) | `go test -run 'TestUpgrade' ./internal/database/` |
| In a browser: the delete sheet, the note and Keep my account | `node tools/e2e/run.mjs --only 'account: delete'` |
| In a browser: the desk's card for a deleted account | `node tools/e2e/run.mjs --only 'desk: a report about a deleted account'` |
| In a browser: a deleted moderator | `node tools/e2e/run.mjs --only 'staff: a deleted moderator'` |
| The cost of a delete | `go test -run '^$' -bench DeleteAccount -benchmem ./internal/janitor/` |

**By hand** on the dev server, with two windows (a normal one and a
private one):

1. Sign up as a member (email and password) in one window and as a guest
   in the other. Open a chat between them.
2. As the member: Me, Delete my account. Type the name to confirm. The
   sheet says how long the account can come back.
3. In the guest's window the chat ends at once, and the member is gone
   from Tonight.
4. Sign in again with the member's email and password. The page says
   "You deleted this account" and offers Keep my account. Press it: the
   account is back, with its name and card. Its images are gone, except
   any an open report still needs.
5. As an admin, open a report about the account while it is deleted: the
   desk offers Remove and Ban, not Mute or Kick. The audit log names the
   delete.

The final erase, `DELETED_ACCOUNT_DAYS` after the delete, is covered by
`TestSweepErasesDeletedAccountsOnceTheirTimeIsUp`: by hand it takes at
least a day.
