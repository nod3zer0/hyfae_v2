# 11: Measure silence-cost in hyfsim — `DontHave` only on evidence

Type: research

Status: open

Blocked by: none

Origin: grilling session 2026-11-12 (issue 08, recommendation 4 /
gap 4).

## Question

A requester who hears nothing cannot distinguish "nobody holds it"
from "nobody is listening" — the documented posture is "treat silence
as not-now, retry wider". A `DontHave`-grade response would let honest
non-holders decline cheaply. But every non-holder emitting a
`DontHave` multiplies request traffic by exactly the peers who *can't
help* — the worst possible emission profile, needing its own
jitter/budget/ephemeral-kind design (a new amplification surface whose
only benefit is saved retries).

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
gets its number from this run, not from intuition — record it in the
`## Answer` when the measurement lands, and if the number is small,
record that the posture is correct and close.

## Answer

(measure, then fill in)
