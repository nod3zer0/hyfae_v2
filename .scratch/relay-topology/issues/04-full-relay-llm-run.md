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
- 2026-10-23 03:48 launch: **compromised run, discarded.** The launch
  command was replayed (harness retry) while the first copy was alive —
  the in-chain pgrep printed a count but never gated — so a second
  copy booted on the same rundir and took the resume path (surviving
  log: seq 1 = "resume at turn 59" with a *re-fired* dan-home beat,
  i.e. it read the state checkpoint but not the first copy's unflushed
  event log). Two processes on one store set collided; the survivor
  ran to 3000 turns with an EMPTY follow graph — coverage 0/0 for all
  50 at exit, zero follow ops, 0/26,554 cross-hub sightings,
  grains-poison 0 appearances.
  - Still-valid numbers from it (they don't depend on follows):
    foreign attach rate 26/1000 turns vs factcheck3's 107/1000 (~4×
    suppression; own-hub attaching unaffected — 140 vs 103/1000, even
    higher); check-reach on posts that did spread 47/48 fluoride and
    24/25 5g; hub ledgers 1180/979/162 stored; zero act-level errors.
  - Cross-hub delivery/coverage/lag numbers from this run are
    **invalid** — follow-graphless by accident, not by fabric.
  - Repro test `TestRelayResumeKeepsFollowGraph` (pkg/hyfsim): a clean
    relay-mode resume KEEPS the follow set (total 1/1 → 1) and only
    loses the seeded outbox fact (reachable 0 — addressing
    re-converges on the next follow-set change). So 0/0 totals were
    collision damage, not resume behavior; factcheck3's numbers are
    unaffected (its 23:19 restart was fresh — its log opens with the
    seed block, never a resume line).
- 2026-10-23 07:50 relaunch: clean and guarded (`if pgrep; then REFUSE`),
  rundir wiped first; verified seed block at seq 1 (154 seeds), 200
  hub connections, no 429s. `## Answer` measures THIS run.
  Relaunch lesson recorded in personal memory (retry-replay of launch
  commands: guard with pgrep-as-gate, not pgrep-as-printout).
