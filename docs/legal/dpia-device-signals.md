# Data protection impact assessment: device signals

**Status: draft for review.** Written by the developer on 2026-12-10 for
the owner or a lawyer to check and sign. It is not legal advice. Fill in
the parts in [brackets] before an EU or UK launch.

A DPIA is expected when processing is likely to be high risk (UK and EU
GDPR, Article 35). Device fingerprinting to make decisions about people
(here, automatic bans) is likely to fall under the ICO's list of
processing that needs one (tracking, and automated decisions with a
real effect on people). [Lawyer to confirm.] This draft follows the ICO's template headings. The legal basis is
set out in `docs/legal/lia-device-signals.md`.

## 1. What the processing is

When someone connects, their browser sends:

| Signal | What it is | Stored as |
|---|---|---|
| Device id | A random id the browser keeps in a cookie, local storage and IndexedDB | Keyed hash |
| Print | A hash of screen size, colour depth, time zone, languages, processor count, memory, platform, touch points | Keyed hash |
| Print parts | The same in three groups (screen, locale, hardware), plus taskbar space, calendar and number system, and how maths is rounded | Three keyed hashes |
| Render print | A hash of a hidden canvas drawing, the WebGL graphics chip and limits, an offline audio render, and which common fonts are installed | Keyed hash |

The server keys each value with a secret and stores only the result,
with the account it came from and when it was last seen. When an
account is banned, its hashes are copied to a banned list until the ban
ends.

On arrival, the server compares the new browser with running bans:

- Same device id: banned until the first ban ends.
- Same print, from the banned account's own network, in the first 7
  days of the ban: banned for at most 7 days.
- Same render print and two of the three print parts, from any network:
  banned for at most 7 days.
- Weaker matches (print alone, render print alone, two parts alone):
  shown to a moderator; nothing happens by itself.

## 2. Who is involved

- **People:** everyone who connects, guests and members, all 18+.
- **Who can see the results:** moderators and admins, on the desk's
  evasion list. They see names and which signal matched, never raw
  values. Nobody outside the operator.
- **Processors:** the hosting provider (Render) runs the server and
  stores the database. [List any others.]

## 3. Is it necessary and proportionate?

See the legitimate interests assessment. In short:

- Purpose: keep banned abusers from coming straight back.
- Only what recognises a returning browser is read; nothing is used for
  ads or analytics.
- Keyed hashes only; raw values never leave the browser.
- Retention: [7 days, DATA_RETENTION] after the browser was last seen;
  banned hashes only while the ban runs.
- Transparency: each signal is named on the privacy page.
- People can reset the id by clearing site data.

## 4. Risks

| Risk | Likelihood | Impact | Why |
|---|---|---|---|
| An honest person is banned because their phone looks like a banned person's | Low to medium | Medium: locked out for up to 7 days | Same phone model, same browser version, two of three setting groups alike |
| The hashes are stolen and used to track people elsewhere | Low | Medium | Keyed hashes mean nothing without the server's key |
| Moderators misuse the evasion list | Low | Medium | Staff could see that two accounts share a device |
| People do not know they are fingerprinted | Medium | Low to medium | The render print is less well known than cookies |
| The data is kept longer than needed | Low | Low | Old devices are deleted by the retention job |

## 5. Measures

| Risk | Measure | Result |
|---|---|---|
| Wrong ban | Weak matches never ban. Automatic bans from the print or render print need a second strong signal, last at most 7 days, are listed for moderators, and an unban stops it repeating. Staff are never auto-banned. | Reduced |
| Stolen hashes | Keyed hashing, key held on the server only, database not public. | Reduced |
| Staff misuse | Staff actions are in the audit log; only moderators and admins see the list. | Reduced |
| Not knowing | Plain-English privacy page names every signal before sign-up. | Reduced |
| Kept too long | Retention job deletes device rows not seen for the retention period; banned rows end with the ban. | Reduced |

Remaining risk (draft): low. [Reviewer to confirm.]

## 6. Rights

- Access and deletion: deleting an account deletes its device rows on
  the retention schedule. [Describe how people ask for a copy.]
- Objection: people can object; a moderator can lift a device ban.
  [Describe the contact route.]
- Automated decisions (Article 22): an automatic ban is a decision made
  without a person. It is short (at most 7 days for anything weaker than
  the same browser), shown to a moderator, and can be lifted.
  [Lawyer to confirm this is enough, or whether a human review must
  happen before the ban takes effect.]

## 7. Sign-off

- Measures approved by: [ ]
- Remaining risk accepted by: [ ]
- DPO or privacy lead advice: [ ]
- Date: [ ]
- Review date: [one year from sign-off, or when a signal changes]
