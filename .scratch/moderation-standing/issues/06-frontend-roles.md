# 06: Frontend — role picker, vouch list, standing settings

Status: open
Type: task
Blocked by: 04 (backend ops), 05 (vouch list wire)

## Problem

The role layer and the person-flag verdicts need user surfaces
(ADR 0055 §3; design doctrine applies — read
`docs/agents/design-doctrine.md` before any UI work).

## Work

- Profile screen: the role action row — vouch / stop vouching (public,
  writes the 11005 list), exclude / stop excluding (private). Copy
  says what each does to *the viewer*, not to the target.
- Flagger roster (`flagger_roster_screen.dart`): exclusion toggle
  becomes the tri-state role picker; roster rows show role + current
  weight posture.
- Settings: a "standing" section beside the existing moderation
  controls (kill-switch, CW selection, effect prefs, thresholds) —
  same screen, new group; the `_CwBlurTile` per-category row is the
  widget precedent.
- Follow list rendering stops implying endorsement: "listening"
  framing where the follow list is shown (the `listen` derived state is
  display-only — no new backend state).
- Person-flag inbox stays the reversal surface for applied person
  verdicts (it already renders unresolved-first with the 8825 vote).

## Acceptance

- Design doctrine guard + theme contrast tests pass.
- No public surface renders `excluded` (it is device-local).
- Vouch/unvouch round-trips through 11005 and is visible on the other
  device.
