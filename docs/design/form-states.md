# Form states

Problem: every form (the enter card, Save my card, Change password,
Delete account, Report, the desk forms) handled "busy" and "error" by
hand. A form could be sent twice, or show an old error after a fix.

Now every form follows one state machine, `FORM` in `web/core/forms.js`.
The form shows its state as `data-state`, so tests and CSS can read it.

```mermaid
stateDiagram-v2
  [*] --> editing
  editing --> invalid: submit, a field is wrong
  editing --> sending: submit, all fine
  invalid --> editing: type or pick
  invalid --> sending: submit, now fine
  sending --> done: server says yes
  sending --> refused: server says no, or no network
  refused --> editing: type or pick
  refused --> sending: submit again
  done --> sending: send again (desk forms stay open)
```

| State | What the person sees | Way out |
|---|---|---|
| editing | The form, nothing marked | Submit |
| invalid | A red message with an icon under each wrong field; the cursor on the first one; nothing was sent | Fix a field, or submit |
| sending | Submit and tabs locked, so it goes once | Wait for the answer |
| refused | The server's reason in the island at the top of the page, and also under the field when it is about one field | Fix and submit again |
| done | The form closes, or the room opens | - |

Every form says a refusal in the island in the top bar, where every
note shows, black on white with a ! mark (`showFormError` in
`web/ui/controls.js`). No form has an error box of its own since
2026-12-12, by the owner's choice: one place for every error. The island
sits over an open sheet, and a new try takes the old reason away. The
desk's forms do the same. The enter card still has a box, for calm notes
only ("You left the room.", a switched-off account's way back).

A move nobody designed (for example "done" with no request out) is
refused and reported, like every other machine (`web/core/machine.js`).

## Errors on the enter card

The card checks every field before it asks the server
(`web/session/entrycheck.js`):

| Field | Message |
|---|---|
| Name empty or 1 character | Pick a name of 2 to 32 characters. |
| Name with a space | No spaces in a name. Try _ or . instead. |
| Name with other signs | Use only letters, numbers, dots, dashes and underscores. |
| Age empty | Enter your age. |
| Age with a fraction | Enter your age in whole years. |
| Age under 18 | You must be 18 or older. |
| Age over 99 | Enter an age up to 99. |
| I am not picked | Pick who you are. |
| Email empty | Enter your email. |
| Email the wrong shape | That does not look like an email. |
| Password empty | Enter your password. |
| Password under 8 (new account) | Use at least 8 characters. |
| Terms box not ticked | Tick the box to agree to the Terms of Service. |

Server refusals go under the field they name (name, age, email,
password). "invalid credentials" reads "Wrong email or password." and
shows in the island, like the others (too many tries, server down, no
network).

## Tests

- `tools/e2e/unit/forms.test.mjs`: every listed move lands where the
  table says, and unlisted moves are refused.
- `tools/e2e/unit/entrycheck.test.mjs`: every check and message above.
- `tools/e2e/tests/01-entry.mjs`: the card in a real browser goes through
  invalid, editing, sending (with locked tabs) and refused.
