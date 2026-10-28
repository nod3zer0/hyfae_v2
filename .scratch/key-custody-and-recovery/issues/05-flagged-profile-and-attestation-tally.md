# 05: Flagged profile, migration claim, and a tally the reader can use

Type: task
Status: not started
Blocked by: 04
ADR: 0041

Write the copy before the widgets. The design doctrine applies to all of it —
read `docs/agents/design-doctrine.md` first, and `design_doctrine_guard_test.dart`
plus `theme_contrast_test.dart` run in the normal suite.

## Scope

- **A control the reader can find while panicking**: "my account is compromised"
  on the account screen beside the recovery row (`account_screen.dart:161-169`),
  not three settings deep. Confirmation names the consequence before it signs.
- **Flagged state on a profile and in feeds**: visible, and the profile stays
  readable so attestation can happen. Not a blank page — a blank page is what
  makes a false alarm indistinguishable from a outage.
- **The migration claim shown on both sides**: old profile points at the new
  identity, new profile says where it came from.
- **The tally, recomputed locally**, with its denominator: "20 of the 24 people
  you trust on this topic believe this". "20 attest" alone is not a thing a reader
  can act on, and a number supplied by the claimant is not a number.

## Rules

- Never render the compromised key's own affirmation of a successor. Denial from
  it is meaningful and may be surfaced; agreement is attacker-supplied data shown
  as reassurance, which is the vulnerability the whole design turns on
  (ADR 0041).
- Copy states what this cannot do: nothing already delivered is retracted, and no
  other client honours any of it.
- Recovery restores a network, not an audience — the copy must not imply that a
  migrated account picks up where the old one left off with strangers.

## Tests

- Widget tests against a projected quarantine: flagged banner present, follow
  button state, tally rendered from fixtures, and a fixture where the claim
  carries a fake count that must not appear.
- Contrast and doctrine gates over the new states, including the flagged/warning
  colour pairing.
- No emoji, no raw colours, no one-sided borders on the flag treatment (the
  guards enforce all three).
