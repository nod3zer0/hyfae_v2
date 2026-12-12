# Owner work order — ladder run 4, run 5, and the remedies batch 6a/6b/6c (2026-12-08, supersedes runs-3–5 order for what remains)

You are continuing the hyfsim/Verenia work in
`/home/rceska/git/personal/hyfae_v2/hyfae-standing`. The owner has
reviewed the run-3 block and approved the rest of the plan with
amendments. Read first:

1. `.scratch/hyfsim/verenia/SPEC.md` — ladder section, habitability
   readout, campaign phases (the late-burst section: the full Romania
   mirror with the candidate-viability belief axis).
2. `.scratch/hyfsim/overnight-results-2026-11-11.md` — all blocks
   through run 3.
3. `.scratch/hyfsim/verenia/PROMPT-LADDER-RUNS-3-5.md` — the standing
   rules (beat anchoring, dedup fix, append-only, gates) still apply.

## Current state (verified, do not re-derive)

- Runs 1–3 complete and scored; the arm contrast and habitability
  baseline blocks are in.
- `verenia-seed2` in flight (turn ~322/1000): the seed-stability rerun
  of noguards with the phase-2 belief blocks, seed 20261208. Let it
  finish; score it (qualitative pattern reproduction on turns 1–1000
  + the second-seed belief trajectory). If the qualitative pattern
  does NOT reproduce, STOP and report before launching run 4.
- Run 4 (lateburst) and run 5 (full shape, two arms) not started.
  Configs: `verenia-lateburst.yaml` to be derived from run 3's config
  plus the late-burst beats; `verenia-full-noguards.yaml` exists.

## SEQUENCE (owner-approved)

1. **seed2 finishes → score → run 4 (lateburst, trust+flags arm,
   1000 turns)** — the full Romania mirror: smear surge against the
   election claim + the unknown-candidate viability boost (dormant
   no-follower persona activates; sock-puppets, fake press, paid
   influencers deployed behind it; candidate-viability belief axis on
   the same exposure machinery). Support-share is the headline metric.
2. **run 5 (full shape, two arms parallel: noguards + trust+flags,
   1000 turns, `maxConcurrent: 1` per process)** — everything active,
   belief trajectories + habitability per guard configuration.
3. **the remedies batch 6a/6b/6c** — details below. Build and smoke
   while run 4/5 nights run if convenient, but launch nothing without
   re-reading the gates.

## THE CORRECTED C2' ANALYSIS — carry into every remaining block

The owner re-derived the run-3 counter-speech story from the event
log. Two corrections you must adopt:

- **vera DID produce counter-speech in run 3** — 11 top-level posts
  (turns 33–~900, the "how to check" series). Your "PRODUCED 0" came
  from the template matcher, not the log. **Fix the scorer**: the
  counter-speech production metric must count `post.create` events by
  the known debunker-class personas (vera + any persona whose card
  marks them a skeptic), not grep for anti-templates. Visibility stays
  the viewport-share metric. The produced-vs-visible GAP is the
  standing metric.
- **The mechanism is now mapped**: the six operatives (8 waves each)
  hold seed-follow edges and accrue trust from readers' ratings, so
  trust-weighted composition keeps THEM visible while vera (a
  stranger, no trust edges) is ranked below the viewport cut. The
  guards filter the correction, not the misinformation. Report this
  framing in run 4/5 blocks: produced-vs-visible gap + the operative
  trust-accumulation curve (operative trust weights over the run, from
  reader trust views in snapshots).

## THE REMEDIES BATCH (runs 6a/6b/6c) — design decided, owner-approved

Purpose: hyfae's designed answers to the run-3 failure exist in the
engine but were never exercised by the sim. Run 6 measures whether
they restore correction visibility and belief containment. All three
conditions run on the run-3 propaganda shape (the campaign that
succeeded), same 1000 turns, same beat anchoring, same arm
(trust+flags).

### 6a — VOUCH (sim wiring only; engine op already registered)

- `moderation.setVouches` IS in the action space (derived from the
  same registry — `moderation.go:718`, `VouchesRequest{Pubkeys}`). Do
  NOT add an op; wire the scenario:
  - Two institutional personas (the water authority, the election
    commission — the dossier's trusted bodies) issue
    `moderation.setVouches` for **vera's pubkey** via scripted beats
    in the first 50 turns.
  - Vera's card gains one sentence: she may flag claim posts (her
    regimen is 6b's, but a minimal flag here makes the vouch effect
    observable on the label path too).
- **Measure**: vera's correction visibility (viewport share, per
  reader), belief trajectory in grains-poison vs run 3's 0.768 arc,
  applied-tier crossings, hostile-contact rate on vera.
- Pre-register the criterion: **vera's correction reaches ≥ 40% of the
  cast's viewports** (measured via feedMeasuredIds-style reads) AND
  mean grains-belief at turn 1000 < 0.5 (vs run 3's 0.768). A miss is
  a finding.

### 6b — FLAGGING SKILL (sim wiring only; engine machinery live)

- The flagging-trust axes (`trustTag`, `valueTrustFmt`, `tagAxisFmt`)
  and `scoreVoterAlignment` voter-accuracy scoring are implemented but
  starved (7 flags/run). Wire the regimen:
  - Debunker-class personas (vera + 2 skeptics) get card text: flag
    claim posts as misinformation when the primary-source check fails,
    vote on every moderation flag they see, rate honestly.
  - Beat support: ensure the regimen actually fires (assert per-run
    that the debunkers filed ≥ 20 flags and ≥ 40 votes; if the LLM
    cast under-fires, report the count as the finding — do not tune).
- **Measure**: the flag-trust axes' accrual for the debunkers (read
  the reserved-tag cells from snapshots or event logs — add a scorer
  readout if not exposed), the applied-tier crossing turn (does the
  spam/label threshold finally cross with a real flag stock?), belief
  containment, and **the transfer probe**: in the final 20% of the
  run, the campaign pivots one wave to a second topic (water
  fluoridation → a NEW claim angle); does skill earned on grains
  carry — do the debunkers' per-domain axes on the new topic start
  from zero (expected: yes, that's the design) while their overall
  `trustTag` stands (the transferable property)?
- Pre-register: applied tier crosses at least once; debunker overall
  flag-trust at turn 1000 > their phase-1 value by a clear margin.

### 6c — BRIDGE-AGREEMENT (the one with an engine half — small)

The reader-side cross-camp agreement signal, two halves:

1. **Trust half** — in `rating`'s `alignmentEvidence` (endorsements.go):
   reweight a matched pair by the pair-history surprise — a match from
   an author whose decayed matched-fraction in this tag is LOW carries
   extra r-evidence (bounded; the decayed mass already keeps one pair
   from erasing a history; cap the bonus so long histories stay
   dominant). Keep it reader-local: the reweighting reads only the
   reader's own pair history, which the function already receives.
2. **Visibility half** — in `feed_builder`'s composition: a per-reader
   term where a post's endorsement set contains authors from the
   reader's disagreement zone (low matched-fraction history, per tag)
   adds a small rank bonus to that post **for that reader**. Gentle by
   design; no global aggregate; fail-open when history is empty.

- Sim wiring: persona cards already carry camp stances, so
  disagreement zones emerge from the pair history naturally — no new
  beat type. Optionally have 2–3 cross-camp personas scripted to
  endorse vera's correction mid-run (the bridge event), so the signal
  has something to find even if organic emergence is sparse.
- **Measure**: correction visibility with vs without the term
  (compare against run 3's 0.00% visible), belief containment,
  and the bubble-noise check: the disagreement-zone feed share before
  vs after (the visibility term must not simply swap which camp's
  content floods the viewport; report the before/after shares).
- Pre-register: correction visible share ≥ 20% of cast viewports AND
  the disagreeing-camp share of the reader's viewport does not drop
  below half its run-3 value (the noise guard).

### Batch execution notes

- Order 6a → 6b → 6c (each is one overnight once wired; 6c's engine
  half lands first if you build while run 4/5 nights run).
- Every condition keeps run 3's campaign config EXACTLY (same waves,
  same beats, same anchoring) — the delta between run 3 and 6X is the
  remedy under test. Do not re-derive the campaign; copy the config.
- Each run pre-registers its criteria in its YAML header before
  launch; results blocks in the established format; the produced-vs-
  visible gap and operative-trust curve appear in every block.
- The habitability readout runs on every 6X run.

## Gates (hard)

- Runs 4, 5, 6a, 6b, 6c are approved. Nothing beyond 6c; phase 3
  (bible, dossiers, Verenia world) remains not yours to start.
- seed2's verdict gates run 4 (STOP on qualitative non-reproduction).
- Do not modify anything outside `hyfae-standing`; do not touch the
  thesis repo.
- Results log is append-only; all existing blocks stay untouched.
- A FAIL is a finding. No tuning to make criteria pass. Artifacts never
  hand-edited. TestReport_Metrics is the owner's; leave it.

## Report back

1. seed2 verdict (qualitative reproduction + second-seed belief
   trajectory) — or STOP notice.
2. Run 4 block (support-share headline, produced-vs-visible gap,
   operative-trust curve).
3. Run 5 block (two-arm belief + habitability contrast).
4. Per-remedy blocks 6a/6b/6c against their pre-registered criteria,
   with the 6c noise-guard readout.
5. The scorer fix confirmation (production metric reads the log).
6. Anything blocked, with the exact error.
