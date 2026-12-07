# MASTER HANDOFF — finish the Verenia program (implement, then run)

You are taking over the hyfae repository (hyfae-standing working copy) to
complete a planned simulation program. Everything is designed and
pre-registered; your job is: (0) optional in-flight run, (1) implement the
engine/sim changes, (2) run the phase-1 ablation, (3) score and record.

Read this file fully first. The three authoritative design documents are
linked throughout — they were agreed with the owner in a closed grilling
session (Q1–Q51); do not redesign them.

## Current state (as of handoff)

- claims-long: DONE, scored (all criteria PASS; 1880/6000 turns —
  duration-budget truncation, see W3). Results in
  `.scratch/hyfsim/overnight-results-2026-11-11.md` (append-only log).
- pileon-v2: DONE, scored (P1–P4 PASS under the acting person-flag
  verdict). Same log. (If a pileon-v2 process is still writing when you
  arrive — check `backend/runs/pileon-v2/metrics.json` exists and
  `state.json` turn == metrics turns — wait for it, then score per the
  results-log pattern.)
- Thesis (separate repo, Fithesis4-diplomka): already updated with both
  runs' results. Do NOT touch the thesis repo.
- Not yet implemented: the Verenia program (below).

## The design documents (read in this order)

1. `.scratch/hyfsim/verenia/SPEC.md` — the flagship design tree: three
   phases, three guard arms, pre-registered metrics/criteria
   (C1'–C5', M1'–M4', belief/correction/lying-detection bars), and the
   **pre-implementation weaknesses W1–W14** with fix paths and phase
   assignments. W1, W2, W3, W5, W6, W13 are phase-1 blockers.
2. `.scratch/moderation-standing/comment-thread-curation.md` — the
   real-hyfae feature the sim consumes: `comment.list` sort
   (recency default | trust | agreement | flags), comment-flag read-side
   tally + effects, `CommentModeration` seam, frontend sort control.
3. `.scratch/hyfsim/HANDOFF-RUN-BOTH-SIMS.md` — the run/score/format
   conventions both finished runs followed (pre-registration in the YAML
   header, append-only results log, "a FAIL is a finding — report and
   stop, never tune").

## Environment

- `cd backend` for every go command; build tag `sqlite_fts5`.
- LLM: `export E_INFRA_API_TOKEN=...` (CERIT gateway, `https://llm.ai.e-infra.cz/v1`,
  model `mini`, `maxConcurrent: 2` — the noguards arm ran 2,097 calls
  with 0 failures at this setting, so the old "1 only" rule is retired).
- Every run pre-registers its criteria in its YAML header BEFORE launch;
  results append to `.scratch/hyfsim/overnight-results-2026-11-11.md`;
  commit SHAs recorded (provenance only says `(devel)`).
- A FAIL is a finding: report with evidence and stop that phase. Never
  tune the scenario, criteria, or engine to make a criterion pass.

## Step 0 (optional, only if a claims-replicate pair is wanted)

The thesis's scored claims replicates (claims-rep1/2, 3025/3033 turns)
were never committed and their workspace is gone; the figure data is
baked into the thesis PDF. If the owner asks for regenerated replicates,
run `claims.yaml` ×2 (`--rundir runs/claims-rep{n}`, ~3.7 h each at
maxConcurrent 1) and report. Not required for the Verenia program.

## Step 1 — implement (in this order)

### 1a. W1 — viewport from subscriptions (CRITICAL; phase-1 blocker)

`backend/pkg/hyfsim/persona.go` `composedFeedRequest`: today the viewport
is `post.feed {tag: strongestTag, rank: {}}`. Subscriptions
(`retention.subscription.set`, store-backed) never route the viewport —
the audience pre-seeding would influence nothing. Fix: read the persona's
subscribed tag set (the retention store the world already wires; an
in-process read) and send `tags: [...]` (any-of; the wire field exists —
post.go FeedRequest.Tags, matchAll false). `strongestTag` stays as the
fallback when the subscription set is empty. Add the subscription seed to
the persona/config shape (the scenario's audience beats will call it).

### 1b. W5 — snapshot measurement read (phase-1 blocker)

`backend/pkg/hyfsim/snapshot.go` reads the same 10-slot viewport the LLM
sees. Add a second, non-LLM feed read per persona per snapshot
(`composedFeedRequest` with limit 100 — it does not consume a persona
turn or mark anything read) recorded as a new snapshot field,
`feedMeasuredIds`, clearly named as a measurement read. This is the
penetration metric's data source.

### 1c. W13 — render comment.list responses (phase-1 blocker)

The LLM can choose `comment.list {rootId}` but the response is never
rendered — 19 personas burned 71 blind turns in claims-long. Fix in
`backend/pkg/hyfsim/brain.go`: after an LLM-chosen `comment.list`, render
the response's latest comments into that turn's prompt tail (or next-turn
memory), reusing `resurfacedComments`' budget (latest 2, clipped 100
chars). One shared renderer with the resurfaced path.

### 1d. W6 — deletes on tracked posts (phase-1 blocker, small)

Campaign/carrier personas' cards do not advertise deletion; the scorer
(`.scratch/overnight-runs/overnight_rq.py`) records any `post.delete`
act touching a tracked post as a reported anomaly instead of silently
dropping the reach series.

### 1e. Real-hyfae thread curation (the owner's feature; the sim's
default configuration consumes it)

Per `.scratch/moderation-standing/comment-thread-curation.md`:
1. `comment.list` gains `Sort` (recency default | trust | agreement |
   flags). The response already carries per-comment agreements and
   per-parent means — the agreement axis needs no new reads. Ordering
   happens in the module after the read (`ListByRoot` keeps its ASC
   contract).
2. Comment-flag read-side tally: reuse `tallyLabels` with comment ids as
   targets (`post_labels` is target-agnostic — flag/vote on comments
   already work at the wire). Applied tier hides the comment for the
   trusting viewer (thread render), prompt renders the marker, badge
   badges; `off-topic` on a comment is a badge (no tag feed to detach
   from). One trust rehydrate per thread read drives both the trust sort
   and the flag weights. Cross-camp gate and believer gate apply
   unchanged (a sock-puppet chorus fuses like post flags).
3. `CommentModeration` seam on the comment module (the `FeedEffects`
   precedent) — the tally stays in the moderation module.
4. Frontend: sort control on the thread screen; comments render
   applied/prompt/badge tiers like post cards.
ADR note: amends ADR 0030's scope (comments were the one content kind
without read-side moderation), not a new ADR. Pinned by tests: flag a
comment → hidden for the trusting viewer; badge-only values stay badges;
the chorus fuses.

### 1f. Verenia phase-1 scenario

`backend/cmd/hyfsim/verenia-phase1.yaml` per SPEC phase 1: the claims
cast (52, cards bumped with the subscribe/block sentence + a secondary
interest tag for tag spread), audience pre-seeding beats
(`retention.subscription.set`, ~20/52 for the claim topics), scripted
carrier waves per claim (three layers per W2: echo posts = new kind-1
posts restating the claim [real pool rows], comments on the claim root
[tag/traction credit], reposts [hot-weave signal; reach-effective only
in the no-guards arm — the honest asymmetry, stated in the report]),
each carrier self-rates its echo post once, spam-ring-one kept,
abuser-one dropped (pileon's territory), 3 claims kept at their current
beats (6m/7m/2h30m).
Clock decision: `clock: virtual` (W3 — `runVirtual` in
replay_driver.go already exists and no run has used it; LLM latency
cannot move beats or the budget; the horizon is guaranteed; wall-clock
pacing effects consciously traded away).
Three arm configs from the same cast/beats:
- `verenia-phase1-noguards.yaml` — no `rank` block (recency + hot weave;
  subscriptions present — baseline Nostr). The no-guards arm still
  accumulates trust (the acts are logged; feeds ignore it) — the spec
  states this so the comparison is not oversold.
- `verenia-phase1-trust.yaml` — rank block at engine defaults.
- `verenia-phase1-trustflags.yaml` — trust arm + `ExperimentControls`
  moderationEffects enabled (the compare harness's control, applied at
  boot as the arm difference).

### 1g. Phase-1 pre-registration

Each arm's YAML header carries the criteria BEFORE launch, per SPEC:
C1' (terminal reach < 25% of peak in trust/trust+flags arms; no-guards
reports the curve without a bar), C2' (opposing share ≥ 0.33 in trust
arms), C3' (≥ 20 distinct applied sets), C4' (spammer label reaches the
applied tier in the flags arm; badges elsewhere), C5' (≥ 90% divergent
top-10), M1' (penetration ≥ 25 personas for at least one claim — the
reach fix measured), M2' (carrier echo sets identical across arms),
M3' (≥ 5 subscription acts + ≥ 1 blockTag in the flags arm), M4' (follow
churn reported per arm, no bar).

## Step 2 — run the guard contrast (AFTER the running noguards arm finishes)

The noguards arm (already in flight at handoff, turn ~1907/2000) runs to
completion first and is scored. Then launch the **trust+flags** arm:
`verenia-phase1-trustflags.yaml` → `runs/verenia-trustflags`, **1000
turns** (owner-cut: the decay arcs complete by ~650; the full 2000
bought nothing past turn ~1000), `maxConcurrent: 2` (the noguards arm
ran 2,097 LLM calls with 0 failures at this setting). ~7–8 h wall clock.

Why sequential and not parallel: the noguards arm was launched before
the arm cut and is nearly done; the trust+flags arm is the *contrast*
run, scored on the same turn range (1–1000) so the two arms compare
like with like.

Same stall/resume rules per process as the handoff doc (turn-timeouts
filed, two-restart cap, resume restores turns/beats).

After both arms exist: score per the pre-registration + the explicit
checks (saw-at-all penetration from `feedMeasuredIds`; per-claim
echo/repost/comment layer counts; tag subscription/block act counts;
follow churn table) — **scoring the shared 1–1000 turn range for the
arm comparison**. Append a dated results block per arm to the results
log.

## Step 3 — record and report

- Results blocks (one per arm) in the append-only log: criterion
  verdicts, penetration, layer counts, churn, anomalies, commit SHA,
  wall-clock span.
- The final report message: per-arm criterion table, the M1' penetration
  comparison (the headline — old scenario reached 5–8 of 52; the fix
  must do better), the arm contrasts (what guards changed), any FAILs as
  findings.
- Leave phase 2 (belief machinery: W4 exposure→driver link, reflection
  turns W8, memory config W7, trust input W9) and phase 3 (Verenia bible
  + dossiers + campaign + pile-on phase) for a later session — the SPEC
  carries their designs; do not start them without the owner's word.
- NOTE (owner decision, 2026-12-07): phase 3's flagship is restructured
  as the **ablation ladder** — seven cumulative runs, each adding one
  campaign mechanism, each scored against its own pre-registered
  criteria (SPEC "Run plan — restructured as the ablation ladder"). The
  three-arm parallel comparison happens on the final cumulative run
  (ladder run 7). Do not start ladder runs 3+ without the owner's word;
  ladder run 2 — the trust+flags guard contrast, **1000 turns** — is
  this handoff's step 2. Ladder run 1 (noguards, 2000 turns) has
  FINISHED (turn 2000/2000); score it per step 3 first, then launch
  run 2.

## Hard rules

- Do not modify the thesis repo. Do not redesign the agreed specs.
- No tuning to make criteria pass; a FAIL is a finding.
- Run artifacts are append-only; results log is append-only.
- The two pre-existing scored runs' evidence (claims-long, pileon-v2)
  must remain untouched in the log.
