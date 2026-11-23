# moderation-package-tests-broken-by-cross-camp-gate

Status: implemented
Type: task
Found: 2026-11-23 during the protection analysis

## Problem

The cross-camp gate's landing (network-resilience ticket 03, change
`lqzwvpqr` — "one camp's word must not act alone") changed
`appliesTally` in `pkg/v3/modules/moderation/moderation.go` but never
updated the moderation package's own tests. **26 tests in
`pkg/v3/modules/moderation` fail on main**; the package is green one
revision earlier (`nwnmunznnowk`). It went unnoticed because the
ticket flows ran only `pkg/hyfsim`.

Verified: `go test -tags sqlite_fts5 ./pkg/v3/modules/moderation/` →
26 FAIL at main (`8d03f829`), 0 FAIL at `nwnmunznnowk`.

The failing set includes the tests that PROVE the protections the
system's security story rests on: `TestAppliesTallyRule`,
`TestModeration_HonoredFlagHidesFromFeed`,
`TestModeration_CoFlagRingDiscountsButLoneFlaggerDoesNot`,
`TestModeration_WeightedTallyTiers`, `TestModeration_VoteAgreeAppliesAndAccrues`,
`TestModeration_AppliedFlagVoteCanReverseAndPersist`, the community-tags
and media-automation suites, the flagger roster, and the hide-log tests.
Until they are fixed, the engine's protection guarantees are unverifiable
on main.

## Change

Re-grade each failing test to the gate's contract: a single trusted
flagger's label now lands in the PROMPT tier (or stays invisible for
unscored viewers) unless the test also seeds a habitually-disagreeing
cross-camp believer pair (co-rated ≥ 5, smoothed conflict ≥ 0.5) or the
viewer's own flag. Where the test's scenario needs an applied verdict
to exercise downstream behavior (hide log, reverse votes, roster
detail), seed the pair rather than weakening the assertion.

## Acceptance criteria

1. `go test -tags sqlite_fts5 ./pkg/v3/modules/moderation/` green.
2. No assertion weakened to "not applied" where the test's purpose was
   the applied-tier behavior — the pair-seeding path is used instead.
3. A CI or make target runs BOTH `pkg/hyfsim` and `pkg/v3/modules/...`
   so a harness-only green cannot mask an engine package again.

## Progress 2026-11-23 (implemented in the v2-protections workspace)

- All 26 failing tests regraded; `go test -tags sqlite_fts5
  ./pkg/v3/modules/moderation/` is green, and the full
  `./pkg/v3/modules/...` sweep passes (19 packages).
- Re-grade pattern: where the applied tier was the point, the test
  seeds a habitually-disagreeing believer pair (`gate_seed_test.go`'s
  seedDisagreeingPair: five shared flags, three conflicting values —
  the gate floor AND the independence sweet spot, distinct values so
  no store dedup collapses the history); where the old expectation was
  a single-voice apply, the tier regraded to prompt with the tally
  (and its arithmetic) still verified.
- Engine fixes the regrade surfaced:
  1. Agreeing voters join the gate's believer set (ticket 11's own
     "carrier or agreeing voter" definition).
  2. The gate consults the co-flag stock directly when the lazy memo
     has not priced the pair — vote-formed believers got no history
     read at all.
  3. The vote pass takes the ring discount (ticket 15): a co-voting
     ring no longer counts at full strength (the scout's gap).
  4. The community-tag contributor pass and the media tally clear the
     same cross-camp gate — both were silently ungated.
- Acceptance 3: the existing `ci` target already runs the whole
  backend (`go test -tags sqlite_fts5 -p 1 ./...`); the gap was the
  ticket flows' habit of running only `pkg/hyfsim` — process, not
  Makefile.
