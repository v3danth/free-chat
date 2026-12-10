# Legitimate interests assessment: device signals

**Status: draft for review.** Written by the developer on 2026-12-10 for
the owner or a lawyer to check and sign. It is not legal advice. Fill in
the parts in [brackets] before an EU or UK launch.

This is the three-part test the UK ICO and EU regulators expect before a
service uses "legitimate interests" as its legal basis (UK and EU GDPR,
Article 6(1)(f)). The storage on the device (the cookie, local storage
and IndexedDB copies of the device id) also needs an exemption under the
ePrivacy rules (PECR in the UK); see part 4.

- Controller: [operator name and address]
- Contact: [privacy contact email]
- Processing: device signals for keeping banned people out
- Code: `web/core/device.js`, `internal/device`, `internal/moderation`
- Public notice: the privacy page (`internal/site/legal.go`)

## 1. Purpose test: is there a legitimate interest?

Drift is an 18+ chat service for strangers. Moderators ban people for
harassment, spam, sharing others' private photos and similar abuse. A
ban is only useful if the same person cannot come straight back with a
new guest name or a new email, which costs nothing.

The interest is keeping users, most of all women, who are the people
most often targeted, safe from people a moderator already removed.
This is the users' interest as much as the operator's. Without it,
safety rests only on moderators spotting the same person again by hand.

The interest is real and present: ban evasion is the main way abuse
returns on anonymous chat services (see
`docs/research/fingerprinting.md`, "How people evade bans").

## 2. Necessity test: is this processing needed?

Lighter options and why they are not enough alone:

| Option | Why not enough alone |
|---|---|
| Ban the email | A new email takes a minute. Guests have no email. |
| Ban the IP address | Mobile carriers and Wi-Fi share addresses; addresses change. Drift already uses a short network watch (7 days). |
| Phone number check | Strong, but costs money per text and keeps many honest people away. On hold. |
| Proof of work at sign-up | Slows bots, not a determined person. Already in use. |
| Moderators only | Too slow; the person is back before anyone notices. |

What is collected is limited to what recognises a returning browser:

- A random id the browser keeps for Drift.
- A hash of coarse settings (screen size, time zone, languages,
  processor count, platform), and the same in three parts.
- The render print: a hash of how the browser draws a hidden picture,
  the graphics chip it reports, an offline test sound, and which common
  fonts are installed.

Only keyed hashes are stored, never the raw values, so the server cannot
read back screen sizes, fonts or the graphics chip. The signals are not
used for advertising, analytics or anything but keeping banned people
out, and they are not shared with anyone.

## 3. Balancing test: do the person's rights override the interest?

**What people expect.** The privacy page explains each signal in plain
words, before sign-up. On a service where strangers meet, people expect
bans to stick.

**Impact on the person.** For an honest user, none: the signals are only
compared with banned accounts. The risk is a wrong match, someone with
the same phone model as a banned person. Drift limits that risk:

- A similar device alone, or the render print alone, never bans. It is
  only shown to a moderator.
- An automatic ban needs the same stored browser id, or a similar
  device on the banned person's own network in the first 7 days of the
  ban, or the render print together with two of the three setting
  groups. These last two bans last at most 7 days, are shown to a
  moderator, and a moderator who lifts one stops it from happening to
  that account again.
- Staff can never be banned this way.

**Safeguards.**

- Keyed hashes only; the key stays on the server.
- Device data is deleted [7 days, the DATA_RETENTION setting] after the
  browser was last seen. A banned account's device hashes are kept only
  while the ban runs.
- Every automatic ban is in the audit log, and a moderator can lift it.
- People can clear the id by clearing site data or using a private
  window. Drift does not try to stop that.

**Special groups.** The service is 18+. The signals reveal nothing about
health, sexuality or other special category data.

**Conclusion (draft).** The interest is real, the processing is limited
to what recognises a returning browser, and the safeguards keep the
impact on honest users low. Legitimate interests is a reasonable basis.
[Reviewer to confirm or change.]

## 4. Storage on the device (ePrivacy / PECR)

Storing the device id in a cookie, local storage and IndexedDB, and
reading browser properties for the print, counts as "storage and access"
on the device. The ICO's 2025 guidance and the EDPB's Guidelines 2/2023
say this needs consent unless an exemption applies. The relevant
exemptions to argue:

- **Security and fraud prevention.** The UK Data (Use and Access) Act
  2025 adds an exemption for storage that is needed to prevent fraud or
  keep a service secure. Keeping banned abusers out fits this.
  [Lawyer to confirm the exemption is in force and covers this use.]
- **Strictly necessary for the service asked for.** Arguable, since
  safety is part of what people sign up for, but weaker.

For the EU, the "strictly necessary" exemption is narrower and there is
no general security exemption in the ePrivacy Directive. [Lawyer to
advise whether EU launch needs a consent step for the render print.]

## 5. Review

Review this assessment when a signal is added or changed, when the ban
rules change, or yearly. Owner sign-off:

- Name: [ ]
- Date: [ ]
