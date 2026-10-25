# 11 - hyfsim validation and the before/after figure

Type: task
Status: open
Blocked by: 03, 05, 08

## Purpose (owner's framing, decision 13)

hyfsim personas run against the real WoT engine, ratings and
trust-ranked feed included (`backend/pkg/hyfsim/brain.go`), and its
job is to prove the app behaves before real user testing. After this
effort it has a second job: **validate the new algorithm where the
old one measurably fails** — the audit's central behavioral claims
stop being argued and get *shown* on this system.

## Scenarios (two, minimal)

1. **Astroturf ring**: N coordinated accounts mass-endorse/flag
   garbage while holding thin graphs. Measure: the ring's
   influence on the viewer's feed/tiers under (a) pre-effort
   scalars, (b) SL engine. Expected: ring volume moves the old
   engine, moves the new one little — its evidence arrives
   low-trust and u-high and discounts to near-nothing; the ring's
   own derived trust stays capped (ticket 06's scenario at graph
   scale).
2. **Trusted dissenter vs lukewarm majority**: one deeply trusted
   peer dissenting, several weakly-trusted agreeing. Measure: does
   the dissenter's d-mass survive into the viewer's trust of the
   target? Old averaging: averaged away. New discount+fuse:
   survives as visible d-mass (ticket 03's unit test, at persona
   scale).

## Before/after mechanics

`git`/`jj` history holds the pre-effort engine; the figure is one
scripted comparison per scenario (old binary vs new binary, same
persona traces, same seeds — hyfsim is deterministic enough to be
"repeatable" by design; reuse the overnight harness rather than
inventing a runner). Output: one figure (or two small ones) for
ticket 12, with the raw traces kept beside it.

## Acceptance and honest limits

- Both scenarios run on the SL engine as a routine overnight (the
  real-user-testing gate), verdicts sane, no crashes.
- The before/after figure exists with the traces to back it.
- **Degradation clause**: if persona nondeterminism makes the
  comparison too noisy, the figure is allowed to be a *synthetic
  trace* generated from the engine directly (fixed inputs, engine
  output, no LLM in the loop) — say so in the thesis caption rather
  than overselling a noisy run. Do not spend December fighting
  nondeterminism beyond one attempt.
