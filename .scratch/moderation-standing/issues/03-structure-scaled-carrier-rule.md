# 03: Structure-scaled carrier rule

Status: open
Type: task
Blocked by: 02

## Problem

The lone-carrier fusion (`labelApplyP` anchor) lets one strongly trusted
flagger apply a person label outright — right for fresh trolls, too hot
for established accounts (the blast-radius question left open when person
flags shipped). ADR 0055 §2 scales the acting rule by the target's
structural standing.

## Work

- In the person tally paths (`personTallyApplies` /
  `FeedAuthorsFlagBlocked` in `person_block.go`, and the sender-standing
  gate's predicate): when the *target* is structurally thin, today's
  rule stands (single honored flagger applies outright); when
  established, a single computed-trusted flagger contributes to the
  tally instead of applying — the tally path (≥ 0.1) and vouch-role
  carriers still apply.
- Composes with `crossCampGate` (do not duplicate its checks; the gate
  stays).
- vouch-role carriers bypass the structural floor — handled in ticket
  04's integration; keep a clean seam here (carrier predicate takes
  role + structure as inputs).
- Quarantined targets stay on the ADR 0041 alarm path (unchanged).

## Acceptance

- Fresh troll + one honored flagger → gone from feeds and ingest at the
  next read (fast removal preserved).
- Established account + same flagger → flagged badge/tally
  contribution, feed presence unchanged; with tally support → applies;
  disagree → reverts.
- Both consumers (feed seam, ingest gate) follow the same predicate —
  test pins no divergence.
