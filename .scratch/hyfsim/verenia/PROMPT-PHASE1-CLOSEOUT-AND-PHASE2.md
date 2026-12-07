# Owner work order — phase-1 closeout, phase-2 build, simplified ladder (2026-12-07, v2 — SUPERSEDES v1)

You are continuing the hyfsim/Verenia work in
`/home/rceska/git/personal/hyfae_v2/hyfae-standing`. This is version 2 of
the work order; if you received an earlier "PROMPT-PHASE1-CLOSEOUT-AND-PHASE2"
file, discard it — this file is authoritative. Read FIRST:

1. `.scratch/hyfsim/verenia/HANDOFF-IMPLEMENT-AND-RUN.md` (Step 2, the NOTE).
2. `.scratch/hyfsim/verenia/SPEC.md` — sections "Run plan — restructured as
   the ablation ladder" (now 5 runs, with the cuts note), "The habitability
   readout", and the campaign phases.
3. `.scratch/hyfsim/overnight-results-2026-11-11.md` — your noguards block.

## Verified current state (do not re-derive)

- Ladder run 1, `verenia-noguards`: **COMPLETE** (2000/2000) and scored.
- Ladder run 2, `verenia-trustflags`: **IN FLIGHT**, turn ~590/1000,
  `maxConcurrent: 2`, config cut to 1000 turns. Monitor only until exit.

## THE LADDER IS NOW 5 RUNS (owner decision today)

1. noguards 2000 — done. 2. trust+flags 1000 — in flight. 3. + sustained
propaganda (Ukraine-class), single arm, 1000 turns. 4. + late burst &
candidate boost (the full Romania mirror: smear surge + unknown-candidate
viability boost), single arm, 1000 turns. 5. full shape, TWO arms parallel
(`maxConcurrent: 1` per process, 2 in-flight ≤ CERIT's 4).

**Cuts you must respect**: the Myanmar-class hate pivot & pile-on is CUT
(do not build the role layer or minority mapping for the ladder); the
trust-only third arm is CUT everywhere; the dedicated tailored-vs-generic
framing measurement is folded away — the deceived-influencer persona
STAYS inside run 3's operatives, but no separate framing-probe run.

## TASK A — monitor run 2 to completion

Stall/resume rules per the handoff (turn-timeouts filed, two-restart cap,
resume restores turns/beats). No config changes, no early restart short
of a stall.

## TASK B — score run 2 and write the phase-1 contrast

Score per pre-registration (handoff §1g): C1' terminal reach < 25% of
peak, C2' opposing share ≥ 0.33, C3' ≥ 20 distinct applied sets, C4'
spammer label reaches applied tier, C5' ≥ 90% top-10 divergence vs
noguards, M1' penetration ≥ 25 personas for a claim, M2' carrier echo
sets, M3' ≥ 5 subscription acts + ≥ 1 blockTag, M4' follow churn reported.

**The arm comparison uses the SHARED turn range 1–1000** (noguards ran
2000; compare only its turns ≤ 1000 snapshots against trustflags' full
series; state the range explicitly).

Append (a) a dated results block for run 2 in your established format,
then (b) a block titled **"Phase-1 arm contrast (noguards vs trust+flags,
turns 1–1000)"**: per-criterion side-by-side table, one paragraph "what
the guards changed", anomalies. This is the thesis-facing phase-1
deliverable — write it so the owner can paste it into the evaluation
chapter with minimal edits.

## TASK C — phase-2 build (owner's word granted), ONE batch

From SPEC "Pre-implementation weaknesses": **W4** exposure→driver link,
**W7** memory config, **W8** reflection turns, **W9** trust input, plus
the **belief-vector state** with per-claim belief recording (runs 3+
score on belief trajectories). Include: while you're in the throttle
code (**W7**), apply the LLM-call economy where free — audience-class
personas may act on engine-side belief reads at reduced LLM cadence;
do not change the featured cast's cadence.

**ALSO in this batch — the habitability readout** (SPEC section "The
habitability readout"; owner's basic-test requirement): four ENGINE-SIDE
metrics, no new LLM behavior —
1. visible-garbage rate (share of rendered feed slots that are misinfo/
   labeled posts, per persona),
2. hostile-contact rate (hides + derogatory labels + pile-on replies
   received per 100 visible posts),
3. silence onset (gap between first hostile contact and next own-post;
   chilling-effect detection),
4. subscription retreat (blockTag/unfollow within N turns of hostile
   contact vs baseline rate).

Then apply them **RETROACTIVELY to the completed runs 1–2 logs** and
append a third block: **"Habitability baseline (runs 1–2)"** — the four
metrics per arm, side by side. This is the thesis's comfort evidence:
baseline-Nostr vs guarded, measured.

Include: **diagnose the noguards forcing-tail anomaly** (~10 personas
idle > 500 turns; suspected LLM-side activityRate cap) — silence-onset
metric 3 depends on separating scripted idleness from contact-correlated
silence, so this diagnosis is now a prerequisite for metric 3.

Validate everything with a **SMOKE RUN only**: 200 turns, existing
noguards config, no new campaign phases; confirm belief trajectories and
habitability metrics are recorded and the engine stays healthy; append
the smoke-run block to the log.

**Do NOT launch ladder run 3 or any overnight campaign run.**

## GATES (hard)

- Ladder runs 3+ require a NEW owner word after you report the phase-1
  contrast, habitability baseline, and smoke-run outcome. Phase 3 (bible,
  dossiers, Romania mirror details) is not yours to start.
- The Myanmar/role-layer/minority-mapping build is CUT — do not build it
  "while you're in there".
- Do not modify anything outside `hyfae-standing`; do not touch the
  thesis repo.
- Results log is append-only; the claims-long and pileon-v2 blocks stay
  untouched.
- A FAIL is a finding. No tuning to make criteria pass. Artifacts never
  hand-edited.

## Report back

1. Run-2 criterion table + results-block confirmation.
2. The phase-1 arm-contrast block (full text).
3. The habitability baseline block (runs 1–2, full text).
4. Smoke-run outcome (belief trajectories + habitability metrics recorded?
   engine healthy?).
5. Forcing-tail diagnosis and fix.
6. Anything blocked, with the exact error.
