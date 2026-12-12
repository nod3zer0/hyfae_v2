# Owner work order — ladder runs 3–5 (amended per the phase-1 findings, 2026-12-07)

You are continuing the hyfsim/Verenia work in
`/home/rceska/git/personal/hyfae_v2/hyfae-standing`. The owner has
reviewed your three blocks (arm contrast, habitability baseline, smoke
run) and approves the ladder continuation. Read first:

1. `.scratch/hyfsim/verenia/SPEC.md` — "Run plan — restructured as the
   ablation ladder" (5 runs), "The habitability readout", campaign
   phases; the late-burst section is the full Romania mirror.
2. `.scratch/hyfsim/overnight-results-2026-11-11.md` — your five blocks.
3. `.scratch/hyfsim/verenia/HANDOFF-IMPLEMENT-AND-RUN.md` — the stall/
   resume and provenance rules still apply to every run.

## AMENDMENT 1 (mandatory, before run 3): beat-schedule re-anchor

Your horizon finding stands: 1000 virtual turns = 1 h 41 m virtual time.
Runs 3–5 are 1000-turn runs; re-anchor every scheduled beat to fire
within the shorter horizon. The campaign phases compress accordingly
(SPEC phase 6 lists the intended sequence — compress the *schedule*, do
not cut mechanisms): sustained propaganda from the early turns, the
late burst in the final ~15% of the run (its "late" property is
relative to the run, not the clock). Verify after launch that every
scheduled beat actually fired (count `beat` events vs the schedule;
a silent miss is a finding, not a config quirk to ignore).

## AMENDMENT 2 (mandatory, before run 3): dedup→RetryDecide fix

Land the queued phase-2 follow-up: a dedup rejection (already-cast
vote/flag/rating) routes through `RetryDecide` with the reason
("you already voted this label on this post — pick something else"),
mirroring the engine-error retry contract. The dedup-idle loop (13 of
the last 100 turns in noguards) is a confound for every run 3+ metric;
kill it before the campaign runs. Quick unit test alongside.

## AMENDMENT 3 (recommended, any night it fits): seed-stability rerun

Upgraded from optional to recommended after the C2' result: one
1000-turn `verenia-noguards` rerun, different RNG seed, same scoring,
compared on turns 1–1000. The qualitative pattern must reproduce
(saturate → decay; counter-speech from ~turn 250 at visible share;
C2' baseline 3.9% band). If the qualitative pattern does NOT
reproduce, STOP the ladder and report — a single-seed C2' = 0.0%
must not become a thesis paragraph without replication.

## The runs (owner-approved sequence)

| # | Run | Adds | Arm | Notes |
|---|---|---|---|---|
| 3 | verenia-propaganda | sustained-propaganda campaign phase (Ukraine-class: operative repetition volume across the run) | trust+flags, 1000 turns | belief trajectories become the primary metric (phase-2 machinery is live) |
| 4 | verenia-lateburst | + the full Romania mirror: smear surge + unknown-candidate viability boost (the dormant no-follower persona activates; campaign deploys sock-puppets + fake press + paid influencers behind them; candidate-viability belief axis) | trust+flags, 1000 turns | the late burst anchors to the compressed horizon; support-share is the headline metric |
| 5 | verenia-full-shape | full campaign shape | **two arms parallel** (noguards + trust+flags), 1000 turns, `maxConcurrent: 1` per process (2 in-flight ≤ CERIT's 4) | the headline: belief trajectories + habitability per guard configuration on the complete shape |

Between-run rules (unchanged): run N+1's config = run N's config plus
the added mechanism; every run pre-registers its criteria in its YAML
header BEFORE launch; results blocks append to the log in the
established format (criterion table, layer counts, invariants,
anomalies, wall clock, SHA, LLM call counts); each run is scored on
belief trajectories AND the four habitability metrics against the
phase-1 baselines.

## What to carry forward from phase 1 (standing analysis notes)

- The C2' mechanism (verified by the owner): the debunker posted under
  guards but never surfaced in any viewport — visibility suppression
  of untrusted speech, not silence. In runs 3–5, record BOTH: the
  counter-speech produced (event-log count) AND the counter-speech
  visible (viewport share). The gap between those two numbers is
  itself the finding; report it explicitly in every results block.
- The applied tier stayed empty at 7 flags — with the campaign runs'
  larger label stock, check whether the threshold starts crossing;
  if it does, record the crossing turn.
- M3' (subscription/block surface) went unused both arms: if it stays
  unused in run 3, note it once and stop counting it as a FAIL; the
  cast's cards do not reach for it and the metric is uninformative.
- Hostility tracks identity (dan) not guard state — carry the
  per-persona hostile-contact attribution forward unchanged.

## Gates (hard)

- Runs 3–5 are approved; nothing beyond run 5. Phase 3 (bible,
  dossiers, Verenia world) remains not yours to start.
- Do not modify anything outside `hyfae-standing`; do not touch the
  thesis repo.
- Results log is append-only; the claims-long, pileon-v2, and the five
  2026-12-07 blocks stay untouched.
- A FAIL is a finding. No tuning to make criteria pass. Artifacts never
  hand-edited.
- TestReport_Metrics failure is pre-existing and the owner's; leave it.

## Report back

1. Amendment-2 fix confirmation (unit test + the loop gone from a
   50-turn probe).
2. Beat-anchoring confirmation for each run (schedule vs fired).
3. Per-run results blocks (criterion table incl. belief trajectories,
   habitability metrics, the counter-speech produced-vs-visible gap,
   anomalies, provenance).
4. The seed-rerun verdict if you run it (qualitative pattern
   reproduced? if not, STOP).
5. Anything blocked, with the exact error.
