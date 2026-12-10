# To do: parked questions and work

Parked by the owner on 2026-12-10. Each item says what it is, why it
matters, what is already done, and what is needed to start. Nothing here
is being worked on until the owner picks it up.

## 1. Email check on sign-up

**What.** When someone makes an account with an email, Drift sends a
6-digit code. Until they type it in, the new account stays limited (for
example: no knocks or photos).

**Why.** It is the biggest remaining hole against banned people coming
back. A new Gmail address takes a minute, and today any email works
without proof. Device signals (F121 to F124, F129) and the network watch
(F123) catch many returns, but a careful person on a new phone and a new
network still gets through.

**Done so far.** Nothing. The sign-up flow, the guest/member split and
the limits on new accounts (`chat.ProbationFor`) already exist and can
carry it.

**Needs from the owner.**
- Pick an email service and make an account: Amazon SES (cheapest,
  needs domain checks) or Postmark (simplest), a few dollars a month.
- A sending address on our own domain, so the domain must be chosen
  first (see item 2).
- Decide what an unchecked account may not do, and for how long the
  code is valid.

**Size.** About half a day once the service is ready.

## 2. Launch decisions

**What.** The domain name, which country to launch in first, and the
budget.

**Why.** The email check, real landing pages, the legal documents and
marketing all wait on these.

**Done so far.** Research in `docs/go-to-market.md`, brand notes
(Drift, English only), marketing plans in `docs/marketing/`.

**Needs from the owner.** The three choices. If the UK or EU is first,
item 4 must be signed before launch.

## 3. Fingerprinting questions still open

From `docs/research/fingerprinting.md` ("Owner's decisions" and "Open
questions"). Questions 1 to 4, 6 and 7 are answered or built.

- **Question 5: phone number check.** Optional, as a "verified" badge or
  only for accounts the system flags. Strongest defence against ban
  evasion, but costs money per text (for example Twilio Verify, a few
  cents each) and puts some people off. Needs: yes or no, and a budget.
- **Question 8: paid services.** A commercial device-recognition service
  (for example Fingerprint Pro, roughly 100 dollars a month and up) or a
  VPN and proxy detection feed. Better accuracy than the free render
  print, which Safari, Brave and strict Firefox scramble. Needs: a
  budget and an account.
- **JA4 (the TLS print).** Not a question, a blocked task: Render ends
  TLS before Drift sees the browser's ClientHello, so it can only be
  built after the move to our own server with HAProxy
  (`docs/deploy.md`, `deploy/haproxy.cfg`).

## 4. Legal drafts to sign

**What.** `docs/legal/lia-device-signals.md` and
`docs/legal/dpia-device-signals.md`, plain-English drafts.

**Needs.** The owner or a lawyer fills in the parts in [brackets] and
signs, before an EU or UK launch. Two points are marked for a lawyer:
- whether the EU needs a consent step before the render print is read;
- whether an automatic ban needs a person to review it first (Article
  22 of the GDPR).

## 5. Known trade-offs to watch after launch

- The render print with two parts bans on any network (the owner's
  choice, F129). People with the same phone model and similar settings
  may be banned by mistake for up to 7 days. Moderators see each one on
  the desk ("Draws like the device of banned X" for hints; automatic
  bans are listed with their end) and can lift it. If wrong bans show
  up, tighten the rule (for example require the same network too).
- `DELETED_ACCOUNT_DAYS` is 0 (deleted accounts are switched off, never
  erased). It must get a number of days before launch: privacy laws and
  app stores require it.
- Render auto-deploy is set to "After CI Checks Pass" and worked on
  2026-12-09.
