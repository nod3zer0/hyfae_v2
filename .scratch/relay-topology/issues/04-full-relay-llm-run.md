# 04 — The full LLM run on the relay fabric

Status: open

Blocked by: 02, 03

The capstone run: factcheck cast on `net: relay` with the default
two-community topology, LLM-driven, capped by turns like factcheck3.
Everything earlier runs measured (check reach, foreign attaches,
wiki.revised, save/proposeMerge uptake) now on the real fabric, plus the
relay section from ticket 02. Compare against the FakeNetwork runs to
quantify what the bus was hiding — delivery lag it never had, coverage
it always reported trivially, attachments it always delivered.

## Answer

(to be filled with the comparison table)

## Run log

- 2026-10-22 ~23:59: first launch booted the **fake** wire — the
  `./hyfsim` binary predated the relay config keys and yaml silently
  dropped `net:`. Caught via zero relay listeners in `ss`; binary
  rebuilt (`go build -o hyfsim ./cmd/hyfsim`), run dir wiped,
  relaunched. Relay mode then verified: 3 hub listeners, 95 established
  loopback connections. The rebuilt binary also records `net: relay` +
  pins in the run's run.yaml, so a resume is faithful (the old dump
  did not).
- Both LLM runs share one API token → mutual 429s (20 leaked into
  factcheck3, 6 into this one). Paused at turn 59; factcheck3 gets the
  clean air until it exits, then this run restarts **fresh** (turn-59
  429 residue not worth keeping).
- 59-turn fabric preview (report written at shutdown; all numbers below
  are from that preview, snapshot granularity 59 turns = one snapshot):
  - Hub ledgers: 73/45/8 stored; kind:1 15/4/0; kind:30007 1/1/0 —
    attachments published from two hubs reached their stores.
  - Coverage: 100% for every persona with follows (seed edges carry the
    seeded outbox fact); klara 0/0. Expect this to become interesting
    mid-run: LLM-originated follows arrive without outbox facts and
    will drag the ratio — the real measurement the 59 turns were too
    short for.
  - Cross-hub post sightings: 30 sighted pairs, 468 never, over 19
    crossing posts — sightings follow the seed follow graph; lag reads
    are snapshot-artifact (+56/+59) until the full run's snapshot
    cadence smooths them.
