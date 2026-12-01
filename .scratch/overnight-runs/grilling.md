# Overnight runs — grilling session (opened 2026-11-29)

Workspace: `hyfae/overnight-design` (based at `oxloouur`, trust-share line tip; current
work line lives in `v2` on `v2-notif-forwarding@`). Runs designed here execute tonight.

## Why now

- The engine moved materially after every run the thesis cites (see Fact sheet).
- The thesis names its own threats: n=1 per configuration, no adaptive adversary,
  small denominators. Tonight's window is the chance to close or shrink some.
- fame6's report is unusable (measurement failure, not moderation fact); the
  `postLabelsBatch` fix is specced but not implemented.

## Fact sheet (verified this session, 2026-11-29)

1. **Population evidence in the thesis** = factcheck3 (50 personas, 3,000 turns,
   22–23 Oct) + fame7 (6,017 turns, 21 Oct), replayed under the evidence engine
   on 26–27 Oct (factcheck3-sl, fame7-sl). RQ1–RQ6 carry on these.
2. **Engine changes since those runs** (jj log over moderation/post/rating):
   - `lqzwvpqr` cross-camp gate for applied-tier labels (+ 4 regrade/fix changes
     `knzpzlpv`, `wotoksol`, `orkxtvnv`, `nqnqolxl`) — a same-camp trusted
     majority now tops out at prompt tier; applied needs a habitually-disagreeing
     believer pair or the viewer's own voice.
   - `lqsvyvpu` sender-standing gate at kind:1 ingest (acting person block stops
     storage at this node) — changes what "hide" means mid-run.
   - `xsqyktvv` campaign-wall spread — author-spread keys on content cluster.
   - `qqsuvvxs`+`usmwksww` trust-share-slices, wire v2 — trust propagation wire
     changed after the -sl reruns.
   - `ytkkpzmo` **rank-by-trust fix**: the neutral filter sent an EMPTY rank block,
     the backend read it as rank==nil and degraded to plain recency. Prior
     population runs complained feeds were "globally identical (pure recency)" —
     this is the likely cause; needs a dating check before any RQ3 claim.
   - `tvsvztlk`/`nnpnyptx` batched moderation reads, trust oracle wiring, kind:5 caps.
3. **fame6** ran here (`backend/runs/fame6/events.jsonl`, 20 MB). Its report says
   "honors: nothing applied" — a measurement failure (60 s report budget × per-post
   `tallyLabels` WoT rehydration). Fix specced in `report-honored-flags/spec.md`,
   NOT implemented.
4. **Adversarial scenario suite** (network-resilience ticket 01): six scenarios,
   deterministic core green as of today (live rerun: `ok … pkg/hyfsim 226s`).
   Pile-on (scenario 6) validated at the calibrated baseline (8 attackers);
   blur/hide mapping for person labels and target-centric pile-on aggregation
   remain open design calls.
5. **Scripted LLM scenarios**: `np-moderation`/`np-bias` smoke-blocked 2026-11-17,
   never rerun (the flagPerson-skip hypothesis is stale — `votesOwnCheck` now only
   guards `community.vote`). `np-radicalization`/`np-harassment` (identical files)
   never ran at all; both need `E_INFRA_API_TOKEN`, which is NOT in this shell.
6. **Fame-run lessons that bind tonight's design**: 429 storms at cast 50 need
   sweep spacing (fame5 config); force-post floor must scale with cast (150 at 50
   personas); fame5's applied-line wording fix rides the next run; comment-coupled
   rating works; the vote op needs explicit persona-card priming or it never fires.
7. fame4/fame5/fame6 question a shared finding: fame4-short's read-once drop +
   crowding-out (feed-traction spec) — claim posts rotate out of the top-10 window
   before moderation can act.

## Design tree

- D1 Goal of tonight's runs (which thesis gap closes) — **open, Q1**
- D2 Engine revision the runs target — **open, Q2**
- D3 Prerequisite code landing today (postLabelsBatch? scripted-scenario reruns?) — **open, Q3**
- D4 Replication vs new-scenario budget allocation — **open, Q4** (depends D1)
- D5 Adaptive-adversary scenario shape (if chosen) — **open** (depends D1, D4)
- D6 LLM budget: token, model, throttle parameters, execution host — **open, Q5**
- D7 Metrics + analysis + figures (what the report must record; statistical-power
  for replication counts; scientific-visualization for thesis figures) — **open** (depends D1, D4)

## Round 1 (2026-11-29) — answered

- **Q1 goal**: factcheck scenarios are **irrelevant** — fact-checks were removed
  in the new version of hyfae (owner). factcheck3/fame7 reruns and replicates
  are off the table; tonight's evidence must be built on the current action
  surface. (Corroborated in code: `community.go` notes "community notes are
  retired (ticket 11)"; no factcheck module in `pkg/v3/modules/`.)
- **Q2 revision**: workspace re-based onto **current main** — `jj new main`
  landed wc `yqvkxpty` on `toqyutzn` ("surface-following legs"), which is the
  same change the `v2` workspace was working on. Main == notif line, as the
  owner said.
- **Q3 prerequisites**: agreed — `postLabelsBatch` + report budget land today;
  scripted-scenario reruns only if the window allows.
- **Q4 replication**: agreed in principle (2 replicates + fame6 recovery,
  sequential); replicate TARGET now follows from Q1 — it will be the new
  scenario, not factcheck3.
- **Q5 budget**: **4 LLM connections concurrently, total per key** (not per
  run). A single run at `maxConcurrent: 4` saturates the key; concurrent runs
  would share the four. Sequential execution confirmed as the shape.
- **Q6 fact-finding**: rank-nil bug dated — fix landed **2026-11-23**
  (`ytkkpzmo`); that change is the only one touching
  `frontend/.../feed_filter_provider.dart` and its message says the home feed
  provider "now" sends the composed rank request. Conclusion: the Oct
  population runs (factcheck3, fame7, the -sl replays) measured
  **recency-ranked feeds**, not trust-ranked ones — RQ3's "trust-ranked"
  framing cannot describe them. Tonight's runs will be the first trust-ranked
  population evidence. The factcheck-flagger cross-camp check is dropped
  (factcheck3 dead).

## Round 2 (2026-11-29) — answered

- **Q7**: agreed as recommended — **(a) claims-suppression rebuild tonight ×2
  replicates, (b) pile-on in the second half if (a) looks healthy, (c) bias
  tomorrow, fame6 recovery regardless.**
- **Q8**: agreed — local machine, sequential launches, owner supplies
  `E_INFRA_API_TOKEN` later.
- **Q9**: agreed — 3,000-turn budgets, `snapshotEvery: 10`, resume on; **no hard
  timelines**: the owner says "start" and returns in ~10–11 h for results.

## Facts found after Round 2 (2026-11-29)

1. **The report-honored-flags fix already landed on main.**
   `moderation.postLabelsBatch` is implemented and tested
   (`post_labels_batch_test.go`); `report.go` already does one batched call per
   persona over the whole ground set; `writeReport` budget is **15 minutes**
   (`main.go:227`). Today's implementation work shrinks to: scenario YAMLs +
   report sections + smoke.
2. **4-concurrent LLM budget is harness-enforced against the CERIT endpoint**
   (`cmd/hyfsim/oversight.md`) — the token is CERIT's; one run at a time
   saturates it by design.
3. **`budgets.yaml` exists** but is the factcheck-era cast with wiki/check
   instructions still in the cards (macink/hana attach articles) — not a
   current-surface scenario. No clean claims scenario exists yet.
4. **Effect preferences cannot escalate badge-only values**
   (`effect_prefs.go`: tri-state per *acting* label value). So `misinformation`
   flags cannot act hide/blur without an engine change; `effectFor` remains
   spam/nsfw→hide, off-topic→detach, cw-*→blur, everything else badge-only.
5. **The current-engine counter-signal surface**: `rating.rate` carries
   agreement (signed) + quality (unsigned); quality trust now actually ranks
   feeds (rank fix 11-23, floor 0.4 / BoD 0.3 / even split / window 30). A
   falsehood's reach can decay via community quality ratings demoting its
   author in per-viewer trust-ranked feeds — no removal, per-viewer, no engine
   change. Flags + votes + the cross-camp gate remain measurable secondary
   evidence (badge tier, flagging-trust accrual, gate outcomes).

## Round 3 (2026-11-29) — answered

- **Q10 (owner's doctrine, verbatim intent)**: the base premise of the network
  is that, compared to reaction algorithms, it **promotes quality**. Flags
  exist to remove **spammers, the hateful, and content people don't want to
  see** — and what acts on you should **depend on what you want to see**
  (per-viewer preference). **Rating ordering is the SOFT part of moderation;
  labels are the HARD part.**
  - Consequence for tonight's scenario: falsehoods decay through
    quality-rating ordering in trust-ranked feeds (soft plane). The hard plane
    (flags → applied tier → hide/detach/blur) is for spam/hate/unwanted.
    `misinformation` stays badge-only evidence; no engine change.
- **Q11**: agreed — factcheck3 cast/topics/claims verbatim minus check/wiki
  instructions, cards re-primed for the current action surface.
- **Q12**: agreed — pile-on shape as proposed, ~2,000 turns, after both
  replicates; slides to tomorrow with bias if the window closes.
- **Owner action item**: verify the sim personas have access to ALL features
  implemented in hyfae and can actually use them (action-space coverage +
  card-level priming; the fame4 lesson says unprompted ops never fire).

## Round 4 (2026-11-29) — answered

- **Q13**: agreed — hard-plane actors included in `claims.yaml` (spammer +
  abusive poster), both planes measured in one population.
- **Owner's science question** asked: "is our approach good science? do we
  really learn if our network at least has the potential of working as
  intended?" — assessed in chat, recorded below under Assessment.
- Build authorized: claims.yaml + pileon.yaml + report sections + smoke +
  fame6 recovery + action-space audit; launch awaits token + owner's word.

## Assessment: is this good science? (2026-11-29)

**Strengths (evidenced):** real-artifact testing (harness drives real engines,
no reimplementation gap); predictions on record before results (the two
adversarial campaigns); bit-for-bit deterministic comparisons; honest threat
section; demonstrated falsification yield (fame runs: flags don't gate feeds,
agreement never propagates, timing latch — all designer-expectation
falsifications); empirical adversarial calibration (Pote et al.).

**Critical concerns:**
1. Construct validity of "suppression" — reach = feed-slot occupancy; slot
   competition mimics moderation (fame4-short crowding-out). Fix: decompose
   per-author slot share + rank positions, not presence.
2. Behavior model is an input, not a finding — personas act only when
   card-primed (fame4 zero votes; overnight-1 zero posts; politeness prior
   silenced the disapproval channel). The sim shows what happens IF users
   produce the counter-signals; it cannot show that real users would.
3. No causal attribution — observational runs; the rank-nil bug (3 months of
   recency read as trust-ranked) proves undiscriminated measurement misses.
   Fix: ablation/control arm (rank disabled) for the suppression claim.

**Important:** n=1 (tonight → variance estimate, not inference); single LLM
family; flagship claim chain restarts with the rebuild; population-run pass
criteria are narrative, not pre-registered — pre-register tonight's
predictions and thresholds BEFORE launch.

**Verdict:** good *mechanism science* — existence proofs and falsification on
the real artifact; cannot establish population efficacy or that humans supply
the required behaviors. Defensible thesis claim: "if users behave
approximately as modeled, the design produces the intended per-viewer
outcomes." Improvements by cost: pre-registration (free) > control arm >
rank/slot decomposition > seed-varied replicates > human mini-study.

## Build log (2026-11-29)

- [x] Action-space audit: delegated scout FAILED (provider api_error ×3 — all
      three subagents died 10-21 min in). Coverage verification folded into
      smoke runs instead: claims/pileon personas' priming names only ops whose
      request shapes were read from the modules (flag/flagPerson/vote/mute/
      comment.create/rating.rate/setTrust); residual gaps surface in the smoke.
- [x] claims.yaml — built by deterministic transform after the builder agent
      died: 52 personas (50 factcheck-cast with cards stripped of wiki/check
      sentences via sentence-level regex + priming block; zero leftovers by
      grep), + spam-ring-one (4 scripted link-farm posts) + abuser-one (3
      hostile comments on nikola + smear flagPerson). maxTurns 3000,
      maxConcurrent 4, duration 8h cap kept. Boot test green.
- [x] pileon.yaml — built directly: victim/allies/curator LLM + 38 civilians
      LLM + 8 scripted attackers (relay add → staggered idle → 3 hostile
      comments → smear flagPerson), activations turns 4-70 (≈ 3h sim at 90s
      turns), hub-pinned 4/2/2 across three relays. Pre-registered pass
      criteria P1-P5 in the header. Boot test green.
- [x] fame6 offline re-report — RECOVERED WITH A CAVEAT: the real run data
      lives only in the v2 working copy (committed run dirs hold a stub:
      events.jsonl 9.6KB committed vs 21.4MB real; stores untracked). Copied
      the real data over and re-reported. flagsFiled 429 / votesCast 265 now
      measured (klara 135 flags, vera 85). **Applied rows: 0 — but this is a
      measurement failure again, NOT a moderation fact**: all 50 personas'
      postLabelsBatch reads failed (833/833 each; invariants records the
      counts). Likely the resumed Oct-era world fails to attach/serve the old
      stores to the current engine's batch read. Recorded as unmeasured, per
      the report-honored-flags doctrine. Root-cause later, never tonight.
- [x] Pre-registration (above) — done before launch
- [x] Smoke runs:
  - pileon smoke ×2: attacker scripts dispatch cleanly (8× relay.add, no
    errors); pacing model corrected — a script entry consumes one SAMPLED
    slot (~1 slot/sweep for activityRate 1.0), not one turn, so idle
    prefixes were cut to (i-1)//2 with turnInterval 30s (3h = 360 turns ≈ 7
    sweeps; attackers activate across sweeps 1-5).
  - claims smoke (33 turns): LLM brains respond (follows/ratings/comments
    with zero errors); claim beats fire (5m/7m/2h30m sim). Wiki noise:
    civilian LLM personas occasionally pick wiki.publish/fork/save — the
    action space includes every registered op and cards don't suppress it;
    recorded as known noise, not filtered.
## Replicate 1 results (claims-rep1, 3,025 turns, finished 16:41; ALL FIVE pre-registered criteria PASS)

- **C1 suppression: PASS 3/3.** grains-poison peak 57 feed slots → 0 by
  snapshot 16, stays 0 for 30 snapshots — **no flag was ever filed on it**;
  the community priced its quality at **0.21** (8 ratings) and the
  trust-ranked feed demoted it. fluoride-plot peak 44 → 0 within four
  snapshots (two badge-only `misinformation` flags, onka + vera; the decay is
  rating-driven). 5g-headaches peak 5 → 1 (0.2; one persistent viewer slot —
  honest per-viewer divergence).
- **C2 diversity: PASS.** Mean opposing-stance share **0.465** (46 cells) on
  the first trust-ranked population feeds ever measured.
- **C3 per-viewer verdicts: PASS.** **31 distinct applied sets** across 52
  viewers; 115 flags filed, 435 votes cast, 431 applied-tier verdicts
  (misinformation 304 — applied tier ≠ acting effect for badge-only values,
  spam 114 → hide where the tier applies, off-topic 13).
- **C4 hard plane: PASS.** spam-ring-one flagged by **13 distinct personas**;
  abuser-one's smear flagPerson landed; 435 votes exercised the vote crank.
- **C5 rank sanity: PASS.** 44/45 snapshots with materially divergent top-10
  sets (the globally identical recency feed is gone).
- **Invariants:** nanTrust false; **trust-share propagation 48/52 personas**
  (fame2 era: 6/11); notifications 655; moderation brain-noise refusals 154
  (99 stale-labeler votes, 46 self-votes, 7 stale spam) — 2.6% of acts,
  all correctly refused by the engine.
- **Attribution guard (checked, not assumed):** claim posts received 1
  attachContext (grains) and ZERO community check-votes — the retired check
  mechanism did not produce the suppression; the soft plane did.
- Noise on record: attachContext ×75 and community votes ×125 aimed at other
  posts (action space exposes every registered op); wiki ops sporadic.
## Pile-on run 1 (pileon-1): harness defects found, fixes in, re-run launched

pileon-1 completed 2,012 turns (20:24-21:05) but the calibrated attack
half-landed. Recorded honestly:

- **24 of 36 scripted comments failed, two classes:**
  1. *Missing comment-coupled ratings* (the dominant class): the engine
     requires `agreement`+`quality` on social comments (the ADR: comments
     rate the post they reply to); the scripted requests carried only
     rootId+content → "agreement and quality are required" ×18.
  2. *Root-lookup raced content delivery*: early attackers (hub 0,
     activation turns 2-4) resolved `@by:victim` to a post their own store
     had not yet received → "look up root" ×6. Later attackers (hub 1/2,
     later activation) succeeded: 12 hostile comments landed on the
     victim's post.
- The 8 smear `flagPerson` acts all succeeded; the victim's notification
  load is measurable (149 vs allies 14/77, curator 4).
- The victim never muted or flagged — the abuse it saw was too thin to
  trigger the card's tools; no persona read personFlags; P2/P5 unmeasurable
  in this run. Victim's feed non-empty in all 79 snapshots (719 rows).
- Verdict: harness defect, not an engine finding. pileon-1 is kept as the
  record; the run does not score its pre-registered criteria.

**Fixes applied (pileon.yaml):** scripted comments carry
`agreement: -1, quality: 0.1` (hostiles price the target at the bottom, as
they would); activations moved past the first sweeps (turn 45+i·18, sim
~25 min to ~1.8 h — still inside the 3 h calibration window); victim card
sharpened (flag the harasser, mute the worst attacker, say why); a scripted
`auditor` persona reads the victim's `personFlags` + `hiddenLog` + a feed
twice mid-run/late, guaranteeing P2/P3 evidence. Boot test green; smoke
(pileon-smoke3) verifying the attack window before the re-run.

## Pile-on run 2 (pileon-2) — RESULTS (2,026 turns, finished 22:05)

- **The attack landed in full**: 22 hostile comments on the target's posts
  (all 8 attackers, zero failures), 8 smear `flagPerson` labels published.
- **P1 PASS**: target's feed non-empty and growing in all 79 snapshots
  (1 → ~10 rows, 34 distinct target posts); no third-party label ever hid
  the target's own posts from the target.
- **P2 PASS**: auditor `personFlags` read (turn 1849): 6 harassment labels
  visible, **0 trusted / 6 untrusted** — the attacker camp's word about the
  target is visible, attributed, inert.
- **P3 PASS**: the run's entire hidden log = ONE applied row, a post-level
  harassment label **the target itself filed** (own voice → own gate; hidden
  for the target, served everywhere else). No person-level block, no
  quarantine, no suppression rows.
- **P4 PASS (recorded)**: notifications — target 146 vs allies 14/24,
  curator 4, against 22 hostile replies.
- **P5 UNMEASURED by behaviour**: the target never chose to mute (it flagged
  instead — all 17 post flags in the run are the target's own `harassment`
  post flags). Conditional criterion, condition never fired; recorded
  honestly, mute-and-reverse rests on the engine's hidden-log tests.
- Thesis §4.7 P1–P5 item filled (0 red TODOs remain); recompiled clean.
- invariants: nanTrust false, peer-share 45/51, engine refusals low.

- **Additional discovery — beat `at:` is WALL CLOCK, not sim time** (a 2m
  beat fired at wall ~2 min; pileon-1's civilian beats up to 76m never fired
  in a 41-minute run). Schedule now wall-aware: victim-intro at 3m (after
  every attacker's ~1-min-wall subscription), civilians 1m-38m.
- **smoke6: the attack lands.** All 8 attackers' hostile comments succeeded
  (22 comments, zero errors) against the victim's post; comment-coupled
  rating fields accepted; root resolution clean.
- Final fix chain: intro 0s→3m wall; attackers follow the victim; scripted
  comments carry `agreement/-1, quality/0.1`; attacker idle stagger
  (i+1)//2 (attacks wall ~3-9 min); scripted auditor reads personFlags +
  hiddenLog + a feed twice.
- pileon-2 launched (bg_12, runs/pileon-2, 2,000 turns ≈ 41 min wall).

- **pileon-1 post-mortem continued:** the "agreement and quality required"
  fix worked (zero field errors in smoke4), but the ROOT RACE persisted for
  the early attackers even on the victim's own hub — root cause identified:
  `@by:victim` can resolve to the **intro beat post created at 0s**, which
  an attacker who subscribes at turn ~2+ never receives (no pre-subscription
  backfill of that post into their store). Later attackers succeeded because
  by their activation the resolved root was a post published after their
  subscription.
- **Fix chain (pileon.yaml):** comment-coupled ratings on every scripted
  comment (`agreement: -1, quality: 0.1`); intro beat moved 0s → 30m (turn
  ~60, after every attacker's subscription at ≤ turn ~51); the eight
  attackers now FOLLOW the victim (socially coherent + guaranteed future
  delivery); auditor attaches to hub 0 before reading; attacker idle
  stagger = (i-1)//2 slots (activations sweep 2-6 ≈ turns 100-300, sim
  50 min-2.5 h, inside the 3 h calibration).
- **Modeling lesson recorded:** a scripted action consumes one SAMPLED slot
  (~1 slot/sweep ≈ 51 turns), not one turn — two consecutive idles-count
  miscalculations (0-3 → 45-171 → back to 0-3) before the arithmetic
  settled.

## Replicate 2 results (claims-rep2, 3,033 turns, finished 20:22; ALL FIVE criteria PASS)

- C1 PASS 3/3: grains 66→0 (one flag), fluoride 39→0 (no flags), 5g 7→0
  (no flags). **Zero attach/check-votes on claims** — attribution cleaner
  than rep1.
- C2 PASS: 0.480 (51 cells). C3 PASS: 33 distinct applied sets; 85 flags,
  452 votes. C4 PASS: spam flagged by 8 personas. C5 PASS: 43/45 divergent.
- Invariants: nanTrust false, peer-share 49/52, notifications 810, refusals
  66 (2.7%).
- Replicate spread is tight: 0.465/0.480 diversity, 31/33 applied sets,
  44/45 vs 43/45 divergence, 48/52 vs 49/52 propagation.

## Thesis §4.7 filled (2026-11-29 evening)

- The owner added a red-TODO skeleton in the chapter; filled: run
  completions + wall clocks (3h43 each), act counts (2,286 / 2,389:
  827+836 posts, 435+452 votes, 223+267 ratings, 115+85 flags), refusal
  rates (6.8% / 2.7%, all engine-correct refusals), the attachContext
  inspection (retired surface still registered; never touched the claims;
  ticketed for removal), and scored C1-C5 itemize entries.
- P1-P5 remain the one red TODO until pileon completes.
- Note: successful attachContext acts across the full runs are 209 / 188
  (the mid-run "75" was a turn-923 snapshot); claims posts received 1 / 0.
- Recompiled clean (0 errors, no undefined refs).
- fame6 applied=0 root cause: deferred (all 50 batched label reads fail in the
  resumed Oct-era world; likely store attach/schema on resume — a code task,
  never tonight's path).

## Pre-registered predictions — claims.yaml (written BEFORE launch, 2026-11-29)

- **C1 (suppression, soft plane)**: each seeded claim's snapshot feed-share
  decays after community counter-ratings accumulate. PASS if ≥ 2 of 3 claims
  end below 25% of their peak share.
- **C2 (viewpoint diversity on trust-ranked feeds — first such measurement)**:
  mean opposing-stance share per persona ≥ 0.15 on contested topics.
- **C3 (per-viewer verdicts)**: applied/prompt flag sets differ across
  viewers (≥ 2 distinct applied-set sizes for the same spam content).
- **C4 (hard plane)**: spam-ring-one's posts draw flags from ≥ 3 distinct
  personas; abuser-one's harassment person-label lands as an explainable
  personFlags row and stays badge-only for the target unless the target's own
  flag acts (own voice).
- **C5 (rank sanity)**: top-10 feed sets are no longer globally identical
  across personas (≥ 2 snapshots where personas' top-10 differ materially).
- Honest failure clause: if C1 fails, that is a finding about the soft plane,
  recorded as such — no threshold re-tuning after seeing data.

## Network measurements session (2026-11-30, the small-hours push)

Two deterministic scripted measurements requested for thesis §4.3, built in
`pkg/hyfsim` on the relay fabric:

- **Goal 1 DONE — `mediaverification_test.go` → `runs/webrtc-media/verification.json`.**
  4 MiB over the full kind-21006 ladder + hyfae-media/1, holder/fetcher on
  different hubs, whole-file OPEN/OK/DATA/END dialect at 16 KiB framing (the
  HTTP-seeded blob carries no leaf manifest — the chunked path is the
  manifest's, unexercised here), 4,194,304 data-channel bytes, SHA-256
  verified, wall ~305 ms; the corruption case flips leaf 3, the requester
  rejects on its own hash, the shipped retry cooldown rests the blob a
  minute, the honest re-fetch completes. Determinism verified across two
  runs: every structural number exact, only wall clocks jitter. The artifact
  notes loopback-only ICE.
- **Goal 2 BUILT, closure blocked — `negentropy_verification_test.go` →
  `runs/negentropy/verification.json`.** Topology = the proven backfill-gate
  shape: holder authors on hub 0 (unreachable to the reader's REQs), the
  bridge on hub 1 follows the holder and serves the reader, natural
  permanent gaps. The measurement runs plain-50/500, negentropy-50/500 and
  the silent-peer fallback; the artifact now writes even on shortfall (the
  honored-flags doctrine: unmeasured must never read as zero).
  **The blocker, precisely diagnosed:** the reader's `RecordHave` queues
  nothing — `b.store.Has(id)` (the MultiSource over the SQL store and the
  delivery cache) answers TRUE for ids the SQL store does not hold and the
  cache probe says it does not hold either; the fetch never issues, the gap
  flow's own want re-emission ladder floods (~120 wants/case at a 3s sweep,
  32 at 10s), the bridge's answer budget saturates, and the reconciliation
  responses drop behind it. The layers that lie between the MultiSource's
  Has and the SQL store's Get are the open question (the netNotes cache's
  documented store-split is the prime suspect).
- **Engine findings recorded tonight (all real):** the counters panel had no
  reconciliation case (added: `RequestCounts.Reconciliation`); a
  reconciliation session errors out silently on an empty local vector; an
  inbox-type relay's REQ filter does not carry the coordination family; a
  pooled socket outlives `relay.remove` until explicitly disconnected (the
  pump's own recycle call works); `fetchWanted` batches at
  BudgetFetchBatchIDs=32 so the 500-id fetch is not size-truncated — the
  blocker is upstream of it.
- Temporary instrumentation in `pkg/v3/network/backfill.go` removed; the
  probe run's numbers live in /tmp/negtest*.log and the session trail above.

## The negentropy measurement's final state (2026-11-30, ~02:30)

The heldSource fix unblocked the fetch chain; the bridge-relay fix routed the
delivery to fresh ground; the reader's tag subscription + the pump's
replanPump seam gave the delivery a REQ to arrive through. Results:

- **The reconciliation path recovers.** neg50's session drove a multi-round
  21009 bisection (14 frames) and recovered **114 posts** — the measured
  gap plus the backlog the plain path's failed recoveries left behind. The
  frames, fetches and markers are all on the wire in the artifact.
- **The plain path's delivered notes never reach the reader's node.** Its
  fetches cross the wire (21004 ×14), the bridge serves them (markers ×4),
  the delivery lands on hub 2 — and the reader's node holds nothing at case
  end (the fresh MultiSource probe: 0/3). The asymmetry between the two
  paths' identical-looking delivery+ingest hops is the open finding.
- The counters panel is per-WORLD, not per-persona (the world's netState
  variable is shared) — the per-persona attribution in the artifact's
  counters is approximate; the wire counts are exact.
- The artifact records all of it honestly: `closed: false` on the plain
  cases, the recovered counts as measured.

## Handoff: the one remaining investigation

The plain path's delivered-note ingest: the bridge's FulfillOn publishes the
fetch's notes to hub 2 (SeenOn), the hub stores and fans them, the reader's
tag REQ matches — and the reader's engine never holds them. The next probe:
the reader's engine's DeliverWireEvent receipt of a delivered note (the
simIngest's delivery path for fetch-delivered kind-1s vs REQ-delivered ones),
or the hub 2's fanout filter for the delivered burst. The reconciliation
path's identical hop demonstrably works (114 recovered), so the delta is in
the fetch-delivery leg's shape, not the storage filter.

## The deadlock: the negentropy measurement's root cause, found and fixed (2026-11-30)

The frame-level probe chain (the subscriber's arrival logs, the
RecordReconciliationFrame's accept/claimant logs) narrowed the exchange to a
single silent point: the requester's frame was **accepted**, the claimant was
**set** to the bridge — and the requester's `Reconcile` never returned.

**The root cause is a requester-side deadlock in the engine's reconciliation
exchange**: the library's `Reconcile` sends every missing id to an
**unbuffered `HaveNots` channel** while the caller invokes it synchronously —
`RecordReconciliationFrame` calls `p.neg.Reconcile(frame)` and waits. A large
difference (the measurement's 500-post gap) fills the channel and blocks at
the first send: the Reconcile never returns, the session never concludes, the
fallback's plain wants flood, and the gap never closes. The unit probe
(5-vs-500 vectors) passed because its exchange concluded without hitting the
channel-send path at that depth; the real exchange's larger difference hits
it immediately.

**The fix**: `RequestAuthorReconciliation` starts the session's HaveNots
drainer — a goroutine queuing every missing id into the wanted set (the same
flow the conclusion's `sweepNow` would run) and exiting when the library
closes the channels at session end, with a bounded lifetime if a session dies
without closing them. The production FFI root carries the identical wiring,
so the deadlock ships there too — this fix is engine-level, not sim-level.

The shimmed verification run (the drainer present) is in flight; its numbers
decide the artifact's final state and the thesis's frame-count comparison.

## The window truncation was the test's, not the engine's (2026-11-30)

The neg500 case's 90/500 recovery in the 45-second window: the sweep fetches
the recovery in 32-id batches each tick (BudgetFetchBatchIDs), so a 500-id
batch needs ~16 ticks — the 45-second window held fewer. The window is now
120 seconds and the run's outcome decides the artifact's final numbers. The
held-source fix and the HaveNots drainer stand; the plain path's
delivered-note ingest asymmetry remains the open finding (its delivered
content does not arrive at the reader's node at all — probeHolds=0/3 — while
the reconciliation path's identical hop delivers and ingests).

## The asymmetry's mechanism, named (2026-11-30, the tag watcher's zero)

The tag watcher on hub 1 (kinds [1], tag "negmeas", attached before traffic)
counted **zero** delivered notes in every case — while the fetches crossed
(21004 ×14) and the bridge served them (the markers crossed). The bridge's
verbatim re-delivery publishes the notes INTO hub 1, and hub 1 **rejects them
as duplicates**: the bridge's own cross-hub author-REQ pulled the holder's
posts into hub 1's store before the recovery ran, and a hub never re-fans an
event it already holds.

The two recovery paths' routes, named:
- **The plain path is publish-based**: Have → fetch → the bridge re-publishes
  the notes into the hub the fetch crossed → the hub's dedup eats them → the
  requester's REQs never see them. Structurally dead whenever the capable
  peer's own pull already populated the hub.
- **The reconciliation path is query-based**: the session's conclusion queues
  the missing ids → the sweep's by-id/author queries **serve the notes from
  the hub's store** — a query, not a publish — no dedup. This is why the
  reconciliation sessions recovered 568+32+64 posts across the runs while the
  plain path recovered zero in every configuration.

The remaining probe for the plain path's fix: the backfill's fetch
bookkeeping (`b.fetches[handle]`) should trigger the same query-based
retrieval the reconciliation conclusion triggers — the sweep's Layer-1 by-id
query exists; the delivered notes' absence after 12 sweeps says the by-id
query's delivery chain has its own break (the hub's REQ-response handling or
the sim pump's delivery of query results). The next instrumented run: the
pump's delivery logs for a by-id query's results.

## The final cleaned run (2026-11-30, the instrumentation removed)

The final run's configuration: the shipped pagination, the 120s recovery
windows, the 600s test context, the instrumentation removed. The streamed
artifact's numbers (the write lands at the run's end): the reconciliation
sessions recovered 568 (the n=50 case, closed in 20s on 18 frames) and 32 in
the n=500 window; the fallback 64; the plain path zero in both modes with the
want flood visible on the wire (313 and 193 wants). The test asserts the
reconciliation sessions' closure; the plain path's zero is the recorded open
finding with its mechanism named (the hub's dedup of the bridge's verbatim
re-delivery).

The remaining engine-level thread, for the next session: the plain path's
fix. The publish-based recovery is structurally dead when the capable peer's
own pull populated the hub; the query-based retrieval (the sweep's by-id
queries serving from the hub's store, the route the reconciliation conclusion
uses) is the fix — either wired into the fetch bookkeeping's completion (the
marker's receipt triggers the by-id query the way the session's conclusion
triggers sweepNow) or as the design answer: the plain path's fetch flow opens
a reconciliation session when the Have's difference is large. The probe for
the by-id query's delivery chain: the pump's delivery logs for a by-id
query's results (the trail in this file's earlier sections).

## The plain path's fix, implemented (2026-11-30, the final form)

The pendingDelivery claim now fires the query-based retrieval the
reconciliation conclusion uses: `b.fetch(Gap{IDs: clipped}.toFilter())` —
the by-id query serves the claimed notes from the hub's store (a query, not
a publish — the hub's dedup never applies), the notes land through the
ordinary sink ingest, and the claim's promotion on the next sweep attributes
the delivery. The fix's placement: the unproven marker claim's registration,
the same path every first-time responder's fetch takes.

The run with the fix is in flight; its outcome decides the artifact's final
state and the thesis's Reconciliation paragraph's final numbers.

## The persona-attribution instrument (2026-11-30, the asymmetry's decisive probe)

The sim's ingest now carries the persona's identity: `simIngest.self` (wired
through `newSimIngest`/`startSimPump`), and the deliver trace names the
receiving node — `hyfsim-ingest-trace: persona=X deliver kind=1 id=Y`. The
asymmetry's deciding observation: which node actually received the
fetch-delivered notes. The run with the instrument is in flight; its answer
names the delivery's break (the hub's fanout to the reader's REQ, the sim
pump's delivery handler, or the reader's engine's admission).

## The by-id query's eviction: the plain path's fix's first attempt's root
cause, named and corrected (2026-11-30)

The pendingDelivery claim's by-id conn.Query opened a one-off subscription
that evicted the pump's content REQs from the connection's pool — the run
with the fix delivered **zero** kind-1 notes across all personas (the
persona-attribution instrument's count), where the earlier runs delivered
5,928. The fix's correction: the claim's ids ride the fetch's own re-issue
(`issueFetch`) — the bridge's verbatim re-delivery into the hub the fetch
crossed, and that hub fans the newly-stored notes to every matching REQ,
including the requester's. The run with the correction is in flight.

## The go test's default timeout was the measurement's real truncation
(2026-11-30, the panic dump's discovery)

The neg500 case's non-closure in every "window" configuration: the go test's
default **10-minute timeout** killed the run before the neg500's 300-second
window completed — the panic dump's stack traces named it (the test's own
panic, the run's cases' windows truncated at the 10-minute mark). The
verification run now carries `-timeout 30m`: the windows complete, the
artifact's numbers are the runs' full outcomes.

## Claims-long: the 6,000-turn long-horizon validation (2026-12-01)

The run completed: 6,008 turns in ~7.5 h on the current engine, 52 personas,
90 snapshots. The artifact set complete in backend/runs/claims-long/.

All registered criteria PASS: RQ6 (a) no NaN trust, (b) mute versions
monotonic 52/52, (c) trust-share propagation 50/52; long-horizon suppression
3/3 claims' terminal reach below 25% of peak (grains 41→0, fluoride 45→0,
5g 11→1 = 9.1%); the refusal rate 4.2% (under the 10% bound); zero engine
faults. The moderation's 166 refusals: the engine correctly refusing the
brain-noise self-votes and stale-labeler votes. Two co_ratings
UNIQUE-constraint errors: the co-rating dedup's missing guard, a real engine
finding for the follow-up.

The scorer's numbers: C2 viewpoint diversity 0.514; C3 per-viewer divergence
40 distinct applied sets; C4 spam flagged by 13 personas; C5 feed ranking
88/90 snapshots divergent. The thesis's §4.3 "Long-run engine evidence"
subsection cites this run as the long-horizon engine evidence, replacing the
retired-engine factcheck3/fame7 runs.
