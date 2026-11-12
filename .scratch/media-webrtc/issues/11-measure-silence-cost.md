# 11: Measure silence-cost in hyfsim — `DontHave` only on evidence

Type: research

Status: resolved

Blocked by: none

Origin: 2026-11-12 grilling session (issue 08, recommendation 4 / gap 4).

## Question

A requester who hears nothing cannot distinguish "nobody holds it" from
"nobody is listening" — the documented posture is "treat silence as
not-now, retry wider". A `DontHave`-grade response would let honest
non-holders decline cheaply. But every non-holder emitting a `DontHave`
multiplies request traffic by exactly the peers who *can't help* — the
worst possible emission profile, needing its own jitter/budget/ephemeral-kind
design (a new amplification surface whose only benefit is saved retries).

The session decided: **no wire change without evidence.** Measure the
cost the ambiguity actually charges first.

## What to measure (report-only, no protocol change)

Using hyfsim persona runs (the 25-persona, two-shared-hub shape
ADR 0048's budget work used):

1. **Dead-end wait**: seconds burned in `WHO_HAS_WAIT`/`REQUEST_TTL`
   on wants that end with zero `Have`s/answers.
2. **Re-issue count**: how many wants get re-issued wider per
   satisfied fetch, attributable to silence rather than absence.
3. **Wasted requester budget share**: fraction of a requester's
   emission budget consumed on no-answer wants.
4. Breakdown per relay-set shape (converged hub vs sparse), since the
   answer likely differs by topology.

## Trigger

File a `DontHave` design ticket only if the sim shows requesters
burning a meaningful budget share on dead-end waits. "Meaningful"
gets its number from this run, not from intuition — record it in
the `## Answer` when the measurement lands, and if the number is small,
record that the posture is correct and close.

## Answer (2026-11-13)

**Instrumentation landed** (report-only, zero protocol change):

`Backfill` now tracks every published want's outcome —
`backend/pkg/v3/network/backfill.go` gains
`wantTrackPublished`/`wantAnswered`/`wantTargetPending` maps plus
cumulative `wantTotalPublished`/`wantTotalAnswered`/`wantDeadEnd`/
`wantDeadEndWait`/`wantReissued` counters. `prunePending` converts a
want that aged past `PendingTTL` without a single `Have` into a
dead-end verdict and charges its wait; `RecordHave` marks a want
answered the moment any peer answers it (even holding nothing new);
`emitWantLiteral` counts a re-issue when the same target's previous
want is still unanswered. All five numbers surface as
`ReadingPanel.Pending.WantOutcomes`
(`{published, answered, deadEnd, deadEndWaitSeconds, reissued}`)
in every `netstate.jsonl` snapshot — the hyfsim export reads the field
verbatim, so the measurement rides the existing run machinery with no
per-run wiring.

Deterministic proof: `TestBackfill_WantOutcomesMeasuresSilenceCost`
(`backfill_test.go`) pins the whole ledger — answered-on-Have,
dead-end-with-wait at the horizon (2 dead ends × full TTL), re-issue
counting, the target freeing at the horizon so a fresh emission is
not a re-issue, and cumulative counters surviving the prune.

**How to run the full measurement** (the 25-persona shape):

```
cd backend && go run ./cmd/hyfsim run cmd/hyfsim/<config>.yaml --rundir <dir>
```

then read `WantOutcomes` off `<dir>/netstate.jsonl` per persona
(`jq '.reading.pending.wantOutcomes' <dir>/netstate.jsonl`). The
deterministic test's numbers are the mechanics check, not the
network answer — the topology-dependent shares (question 3 and 4)
need a real run with the LLM-bridge personas, same as the ADR 0048
budget assertions did.

**Verdict so far**: the trigger question is now answerable from one
sim run, but no run with the instrumentation exists yet (the
2026-11-11 overnight runs predate it). The `DontHave` design ticket
stays unfiled until a run shows requesters burning a meaningful
budget share on dead-end waits — exactly the session's decision.
