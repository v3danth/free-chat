# Stopping bot sign-ups

Problem: someone runs 1000 bots that make accounts, from one clean home
address or from many. No VPN, so the VPN block does not catch them.

## What stops them now

| Layer | What it does | Where |
|---|---|---|
| Proof of work | Every sign-up solves a small puzzle. 20 bits (the default since 2026-12-20, 18 before) takes a phone about 2 s, in the background while the form is filled in. | `internal/pow` |
| Surge puzzle | Sign-up attempts across the whole site are counted over 10 minutes. Past 50, each doubling makes the puzzle twice as hard, up to 22 bits (4 times the default work, about 8 s on a phone). | `internal/auth/surge.go` |
| Cards per network | 5 new cards (guests and accounts) per network per 10 minutes. Strict, the owner's choice (2026-12-10); mobile carriers put many people behind one IPv4 address, so watch for refusals after launch. An IPv6 /64 is one network (review note 79). | `internal/auth/service.go` |
| Accounts per network | 3 new accounts per network per day (Create account and Save my card). An IPv6 /64 is one network. | `internal/auth/service.go` |
| Email providers | New accounts must use Gmail, Outlook, Yahoo, iCloud or AOL. | `internal/auth/email.go` |
| Hidden field | A form field people never see. Bots that fill it in are refused. | `internal/auth` |
| Automated browsers | The page looks for signs that a program drives the browser and the server reads the browser's name. One sure sign is enough (`navigator.webdriver`, a headless name, what Selenium leaves behind, no language, a screen of no size). Weak signs, which a few real browsers show too, count only two together (an 800 by 600 screen, a window with no outer size, a phone's name with no touch, a page that is exactly the whole screen on a desktop), so one odd screen never turns a real person away. Such a sign-up is refused like a bad puzzle answer. It stops bots that drive a real browser to solve the puzzle for them; a careful bot hides the signs. `BLOCK_AUTOMATED`, on by default. | `internal/auth/automated.go`, `web/session/automation.js` |
| VPN, proxy, Tor | Refused at sign-up and on every request. | `internal/anonymizer` |
| Device bans | A banned device stays banned on a new account. | `internal/device` |
| Attack switches | Since 2026-12-06, staff can pause new accounts (and guests saving their card) or new guest cards in one tap on the control panel, with no restart. The refused person reads only "paused for a short while". | `internal/switches` |

## What 1000 bots get now

- One clean address, or one IPv6 /64 (one home line or server): 3
  accounts a day, and at most 30 guest cards every 10 minutes.
- 1000 clean addresses (a residential proxy farm): each one gets through,
  but the surge puzzle makes every card up to 16 times slower to make, and
  every account still needs a Gmail-style address.

## The gap

There is no email check. A bot can type any `@gmail.com` address that
nobody has used yet, so the provider rule raises the bar but does not
prove a real inbox. The real fix is to send a 6-digit code to the email
and keep the account limited (no knocks, no photos) until it is entered.
That needs an email sending service (for example Amazon SES or Postmark),
which is a cost and a choice for the owner.

Other options, not built:

- An automatic valve: refuse all new accounts for a few minutes, on its
  own, when the surge is very large. Stops a farm, but also stops real
  people. The manual valve is built: staff can pause new accounts and
  guest cards with the attack switches (see the table).
- Gmail address clean-up (dots and `+tags` make one inbox look like many).
  Only matters once emails are checked, since without a check a bot does
  not need a real inbox at all.

## Why mainstream providers only

Big free providers ask for a phone number or a check before they hand out
an address, so each address costs a bot something. Private and throwaway
domains cost nothing. Sign-in never checks the rule, so an account made
before it still works. Proton and other private-email providers are not on
the list on purpose.

Sources: `internal/auth/email.go`, `internal/auth/surge.go`, SPEC.md
(GET /auth/challenge, POST /auth/register).
