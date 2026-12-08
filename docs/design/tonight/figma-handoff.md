# Tonight: Figma handoff

How to rebuild these mockups as a Figma file, one to one. The HTML is
already laid out the way the file should be: every CSS variable is a Figma
variable, every class is a component or a layer, and every flex box is an
auto layout frame.

## Pages

Make one Figma page per HTML file, in this order:

| Figma page | From | What is on it |
| --- | --- | --- |
| 00 Cover | 00-cover.html | Title, date, status, links to pages |
| 01 Foundations | 01-foundations.html | Variables shown as swatches, text styles, space, radius, icons |
| 02 Components | 02-components.html | Every component set with all its variants |
| 03 Screens | enter, tonight, tonight-reach, tonight-empty, person, knock, chats, chat, lounge, lounge-rooms | Frames at Phone 375 and Desktop 1280 |
| 04 Panels | panels-me, panels-safety, panels-photos, panels-account | Sheets and dialogs at Phone 375. On a desktop each is a 440 card in the middle |
| 05 States | states.html | Loading (drawn, not built), offline, errors, ended, empty |
| 06 Flows | flows.html, flows.md | Prototype board: frames joined by arrows labelled with the trigger |
| 07 Redlines | redlines.html | Tonight and Chat with sizes |

## Frame names

`Screen / Platform Width`, for example:

- `Tonight / Phone 375`, `Tonight / Desktop 1280`
- `Tonight / Who can knock open / Phone 375`
- `Knock / Write / Phone 375` (the board label above each frame is the name)
- `Me / My card / Phone 375`

Phone frames are 375 x 812, desktop frames 1280 x 800. Boards in the HTML
print the frame name in small capitals above each frame.

## Variables

One collection, `Drift`, one mode, `Dark`. Names use slashes in Figma and
dashes in CSS (`color/text/primary` is `--color-text-primary`).

| Group | Variables |
| --- | --- |
| color | `bg #000000`, `raise #0A0A0A`, `text/primary #FFFFFF`, `text/secondary #B3B3B3`, `text/muted #8F8F8F`, `line/hairline #FFFFFF 14%`, `line/edge #6B6B6B`, `line/focus #FFFFFF`, `fill/hover #FFFFFF 6%`, `fill/pressed #FFFFFF 12%`, `ink #000000`, `scrim #000000 72%`, `accent #FF453A`, `error #FF6B61`, `mark #FFFFFF 14%`, `mark/me #FF453A 35%` |
| space | `2, 4, 8, 12, 16, 24, 32, 48, 64` |
| radius | `8, 12, 16, 20, pill (999)` |
| line | `1` |
| icon | `16, 20, 24`, `stroke 1.8` |
| size | `touch 44`, `bar 56`, `bar-desk 64`, `rail 260` |
| type | `12, 14, 16, 20, 24, 32, 40, 64` |

## Text styles

| Style | Font | Weight | Size / line height |
| --- | --- | --- | --- |
| Display/Hero | Bricolage Grotesque | 700 | 40 / 1.02 (64 on desktop), tracking -3% |
| Display/L | Bricolage Grotesque | 600 | 32 / 1.1, tracking -2% |
| Heading/L | Bricolage Grotesque | 600 | 24 / 1.15 |
| Heading/M | Bricolage Grotesque | 600 | 20 / 1.2 |
| Body/M | Instrument Sans | 400 | 16 / 1.5 |
| Body/M Strong | Instrument Sans | 600 | 16 / 1.5 |
| Body/S | Instrument Sans | 400 | 14 / 1.5 |
| Label | Instrument Sans | 500 | 14 / 1.5, color/text/secondary |
| Caption | Instrument Sans | 400 | 12 / 1.5 |
| Brand | Bricolage Grotesque | 700 | 20, the dot in color/accent |

Fonts are in `web/fonts`.

## Components

Each row is one component set. Properties are Figma variant properties.
The class column is the CSS that draws it.

| Component | Properties | Class | Auto layout |
| --- | --- | --- | --- |
| Button | Variant = Primary, Secondary, Quiet, Off. State = Default, Hover, Focus, Pressed, Disabled, Loading. Size = M, S. Label (text) | `.button`, `.button--primary`, `--quiet`, `--off`, `--s`, `--wide`; `.is-hover`, `.is-focus`, `.is-pressed`, `.is-disabled`, `.is-loading` | Row, centre, gap 8, padding 0/24 (S: 0/16), min height 44, radius pill. Off is dashed and its words say why |
| Icon button | Icon = Back, Close, Send. State (Send) = Empty, Ready, Locked | `.icon-button`, `--ring`, `--filled`, `--locked` | 44 x 44, radius pill. Close is only on the photo send sheet |
| Input | State = Default, Focus, Error, Disabled. Label (bool) | `.field`, `.input`, `.is-focus`, `.is-error`, `.is-disabled`, `.field__error` | Column gap 8; input 48 high, padding 0/16, radius 12. Error: the edge and the message in color/error, the message after an alert icon |
| Card message | Variant = Error, Note | `.card-message`, `--note` | Row gap 8, padding 10/12, radius 12. Error: 1px color/error edge, words in color/error after the alert icon, in every form (the desk's too). Note: color/line/edge, color/text/secondary words, may hold a Button S |
| Chip | Selected = On, Off. Size = M, S | `.chip[aria-checked]`, `.chip--s` | Row, gap 8 between chips, min height 44 (S: 36), padding 6/16, radius pill, 1px hairline. On: a check before the words, white edge and words, weight 600 |
| Option row | Selected = On, Off | `.option-list`, `.option-row` | List: column gap 6. Row: gap 10, min height 44, padding 0/14, radius 12, 1px edge, a radio ring on the left. On: white edge, filled ring, weight 600 |
| Switch | Value = On, Off | `.switch`, `.switch--on`, `.switch-row` | Track 44 x 26, knob 16. Off: a grey knob on the left in a grey ring. On: a white knob on the right in a white ring. No word beside it |
| Tabs | Tab = Guest, Sign in, Create account | `.enter-tabs`, `[aria-selected]` | Grid of 3 equal tabs, gap 4, padding 4, 1px hairline, radius pill; tab min height 36; the open tab filled white with ink text |
| Checkbox | Value = Off, On | `.check-row` | Row gap 12; box 20 x 20, white when ticked; its words beside it |
| Count | Value (text) | `.count` | Min 20 x 20, padding 0/6, color/accent fill, ink text, bold 12 |
| Mask | Size = 24, 32, 40, 44, 56, 64, 96, Fill. Shape = Round, Square. State = Here, Gone | `.mask`, `--24` ... `--fill`, `--square`, `--gone` | Image fill from `faces/<name>.svg`; Gone is grey at 60% opacity. The app uses 44 in chat rows and headers, 56 on the enter card, knock panels and markers |
| Person card | Action = Knock, Open, Off | `.person-card`, `--off` | Column gap 4: Mask Fill Square, name, gender-age, about (1 line), Button S 36 high with a white edge (Off: dashed) |
| Top bar | Platform = Phone, Desktop. Page = Tonight, Lounge, Chats | `.top-bar`, `.top-bar__nav`, `.me-button` | Row, space between, 56 high (desktop 64), padding 0/16 (24). Me: your mask and name in a hairline pill |
| Tab bar | Tab = Tonight, Lounge, Chats | `.tab-bar` | Row of 3 equal tabs, 56 high + 1px line, words only |
| Reach bar | Value = Anyone, Women, Men, Members, Nobody | `.reach-bar` | A box: 1px edge, radius 16, padding 12/14, margin 16; one sentence + Button S "Change" |
| Closer bar | Step = Talk, Asked, Asked you, Close | `.closer-bar`, `--close` | Row gap 12, padding 8/16, min 56; sentence + at most one white Button S |
| Banner | Variant = Offline | `.banner`, `.banner__dot` | A pill under the top bar: grey dot, "Offline. Trying to reconnect...", Button S "Try now" |
| Chat row | State = Knock, Unread, Read, Ended. Selected = On, Off (desktop only) | `.chat-row`, `--knock`, `--ended` | Row gap 12, min 68, padding 12/16; Mask 44, name and one line, Count. No state word, no time. Ended: the mask is Gone and the name is muted; the row is not faded, so its words stay readable |
| Knock panel | State = Write, Sent, Knocked, Passed | `.knock-panel`, `--waiting`, `__from`, `__quote`, `__actions` | Write and Passed: a centred column, gap 14, Mask 96, title, words. Sent and Knocked: Mask 56 with who and when, the knock as a bubble, one line of help; Knocked adds Pass and Block |
| Marker | Kind = Door, Close | `.marker` | Row gap 14, padding 12/16, 1px hairline, radius 14; Mask 56 or an icon, Body/S |
| Bubble | Variant = Theirs, Mine, Once, Voice. State (Once) = Sealed, Opened | `.bubble`, `.message--mine`, `.once`, `.once--done`, `.voice` | Padding 10/14, radius 18. Once: words and an icon, never the picture, dashed white edge until opened, radius 12. Voice: a pill with play, a bar and the length |
| Line (lounge) | Mention = None, Other, Me | `.line`, `.line--at-me`, `.mention`, `.mention--me` | Row gap 12; Mask 32, column gap 2 |
| Composer | State = Empty, Typed, Off, Ended. Share (bool) | `.composer`, `--locked`, `--ended` | Row gap 8, padding 12/16; input pill 48 + Send 44. Off is dashed. Ended: a bar with the door icon, radius 14, min 52 |
| Sheet | Kind = Sheet, Dialog | `.sheet`, `.sheet__actions`, `.dialog` | Column gap 16, padding 24. Sheet: from the bottom on a phone, radius 20 at the top. Dialog: a card in the middle, radius 20, on a phone too. Desktop: both 440 wide in the middle |
| Toast | Variant = Info, Action, Bad | `.toast`, `--bad`, `__action` | Row gap 12, padding 12/16, radius 12, 1px edge, under the top bar. Bad (a refusal from the server) has a white edge, not red |
| Empty state | Body, Action (bool) | `.empty-state` | Column centre gap 12, padding 24/16, muted Body/S |
| Skeleton | Shape = Card, Line | `.skeleton` | Hairline outline only. Not built: the app has no loading frame yet |

That is the whole library: 27 components. Do not add more without a
screen that needs one.

## Layers

Name layers like the BEM class without the dots: `person-card`,
`person-card__face`, `person-card__name`. Sub-parts in the HTML use
`block__part`, which maps to a nested layer named `part`.

## Prototype

On page 06, connect frames with Figma prototype links that use the trigger
written on each arrow in flows.html:

- "Tap X" is On tap on the X button.
- "They ..." and "Back within 10 min" are After delay links (use 1500 ms) and
  stand for an event from the other person or the server.
- "10 s" is After delay 10000 ms.
- Sheets open as Overlay, bottom aligned, with color/scrim behind; on
  desktop as Overlay, centred, 440 wide.
- Dialogs (the person card, Nickname, My card, Report, an open photo)
  open as Overlay, centred, on a phone too.

## Rebuilding the HTML

```
cd docs/design/tonight/src
node build.mjs     # writes the HTML pages from pages/ + base.css + macros
node shot.mjs      # screenshots at 375 and 1280, checks for side scroll, writes thumbs/
```

`build.mjs` holds the cast (names, ages, lines) and the component macros,
so a change to a component changes every screen.
