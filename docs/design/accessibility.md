# Accessibility (2026-12-21)

The owner asked for Drift to work for disabled people, the way a UI/UX
designer would do it, with research. The research, with sources, is in
`docs/research/accessibility.md`. The target is WCAG 2.2 level AA. This
note is the audit, the decisions, what was changed and what is left.

## How it was checked

- **Automated:** axe-core 4.14.1 (WCAG 2.2 A and AA plus best practice)
  on 8 screens, laptop and phone: the front page, the Lounge, Tonight, a
  profile, a private chat, the Leave sheet, the Chats list and Me.
  - Before: 4 rules failed on every signed-in screen.
    - Tabs marked `role="tab"` with no tab list (critical).
    - No `main` landmark.
    - No top heading.
    - The chat header button's spoken name did not hold its visible
      words (serious).
  - After: none fail. The browser test
    `access laptop/phone: every main screen passes the accessibility
    checker` keeps it so (ACCESS-1).
- **Keyboard pass:** every focus stop on the Lounge, a profile and a chat,
  with its size and focus ring.
- **Code review:** every file in `web/`, read line by line against WCAG
  2.2 AA.

Tools find only part of the problems (Deque says 57% by count; older
figures say 20-30% of rules). Testing with real screen readers and with
disabled people is still to do (see Left to do).

## Decisions

| Question | Decision | Who |
|---|---|---|
| The privacy curtain blurred private chats whenever the mouse left the window, so keyboard, on-screen keyboard and voice control users saw their own chat blurred while typing | The mouse leaving no longer blurs. A key press, a tap or focus moving inside the page lifts the blur at once. Switching windows, tabs or apps still blurs. A setting in Me turns the curtain off. | Owner |
| Private photos show only while held. Tremor, switch and screen reader users cannot hold | A setting in Me, off by default: "Tap to show private photos". One tap shows, the next hides. View-once photos still count once and still close at 10 seconds. | Owner left it to the designer |
| The photo viewer closed, and used up a view-once photo, whenever the window lost focus. On-screen keyboards, dictation and screen reader windows take focus too | It closes when the tab is hidden, on the screenshot keys and on printing; no longer on focus loss alone | Owner |
| How a screen reader hears new messages | One calm voice (`web/core/announce.js`), not live regions on the lists. Every private message in the chat on screen is read in full. Another chat gets "New message from X", at most once in 10 seconds per person. Room lines are read as "name: words" while the Lounge is on screen and focus is not in a private chat. More than 3 within 1.5 seconds are summed up. The lists stay `role="log"` with `aria-live="off"`. | Designer, from the research: a list drawn again on every message was read again, the Lounge can take dozens of lines a second, and each line's Reply and Report buttons were read with it |
| Dyslexia fonts (OpenDyslexic), Bionic Reading, coloured overlays | Not built: studies show no benefit | Designer, from the research |

## Changed (nothing on screen moves)

- **Messages:**
  - New messages are read out as described above.
  - Each private bubble starts with hidden words: who wrote it and when.
    Before, only the side of the screen said who.
  - A Lounge line that continues a run (no name shown) says who and when.
  - A line to me says "To you".
  - A quote says "In reply to X:".
  - Tapping a quote moves focus to the message it names.
- **Landmarks and names:**
  - The signed-in screen has a `main` and a hidden top heading.
  - The main tabs are buttons in a nav with `aria-current`, not ARIA tabs.
    Their badges are spoken as "3 unread" or "2 mentions of you", not "@2".
  - The page title names the tab ("Lounge · Drift").
- **Sheets:**
  - Every sheet is named by its first heading; the photo viewer is "Photo".
  - Focus goes back to the button that opened a sheet, even when that
    button was drawn again meanwhile.
  - Back from a chat puts focus on its row in the list.
  - A form sheet's field is named by the sheet's title and described by
    its help (the letter box had only a placeholder).
- **The @ list:**
  - It is a combobox. The box points at the picked row; rows are not Tab
    stops.
  - Escape closes only the list. Before, it also dropped the reply being
    written.
- **Focus:**
  - A Tonight card that redraws or leaves keeps focus on itself or the
    card beside it. Before, focus fell to the top of the page whenever
    anyone came or went.
  - Hidden file pickers are no longer invisible Tab stops.
  - Change photo is a real button.
  - My own name in the Lounge is text, not a button that does nothing.
- **Notes (toasts):**
  - A note stays while the pointer is on it or focus is in it.
  - The pass countdown changes its words without being read out every
    second.
  - The note box is no longer a live region around live regions, so a
    note is not read twice.
  - Notes are white, and the white focus ring vanished on them. Their
    ring is now black.
- **Other spoken changes:**
  - Going offline and coming back online are said once. Before, the bar
    was added with its words already in it, which is often not read.
  - Call events are read from a region that exists from the start.
  - A view-once photo says "5 seconds" once, not every second.
  - The voice note button says Pause while playing.
  - Flags are read as the country's name, not two letters.
- **Keyboard:**
  - Arrow keys move between the choices of every radio group.
  - The sign-in tabs are one Tab stop, with arrows, Home and End, and the
    card is their tab panel.
- **Target size:** two small buttons are now at least 24 px, the tag
  remove x and the note close x (WCAG 2.5.8).

## Changed on screen (approved by the owner from `docs/design/tonight/accessibility.html`)

1. **Me, Accessibility** (a new row). All four are kept on this device:
   - Read new room messages aloud: Every message (default), Only to me,
     or Off. Private chats are always read.
   - Tap to show private photos (off).
   - Hide chats when I look away (on).
   - Easier reading (off).
2. **Reading, for everyone:**
   - Message line height is 1.5.
   - Long lines end at about 65 letters.
   - Every font size is in rem, so the browser's text size setting works.
   - Buttons have a smallest height, not a fixed one, so they grow
     instead of cutting their words.
3. **Easier reading** (`web/core/reading.js`, a class on the page):
   - 18 px text.
   - Message line height 1.8, letter spacing 0.12em, word spacing 0.16em
     (the WCAG 1.4.12 values).
   - Lines end at about 34 words' width.
   - Off-white `#E8E6E1` on `#121212`.
4. **Keyboard:**
   - The text box has the same 2 px focus ring as other controls.
   - The first Tab shows "Skip to message box", then "Skip to people and
     chats" (WCAG 2.4.1).
5. **Errors:** an error note stays until it is closed. It has a close
   button and shows all its words. Calm notes still go by themselves.
6. **Phone profile:** Previous and Next show as well as swipe (WCAG
   2.5.1).
7. **Windows high contrast:**
   - Switches have edges and knobs in system colours, so on and off
     differ.
   - The open tab is underlined.
   - A line to me has a side bar.
   - The picked choice has an outline.

Tests: ACCESS-9 to ACCESS-15 in `tools/e2e/tests/25-access.mjs`.

Two things the full test run found once errors stayed:

- The sign-in note "No spaces in a name. And 3 more below." stayed after
  the name was fixed, now wrong. Fixing any field now takes the note away;
  each other field keeps its own message.
- A long error on a 320 px phone is taller than the top bar. An error now
  starts in the bar and may grow down over the page (it has a close
  button). Calm notes still stay inside the bar (NOTE-1).

## Left to do

- The Lounge is still about 3 Tab stops per line. The skip link (above)
  is the WCAG fix. One Tab stop for the whole list with arrows inside
  (Slack's way) would be better. F6 to move between areas is not built.
- Single choices built as toggle buttons (gender, report reason, staff
  role) use `aria-pressed`; a radio group would be more exact.
- Moving GIFs in the Lounge loop with no pause where they appear, and the
  GIF picker animates even with reduced motion (WCAG 2.2.2).
- Strings not yet in `words.js`: Open photo, Open GIF, Photo, Close, the
  tag editor's, Pick a reason.
- The desk (staff only): the reported voice note plays by itself, and its
  tables are divs.
- Test by hand with VoiceOver on iPhone and Mac, NVDA with Firefox, and
  TalkBack. Then with disabled people.
