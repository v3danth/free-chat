# Accessibility: research (2026-12-21)

How to make Drift work for disabled people: blind people using a screen
reader, people who use only a keyboard, people with low vision or colour
blindness, people with shaky hands, and people who find motion or long
words hard. The target is WCAG 2.2 level AA. The audit of Drift itself
and the list of fixes are in `docs/design/accessibility.md`.

Marks: (checked) means the source page was read. (second-hand) means it
came from a search summary or another article. (not checked) means no
source confirmed it.

## Which standard

- WCAG 2.2 is the standard (W3C, 5 October 2023; also ISO/IEC 40500:2025
  since 21 October 2025). Its 4.1.1 Parsing rule is gone. (checked)
  https://www.w3.org/WAI/standards-guidelines/wcag/new-in-22/ ,
  https://www.w3.org/WAI/news/2025-10-21/wcag22-iso
- WCAG 3 is still a draft (latest September 2026) and years from done.
  Do not design for it yet. https://www.w3.org/WAI/WCAG3/

## The rules new in WCAG 2.2 (checked)

| Rule | What it means for Drift |
|---|---|
| 2.4.11 Focus not obscured | The item with keyboard focus is never fully hidden by the message box, a sheet or a toast. Fix with `scroll-padding`. |
| 2.5.7 Dragging movements | Anything you drag (a sheet, a drawing on a photo) also works with taps. |
| 2.5.8 Target size | Every button is at least 24 by 24 CSS pixels, or has room around it. Apple asks for 44, Android 48. |
| 3.2.6 Consistent help | Help and report sit in the same place on every screen. |
| 3.3.7 Redundant entry | Sign-up never asks twice for the same thing. |
| 3.3.8 Accessible authentication | No puzzle the person must solve to sign in. Drift's hidden proof of work is fine. Never add a picture captcha as a fallback: captchas are the top complaint of screen reader users (https://webaim.org/projects/screenreadersurvey10/). |

https://www.w3.org/WAI/WCAG22/Understanding/focus-not-obscured-minimum.html ,
https://www.w3.org/WAI/WCAG22/Understanding/accessible-authentication-minimum.html

## Older rules that matter most, with a one-line test

- 1.1.1: every picture and icon button has a name.
- 1.3.1: headings, lists and labels are real HTML, not just looks.
- 1.3.4: works turned sideways and upright.
- 1.3.5: sign-up fields have `autocomplete`.
- 1.4.1: nothing is told by colour alone.
- 1.4.3: text is 4.5:1 against its background (large text 3:1).
- 1.4.4 and 1.4.10: nothing lost at 200% zoom; no sideways scrolling at
  320 px wide (400% zoom).
- 1.4.11: icons, box edges and the focus ring are 3:1.
- 1.4.12: wider letter and line spacing does not cut off text.
- 2.1.1 and 2.1.2: everything works by keyboard, and you can always Tab out.
- 2.1.4: one-letter shortcuts can be turned off.
- 2.4.1: a way to skip repeated blocks (skip link or landmarks).
- 2.4.3 and 2.4.7: focus moves in a sensible order and can always be seen.
- 2.5.3: the visible words of a button are inside its spoken name.
- 4.1.2: every control says what it is, its name and its state.
- 4.1.3: messages like "sent" or an error are spoken without moving focus.
  https://www.w3.org/WAI/WCAG22/Understanding/status-messages.html

## Chat and screen readers

- `role="log"` is a polite live region that reads only what is added at
  the end. It needs a name. Removed lines are not read.
  https://developer.mozilla.org/en-US/docs/Web/Accessibility/ARIA/Reference/Roles/log_role
- Sources disagree on putting the live region on the list itself. A
  November 2026 article says use one hidden announcer at the end of the
  page and write short lines into it, so the app controls the words and
  the rate.
  https://smashingmagazine.com/2026/11/making-immersive-llm-chat-experiences-more-accessible/
- A live region must already be on the page before its text changes:
  NVDA ignores the first change of a region just added. A region hidden
  with `hidden` or `display: none` never speaks; hide it only visually.
  https://www.sarasoueidan.com/blog/accessible-notifications-with-aria-live-regions-part-1/
- Screen readers differ a lot (tests from January 2026): VoiceOver on Mac
  skips polite regions while reading the whole page; most readers treat
  `assertive` like polite; TalkBack treats all as polite. Use polite for
  messages and keep `assertive` for errors.
  https://adrianroselli.com/2026/01/live-region-support.html
- `ariaNotify()` may now be in all browsers (not checked). Keep a live
  region as fallback if it is ever used.
- Each message: a list item. The reading order is who said it, the
  words, the time, what it replies to. Date dividers are headings: 71.6%
  of screen reader users move by headings. Do not make each message a
  landmark.
- Chats that are not open: do not read their messages. Put the unread
  count in the chat's name in the list ("Sam, 3 unread"), and at most say
  one short line such as "New message from Sam", grouped so bursts do not
  flood. Never use sound alone.
  https://accessibility.blog.gov.uk/2016/12/09/patterns-for-accessible-webchats/
- Slack lets people turn message announcements on or off and choose how
  much of each message is read. Up arrow from the box moves into the
  messages. https://slack.com/help/articles/360000411963-Use-Slack-with-a-screen-reader
- Teams reads reply counts and has previews off by default.
  https://support.microsoft.com/en-US/accessibility/teams/use-a-screen-reader-to-chat-in-microsoft-teams
- WhatsApp desktop users complain an open chat is not read out (user
  reports). Element once read only the time of a new message (2023).

## Keyboard

- F6 and Shift+F6 move between areas (Slack, Discord). Alt+Up and
  Alt+Down move between chats. Ctrl+K jumps to a chat.
  https://www.freecodecamp.org/news/using-discord-with-a-screen-reader/
- Skip links to the messages and to the message box.
- A long list (messages, people) is one Tab stop; arrows, Home and End
  move inside it (roving tabindex).
  https://www.w3.org/WAI/ARIA/apg/practices/keyboard-interface/
- Escape closes and sends focus back where it came from.

## Dialogs and other patterns

- `<dialog>` with `showModal()` makes the rest of the page inert, closes
  on Escape and focuses the first control; `autofocus` picks another.
  Send focus back to the opener in code.
  https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/dialog
- First focus: the heading for long content, the safest button for a
  confirmation, the first field for a short form the person opened.
  https://adrianroselli.com/2025/06/where-to-put-focus-when-opening-a-modal-dialog.html
- The @ suggestion list is a combobox with a listbox:
  `aria-expanded`, `aria-activedescendant`, arrows, Enter, Escape.
  https://www.w3.org/WAI/ARIA/apg/patterns/combobox/
- Tabs need a `tablist`. Toasts are `role="status"` and never take
  focus; a toast's only action must not vanish on a timer.
- The APG feed pattern is not for chat. Skip it.

## Photos, voice, calls, GIFs

- A photo with no description is read as "Photo from Sam", never a file
  name. Automatic descriptions are often wrong; label them if ever used.
  https://afb.org/blog/entry/social-media-and-alt-text
- A voice note's play button says who and how long: "Voice note from
  Sam, 0:42".
- Captions are not required for calls between people (WCAG 1.2.4), but
  W3C asks for text chat in calls and clear muted and speaking cues.
  https://www.w3.org/WAI/WCAG22/Understanding/captions-live.html ,
  https://www.w3.org/TR/RAUR/
- Motion that starts by itself and lasts over 5 seconds needs a way to
  pause it (2.2.2). With reduced motion on, show GIFs still, with a play
  button. Nothing may flash over 3 times a second (2.3.1).
  https://www.w3.org/WAI/WCAG22/Understanding/pause-stop-hide.html

## Seeing

- Use the WCAG 2 contrast ratio; it is the legal test. APCA was taken
  out of the WCAG 3 draft; use it only as a second opinion.
  https://adrianroselli.com/2026/04/wcag3-contrast-as-of-april-2026.html
- Focus ring: at least 2 px all round, 3:1 change; use `outline`, not
  `box-shadow`.
- Windows high contrast (`forced-colors: active`) removes shadows and
  background colours. Use outlines and borders (transparent ones stay),
  `currentColor` in icons, and system colours (`Canvas`, `CanvasText`,
  `Highlight`). Badges and dots need a border or text.
  https://developer.mozilla.org/en-US/docs/Web/CSS/@media/forced-colors
- Support `prefers-contrast: more` and `prefers-reduced-motion`.

## Phones

- 70.6% of screen reader users use VoiceOver on iPhone, 34.7% TalkBack.
- Font sizes in `rem` so the phone's text size setting is followed.
  Never block zoom (`user-scalable=no`). Never lock the orientation.
- Every swipe has a button too.

## Timers

- A time limit must be one of: can be turned off, can be made 10 times
  longer, or warns 20 seconds ahead and can be extended. Exceptions:
  real-time, essential, or over 20 hours.
  https://www.w3.org/WAI/WCAG22/Understanding/timing-adjustable.html
- The 6-hour letter delay is a delivery delay, not a limit on the
  person, so most likely outside the rule (the rule does not say).
- The 10-minute rejoin grace limits the person: say it in words and warn
  before it ends, or make sure nothing is lost.

## Testing

- axe-core 4.14.1 (December 2026). Deque says tools find 57% of problems
  by count; the older figure is 20-30% of rules. Tools are the floor.
  https://www.deque.com/blog/automated-testing-study-identifies-57-percent-of-digital-accessibility-issues
- 95.9% of home pages fail; 83.9% have low-contrast text (WebAIM Million
  2026, second-hand). https://webaim.org/projects/million/
- By hand: keyboard only; 200% and 400% zoom; Windows high contrast;
  reduced motion.
- Screen readers: NVDA with Firefox and Chrome, VoiceOver with Safari on
  Mac and iPhone, TalkBack with Chrome, JAWS if possible.
- Then test with disabled people.

## What chat apps most often get wrong

1. New messages are silent, or every one is read. Use one calm announcer
   with an on/off setting.
2. The live region is added late or hidden, so nothing is said.
3. Icon buttons with no name.
4. Focus lost when a sheet closes, or put in the wrong place when it opens.
5. Messages with no structure: no sender, no date headings, replies not read.
6. Low contrast on dark themes (grey times, placeholders).
7. No focus ring, or one that vanishes in high contrast mode.
8. Meaning by colour alone: gender colours, online dots, mentions.
9. Targets under 24 px.
10. The sticky message box or a toast hides the focused item.
11. An @ list that arrows and screen readers cannot use.
12. GIFs and animation that ignore reduced motion and cannot be paused.
13. Photos and voice notes with no name or length.
14. Silent timers.
15. Gestures with no button.

## Dyslexia (asked for by the owner, 2026-12-21)

The British Dyslexia Association's 2023 style guide could not be opened
(its page now returns 404); its points below come from the 2018 guide
and pages that quote it. The papers were read as abstracts or summaries.

### What the studies say

- Special dyslexia fonts (OpenDyslexic, Dyslexie) do not help. A 2026
  review of 15 studies (688 readers) found no effect on speed or
  accuracy; one font's small gain came from its spacing, not its letters.
  Wery and Diliberto 2017 https://pmc.ncbi.nlm.nih.gov/articles/PMC5629233 ,
  Kuster et al. 2018 https://pmc.ncbi.nlm.nih.gov/articles/PMC5934461 ,
  Marinus et al. 2016 https://pubmed.ncbi.nlm.nih.gov/27194598/ ,
  Azzarello et al. 2026 https://strathprints.strath.ac.uk/97732/
- Italics are harder to read; plain fonts such as Helvetica, Arial and
  Verdana do well. Serif or not makes no clear difference.
  Rello and Baeza-Yates 2013 (ASSETS).
- Bigger text helps dyslexic and other readers alike.
  Rello and Baeza-Yates 2017 https://link.springer.com/article/10.1007/s10209-015-0438-8 .
  GOV.UK uses 19 px body text.
- Wider letter spacing: studies disagree. Zorzi 2012 found it helped;
  Galliussi 2020 found letter spacing alone slightly slowed reading.
  https://pubmed.ncbi.nlm.nih.gov/22665803/ ,
  https://pmc.ncbi.nlm.nih.gov/articles/PMC7188700 . So it is a choice,
  not the default.
- Short lines: 27% faster reading for struggling readers.
  Schneps et al. 2013 https://pmc.ncbi.nlm.nih.gov/articles/PMC3776763
- Practice advice (not trials): line height 1.5, text aligned left (never
  justified), bold for emphasis, no underline except links, no italics,
  no ALL CAPS. https://ukhomeoffice.github.io/accessibility-posters/dyslexia ,
  https://www.w3.org/WAI/WCAG22/Understanding/visual-presentation.html
- Digits are read faster than numbers in words. Rello et al. 2013.
- Bionic Reading does not work (Snell 2024,
  https://pubmed.ncbi.nlm.nih.gov/38723450/). Coloured overlays have weak
  evidence. Neither is worth building.

### Colour

- The BDA asks for dark text on a light, not white, background and warns
  against very high contrast. That clashes with WCAG's push for high
  contrast; Dyslexia Scotland is surveying readers to settle it.
  https://dyslexiascotland.org.uk/contrasting-advice-what-colours-are-best-for-accessibility/
- No controlled study of dark mode with dyslexic readers was found.
  Pure white on pure black is harsh for some; preferences vary.
- Warm backgrounds (peach, yellow) beat cool ones, tested with black text
  only. Rello and Bigham 2017.
- WCAG 1.4.8 (AAA) asks that people can pick their own text and
  background colours.

### Settings other products offer

Microsoft Immersive Reader (text size; letter, word and line spacing;
line focus; page colours), Kindle (font, spacing, margins, page colour),
Apple Books (spacing sliders, themes; from a review, not checked).

### WCAG 1.4.12 Text spacing (AA)

The page must not break or cut text when a reader forces line height
1.5, paragraph gap 2em, letter spacing 0.12em and word spacing 0.16em.
https://www.w3.org/WAI/WCAG22/Understanding/text-spacing.html

### Not confirmed

The BDA 2023 figures; whether the "Make It Big!" readers (Rello, Pielot
and Marcos 2016, 18 pt read best) had dyslexia; Snell's sample size.
