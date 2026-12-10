# Drift, seen by a CEO and product lead

Written 2026-12-10, after reading requirements.md, todo.md,
go-to-market.md, production-readiness.md, the marketing folder and the
Tonight design. This is an opinion, not research. It says what to do
next and what to stop.

## The short version

Drift has a good product idea and very strong engineering. It has no
users, and nothing in the code is now the reason why. What blocks
launch is a short list of the owner's decisions and about four small
features. The next month should go on launching one city, not on more
code that makes the server faster or bans stronger.

## 1. What Drift really is

Take the features away and one sentence is left:

> See who is up tonight in your city. Nobody can talk to you until you
> say yes.

That is the wedge. Tonight (people near you, now), masks instead of
faces, the knock, and "get closer" before photos. No competitor in
go-to-market.md has all of these. Pure is the closest, and it is an
app with a profile. Drift opens in a browser with no download and no
email.

What to do about it:

- Use "tonight" in the brand and the ads: "Who's up tonight", "Your
  city, tonight, on your terms". The app already opens on a tab called
  Tonight. The open-hours plan (9 pm to 1 am) says the same thing.
- Write every public page for this person (Maya, 29, in the Tonight
  design), not for people searching "random chat".

## 2. Where the time went, and where it should go

From the git log and the docs:

| Area | State |
| --- | --- |
| Server speed | 16,000 people on one core, with notes on 32,000 |
| Bans and fingerprinting | Device ids, render print, network watch, automatic bans, Fingerprint Pro and phone checks being weighed |
| Research | About 30 marketing and research files |
| Users | None. Domain, city, budget and operator name not chosen |

The day-90 target in go-to-market.md is 200 people online at the peak.
That is about 1% of what the server holds. The server will not be the
problem for at least a year.

**Stop until launch:**

- Performance work (epoll, kTLS, render print speed).
- More fingerprinting: Fingerprint Pro, phone checks and JA4 can wait
  for real ban evasion to measure.
- New research files. The research is good enough to act on.

**Freeze the list below** and launch with it. Anything new goes into
review-notes.md for after launch.

## 3. Decisions only the owner can make (this week)

Each of these blocks launch, and none needs code:

| Decision | My advice |
| --- | --- |
| Name | Run the trademark check on "Drift" now, before buying a domain or ads. Salesloft's Drift still owns the search "drift chat". If the check is not clean, rename now, when it costs nothing |
| Domain | Buy it the same day as the name check passes |
| Launch city | Do not guess. Run the $500 test in two candidate cities and let the cost per woman who sends a first message choose. Rule out the UK, Australia and India (age-check and obscenity laws) |
| Operator, contact, jurisdiction | Fill them in. Meta, the law and the legal pages all wait on them |
| `DELETED_ACCOUNT_DAYS` | Done: 365 days (commit a4e0d92). The privacy page must say it |
| UK and Australia | Block both at launch |
| Budget | $500 test, then $5,000 only if the test shows women arrive and stay |

## 4. What to build before launch (the frozen list)

Only things the launch plan cannot work without. In order:

1. **Safety the law requires.** Match uploaded photos against
   known-abuse hash lists (PhotoDNA or PDQ, plus NCMEC reporting), and
   a takedown form for intimate images with a 48-hour process. The code
   has neither today. For an 18+ photo app this is the one item that
   can end the company, so it comes first.
2. **Funnel counts.** A `ref` code on sign-up (`?ref=ig`, `?ref=snap`,
   `?ref=creator-name`) and the daily counts in go-to-market.md section
   5. Today there is no way to know which channel brought whom, so the
   $500 test would be money with no answer.
3. **Waitlist with admission by ratio.** Women get in at once; men are
   let in as women send first messages. This is what keeps night one
   from being a room of men.
4. **Invite links.** Women who invite women get a reward once the
   friend sends a first message.

Email check and password reset (todo.md item 1) are next in line, once
the domain exists.

## 5. Product ideas that use what is already built

These are small because the pieces exist.

- **Make karma do something.** Scores are recorded and nothing acts on
  them. The smallest useful step: knocks from low-karma people go to
  the end of the receiver's Chats list. Women feel it on night one.
- **A daily knock budget for new accounts.** For example 10 knocks a
  day for a guest, more for members with good karma. Fewer, better
  knocks for women; a reason for men to become members and behave.
  The rate limit (3 per 10 minutes since 2026-12-10, F130) already
  exists; this is a second number.
- **Web push.** Drift is installable from the browser. Push "your knock
  was answered" and "your city is busy now" (true counts only). A
  website with no push loses most people after day one; this is the
  cheapest retention lever.
- **"Verified" as one product.** Selfie and age check together, shown
  as a mark on the card, plus one more choice in "Who can knock":
  verified people only. It is the trust proof the marketing needs (see
  message.md, "close the trust gap"), it is the age check the UK and
  Australia want later, and it is what men can pay for (section 6).
  Build it after launch, before city two.

## 6. Money: one fix to the plan

requirements.md item 11 plans a VIP pass with "faster matching: shown
first, knocks seen sooner". go-to-market.md section 7 says "never sell
priority over other people's attention". These clash. Pick the second.
Selling men a place at the top of women's lists is how other apps
drive women away.

What to sell instead: **a Verified pass.** It pays for the person's
own age and selfie check, unlocks verified-only rooms and lets them
knock on people who take knocks only from verified people. Men who pay
become safer for women, which is the opposite of selling attention.
Check first that an adult-friendly payment provider takes it
(before-ads.md item 6).

## 7. Things the docs disagree on

- **Who the public pages are for.** The landing pages are
  `/chat-with-strangers`, `/random-chat` and similar. go-to-market.md
  itself says those searches bring mostly young men. The marketing plan
  is women first. Keep the pages, but point ads and creators at a page
  written for women ("Who's up tonight in <city>"), and do not spend on
  stranger-chat keywords until women are a third of first messages.
- **Records.** Chats are decided to live only in memory (requirements
  item 7, not built yet); today they are kept 7 days. The privacy story
  in ads must match what the code does on launch day.

## 8. The numbers to look at every morning

One screen, on the desk:

1. Share of women among people who sent a first message (the main
   number; under a third, stop paying for men).
2. Cost per woman who sent a first message, by channel.
3. Knock answer rate.
4. Women's reports and blocks per 100 chats.
5. People who came back the next night.

Everything else is detail.

## 9. What to learn from WhatsApp, Snapchat, Instagram, Telegram and Signal

Checked in the code and SPEC.md on 2026-12-10. Drift already has:
voice notes, GIFs, view-once photos, screenshot notices, face blur in
the browser (Signal did this first), knocks (like Instagram's message
requests), letters (like a scheduled message), and Tonight (like the
Snap Map, but city level only).

Private chats are missing the small things every messenger has. They
make a chat feel alive, and people notice when they are not there.

### Take these (size: S is about a day, M a few days)

| Idea | From | Why it fits Drift | Size |
| --- | --- | --- | --- |
| **Reactions** on a private message (a few fixed ones) | WhatsApp, Instagram | A reply that takes no effort. Women get the most messages; a tap is easier than typing | S |
| **Reply to a message** (quote it) | WhatsApp, Telegram | Fast chats lose track of which line an answer is for | S |
| **"Typing..." in private chats** | all of them | The single strongest "someone is there" signal. Passed on, never stored | S |
| **Your own hidden words for knocks** | Instagram (Hidden Words) | A woman types the words she never wants to see; knocks with them go to the end, unread. Reuses `internal/filter` | S |
| **A line for tonight** on the card, gone at sunrise | Instagram and Snapchat stories, Hinge prompts | Says what she is up for, so knocks are better and she is asked less. Gives men a real first line instead of "hi" | S to M |
| **Unsend**, for both sides | WhatsApp (delete for everyone), Telegram | Regret control matters most in a sexting app. A reported message keeps its copy for moderators, as today | M |
| **Keep a message** in a chat that leaves no record | Snapchat (save in chat) | When memory-only chats are built (requirements item 7), people still want to keep a line or two; both see what was kept | M |
| **Web push** | all of them | Every messenger lives on notifications. "Your knock was answered" brings people back; without it a website loses most people after day one | M |
| **A timer you can see** ("this chat ends when you both leave") | Signal (disappearing messages) | Turns memory-only chats from a hidden rule into a feature people trust and talk about | S, once item 7 is built |
| **A "what we can hand over" page** | Signal | Signal's answer to court requests is its best advert. Drift keeps little; say so plainly | S (writing) |
| **A question of the night or a poll** in a room | Telegram polls | Something easy to answer in a quiet room; staff post it during open hours | S |

### Take with care

- **Seen ticks.** Useful in an open chat, harmful on a knock: they make
  ignoring someone visible, and the pressure lands on women. Show them
  only once both chose to get closer, and let each person turn them off
  (WhatsApp allows this).
- **Voice calls.** WhatsApp, Telegram and Signal all have them. They are
  the natural next step after get closer and before meeting. Voice only,
  only between close people, and later: it needs WebRTC and a relay
  server, and a call cannot be reported with evidence the way a message
  can.

### Do not copy

- **Streaks** (Snapchat). A guilt mechanic, against the "no guilt text"
  rule in the Tonight design and the dark-pattern laws in
  marketing/research.
- **Distance to a person** (Telegram's People Nearby). Telegram removed
  it in 2024 after it was used to find people. Keep the city as the
  smallest place.
- **Likes, follower counts, public profiles** (Instagram). Against
  "words, not looks" in the Tonight design.
- **Big open groups and channels** (Telegram). They are where spam and
  selling move in; rooms people make (requirements item 12b) need their
  own rules first.

### Order

Before launch, only if the frozen list in section 4 is done: typing,
reactions, reply. They are small and make the first night feel like a
real messenger. Right after launch: hidden words, the line for tonight,
web push. Later: unsend, keep a message, voice calls.
