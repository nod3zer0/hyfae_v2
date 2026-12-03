# 04: Role layer in the moderation gate

Status: open
Type: task
Blocked by: 03 (carrier predicate seam), 05 (vouch source) for the
public half only — the private half lands independently.

## Problem

"Whose judgment do I borrow" needs its own layer (ADR 0055 §3): today
the follow list conflates reading with endorsing, and there is no
personal outright-carrier vouch. Generalize `flaggerExclusions` —
already a one-member role map consulted above every weighting leg.

## Work

- New settings kv `moderation.flaggerPolicy` (the `effect_prefs.go`
  pattern): pubkey → `vouch | excluded`; absent = standard. Device-local
  storage for excluded; vouch also comes from the 11005 list (05).
- Replace `loadFlaggerExclusions` with a policy read: `excluded` → zero
  weight (today's behavior, unchanged semantics), `vouch` → outright
  carrier in post tallies, person tallies, and the carrier predicate
  from ticket 03 (no structural floor for vouch — the day-one carve-
  out).
- Uniform across: post flags, person flags, attestation weighting
  (ticket 07 consumes the same policy read).
- Non-consumers enforced by tests: agreement/stance, feed ordering,
  vote skill accrual / `adjustFlagTrust`, the 8803 vector (roles are
  config, not evidence), serving policy.

## Acceptance

- A vouched flagger's single person label applies on a thin target and
  on an established one (no floor).
- An excluded flagger contributes zero everywhere (existing tests keep
  passing; add attestation-weighting case with 07).
- Removing a vouch reverts to tally arithmetic with no storage residue
  (no engine writes happened).
- `moderation.effects` kill-switch still masters everything.
