# Gender words, orientation and flag faces

Approved 2026-12-21. The board is `docs/design/tonight/pride.html`; the
research is `docs/research/gender-and-orientation.md`.

## What people see

- **Sign-in card.** "I am" shows three chips: Woman, Man, Other. Other
  opens the whole list on the same page:
  - Women: Woman, Trans woman, Cis woman, Transfeminine.
  - Men: Man, Trans man, Cis man, Transmasculine.
  - Non-binary and more: Non-binary, Genderqueer, Genderfluid, Agender,
    Bigender, Two-Spirit, Questioning.
  - Femboy, and the four couple choices.
  - A search box at the top hides rows and empty groups.
  - "Not listed": a word of my own (2 to 24 letters, spaces and dashes)
    and the group I am shown in when people filter (Women, Men or
    Non-binary people). The word is checked by the word filter like a
    name.
- **The group stays the filter.** Each word belongs to one group (the
  gender we always had). Filters and the "Who can knock" rules use only
  the group. Old accounts keep their gender and have no word.
- **Cards.** A word shows in place of the group: "Trans woman, 25".
  Hide gender hides both.
- **My card** has three new parts, each saved the moment it changes:
  - "How I describe my gender" opens the same list, held to my group.
  - "Who I am into": up to 3 of Straight, Gay, Lesbian, Bisexual,
    Pansexual, Queer, Asexual, Demisexual, Bi-curious, Questioning. No
    words of my own here.
  - "Show on my card": off by default. Until it is on, nobody but me
    sees my orientation. It is never a filter and never logged.
  - "Wear a flag on my face": off by default. While on, I pick one of
    13 flags (Rainbow, Trans, Bi, Pan, Lesbian, Gay men, Non-binary,
    Asexual, Aromantic, Genderqueer, Genderfluid, Agender, Bigender).

## Flag faces (Chevron)

- The face is the same animal mask (same name, same shape). Each mask
  facet takes one whole flag colour. The colour bands follow
  `y - 0.55 * |x - centre|`, so they bend in a V around the eyes.
- Dark colours (the lesbian and asexual stripes) are lifted toward white
  until they reach 3:1 on the dark background, so every band can be
  seen. The outline is off-white (`#F2EEE6`). No gender colour, no
  finish.
- Address: `/avatar/v3/flag-<key>/<name>`. The flag stands in the gender
  part of the address, so it is cached like any other face.
- Code: `internal/avatar/flag.go`. Picked from four drafts (rows, rings,
  chevron, mosaic) kept in `docs/design/tonight/faces/pride/`.

## Safety where being LGBTQ is a crime

- 65 countries (the Human Dignity Trust map, 2026) are listed in
  `internal/user/identity.go`.
- If the country I signed up in, or the country I am in right now, is
  one of them:
  - others see no gender word, no orientation and no flag (the server
    removes them from every card, profile and open chat);
  - My card says why, in place of the three parts, so nobody thinks it
    is safe to switch them on.
- What I saved is kept. It shows again when I am somewhere safe.

## Where it lives

| Part | File |
|---|---|
| Words, groups, flags, countries, parsing | `internal/user/identity.go` |
| What others see | `internal/user/view.go` (`Card.Shielded`), `internal/chat/client.go` (`shownUser`) |
| Columns | `gender_word`, `orientation`, `show_orientation`, `flag` (schema 27) |
| Wire | Card fields 13-15, Revealed 25-27, Self 28-29 |
| Flag faces | `internal/avatar/flag.go` |
| Page | `web/ui/identity.js`, `web/core/words.js` |
| Tests | `internal/user/identity_test.go`, `internal/avatar/flag_test.go`, `tools/e2e/tests/26-pride.mjs` (PRIDE-1 to PRIDE-6) |

## Left out on purpose

- Orientation words of one's own: a free text field about sex is where
  abuse goes first, and a fixed list is enough for a first version.
- More than one flag: one flag reads clearly on a small face; two do
  not.
- Filtering by orientation: it would let people search for a group to
  target.
