# 02 — moderation: vote order, exclusion gate, carrier-fusion rule

Type: task
Status: open
Priority: P0
Source: review P0 #3, #4, #22

- `handleVote` publishes kind:8825 before applying locally (`moderation.go:1759-1770`); failed local apply strands a wire-published vote (own events skipped `:2525-2528`). Fix: apply first, `Published:false` on publish failure — match `handleFlag`:703 / `handleEndorse`:1303.
- Flagger-exclusion gate missing in self+foreign branches of `scoreVoterAlignment` (`moderation.go:1948-1964`); only implicit branch gates (`:2001-2005`). Gate each `applyVoterAlignment` like the implicit branch.
- Carrier-fusion attenuation: code computes product (`:1107-1109`), doc says smallest (`:1160-1166`); test only pins the 2-carrier case where they coincide. Decide (default: follow the documented "smallest" rule), align code+comment+test.

Acceptance: targeted tests for all three behaviors.

## Comments
