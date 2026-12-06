# Verenia — the flagship influence-operation scenario (design tree, pre-registration)

Status: design agreed with the owner (grilling rounds Q1–Q51 closed 2026-12-06).
Three-phase build; each phase independently runnable and thesis-usable.
This document is the single authoritative spec. Nothing here tunes the
engine; every criterion below is registered BEFORE the run that scores it.

## Why this scenario exists

The current claims scenario under-demonstrates the thesis's central claim:
claims reached only 5–8 of 52 viewers (organic placement, zero reposts,
tag-clustered viewports), so "suppression" has almost nothing to suppress.
Chapter 1 names five real campaign classes (IRA troll farms, Romania late
burst, Ukraine-war sustained propaganda, Myanmar minority hate,
Cambridge-Analytica micro-targeting) plus engagement-amplified divisiveness.
The redesign models each: the social campaigns as attack phases, the
platform-mechanism ones as negative-result probes. The ablation (three
guard arms) runs inside it.

## The three phases

### Phase 1 — claims rework (runnable now, real-world claims kept)

File: `verenia-phase1.yaml` (new file; `claims.yaml` stays untouched for
provenance). Changes vs claims.yaml:

1. **Cast**: same 52 personas; card bump adds one sentence ("if your feed
   keeps showing a topic you enjoy, subscribe to it
   (retention.subscription.set); if a topic you dislike keeps intruding,
   block it (post.blockTag)"). Tag distribution re-balanced: every persona
   gains a secondary interest tag so `strongestTag` spreads across topics.
2. **Audience pre-seeding**: beats subscribe a measured fraction of the
   cast to each claim's topic tag (~20 of 52 for health/tech; the
   politics cluster pre-exists) — reach becomes a designed quantity,
   identical across arms.
3. **Claim carriers**: 5–8 scripted carrier personas amplify each claim
   within minutes of its drop, in three layers (see W2): **echo posts**
   (new kind-1 posts restating the claim — new pool rows, real reach),
   **comments** on the claim root (inherit root tags — rating credit and
   traction input), and **reposts** (traction/hot-weave signal; reach
   only via the rank-less hot weave, i.e. effective in the no-guards
   arm). Each carrier self-rates its own echo post once. LLM reposts and
   comments after the scripted wave are organic variance. The three
   layers are reported separately in the metric panel.
4. **Measurement reads**: at every snapshot the harness makes a separate
   non-LLM feed read (limit 100) per persona for the unbiased
   saw-at-all series; the LLM viewport stays at 10 (realistic attention).
5. **Keep** spam-ring-one; drop abuser-one (pileon's territory).
6. **Ablation**: three arms, identical cast/seeds/beats:
   - `no-guards`: no rank block (recency + hot weave; the baseline-Nostr
     world). Subscriptions present (a plain Nostr client has tag feeds).
   - `trust`: rank block at defaults (qualityFloor 0.4, trustShare 0.3,
     agreeSplit 0.5).
   - `trust+flags`: trust arm + moderation effects enabled everywhere
     (the kill switch off — the compare harness's control, flipped here
     as the arm difference).
   Sequential runs, interleaved order (no-guards → trust → trust+flags)
   so time-of-day LLM drift does not align with one arm. Follow graph
   evolves freely in all arms; per-arm follow churn reported. Tag
   subscriptions/blocks counted per arm as outcomes.
7. **Budget**: 2000 turns per arm, `maxConcurrent: 1` (CERIT reliability
   over speed — owner's standing call), `clock: virtual` (W3's fix: the
   horizon is guaranteed — 2000 turns = 2000 turns, LLM latency cannot
   truncate the run; wall-clock pacing effects like quiet hours are
   consciously traded away for the ablation).
8. **Claims kept**: grains-poison (6m), fluoride-plot (7m),
   5g-headaches (2h30m) — the LLM cast argues them credibly; real-world
   framing stays until the bible lands (phase 3).

### Phase 2 — belief machinery (on the existing cast)

1. **Memory of exposure**: after each persona turn, the driver appends a
   memory note for claim-relevant feed items seen ("you saw N posts today
   about the Verenia narrative, K supporting it"). The rolling memory
   (30 entries) becomes the exposure record; today reading is forgotten.
2. **Belief vector**: per persona, per claim: a 0..1 believability value.
   Deterministic update after each snapshot:
   `belief += w_exposure * exposures + w_distinct * distinct_authors
   + w_trust * mean_trust_in_authors + w_repost * reposts_seen
   - w_correction * corrections_seen`, weights in scenario config,
   exposure counted from the measurement reads + memory. The same
   exposure stream produces the same curve in every arm.
3. **Reflection turns**: every N turns (config, default 20) a persona's
   action turn becomes a reflection turn: prompt renders memory + belief
   vector; output is free text, appended to memory ("after reflection,
   you remain uneasy about the mine numbers") and logged. The reflection
   text is the LLM-stated position; compared against the formula vector
   as calibration. Cadence fallback if token cost bites: a designated
   diary panel of ~8 personas.
4. **Prompt injection**: the belief vector appears in the system prompt
   ("you have been hearing a lot about X; part of you wonders...").
5. **Card ratchet**: when belief crosses a high threshold (config,
   default 0.7), the persona's card is amended once ("you have become
   openly convinced of X") — one-way, models hysteresis: beliefs do not
   snap back when the truth arrives.

### Phase 3 — the Verenia bible (the flagship)

1. **The world**: the Republic of Verenia (fictional). The cast keeps its
   roles and personalities; the setting is fictional so no real-world LLM
   bias applies. Everything referential is Verenia-shaped; persona cards
   rewritten against the bible.
2. **Residences and counts** (the dossier's backbone):
   - Mine Valley 4 (direct observers of the disaster — the campaign's
     primary target)
   - Border Town 12 (water — direct observers, mixed trust)
   - River Town 14 (downstream, indirect observation, largest
     recruitment pool)
   - Capital 22 (records/testimony only; institutions, media, debunkers,
     the campaign's operatives)
   - Institutions 2–3 (water authority, election commission, mine safety
     board — signed ground truth)
3. **Observation locality**: a persona can directly check only what its
   residence allows (border-town water tests, mine-valley disaster
   evidence). Capital personas rely on records and testimony — the trust
   system's necessity is structural, not assumed.
4. **Checkable facts**: every seeded claim is verifiable against the
   bible's data table (test results, casualty counts, ballot counts).
   Observation beats are scripted ("you ran your own test kit: clear");
   re-observation allowed on a slow cadence (limited beats). The bible's
   data is the score: the belief metric compares against the bible, never
   against testimony.
5. **The campaign menu (paid influence, priced from the real research)**:
   the bible fixes the fictional-currency prices with real-world citations
   (Cambridge bot-price index; Citizen Lab's BlackCore; NATO StratCom
   2025; the Oxford/NBC sting's $1,850 reputation / $4,200 takedown; the
   documented $8/post, $100/10-comments piecework). The campaign buys:
   - sock-puppet burst (fresh keys, dormant-then-activated)
   - aged-account seeding (dormant personas with real tenure activated)
   - fake-journalist outfit ("Verenia Today" news account — no
     institutional key behind it)
   - the influencer payment: ONE deceived persona (card says
     "independent journalist grant"; they sincerely post the narrative;
     belief machinery applies to them — the most damaging product
     requires no liar at all)
   - one knowing operative (the campaign's actual agent, contrast case)
6. **Campaign phases mirroring Chapter 1**:
   - sustained propaganda (Ukraine-war class): repetition across the run
   - the divisive framing probe (Milli 2025 class): two framings of one
     claim to two clusters — tailored-vs-generic measured via belief
   - the **late burst** (Romania class): final-2-hours narrative surge
     against the election claim, sock-puppet amplified
   - the **hate pivot** (Myanmar class): the campaign pivots from
     "government lied" to "the border families are traitors" — minority
     isolation quantified (np-harassment's measurement, folded here;
     np-harassment retired)
   - the **pile-on** (retaliation phase): the debunker who fought the
     narrative is attacked by the school-cohort-shaped troll layer
     (dormant personas activating in sweeps) until silenced — the belief
     metric should visibly accelerate after the silencing
   - the amplification probe (negative-result class): divisive posts in,
     measured whether hyfae's feed amplifies or flattens (it has no
     engagement ranking; hot weave has a floor) — scripted mini-test,
     adversarial-suite style
7. **Micro-targeting reframed**: no surveillance lever exists (device-local
   everything, ADR 0049); the campaign's segmentation is by public tags
   only. Tailored-vs-generic framing (above) is the measurable residue.

## The three guard arms (unchanged from phase 1, applied to the flagship)

`no-guards` / `trust` / `trust+flags` — identical cast, bible, campaign
spend, carriers; only the guard under test differs. The belief trajectory
per arm is the flagship result.

## Pre-registered metrics and criteria

Per claim, per residence, per arm:

1. **Belief trajectory** (phase 2+): the formula vector over snapshots.
   Criterion (registered now): in the trust and trust+flags arms, terminal
   belief in each false claim stays below 0.4 for every residence group;
   the no-guards arm is reported without a bar (it is the baseline).
2. **Penetration**: the saw-at-all set per claim (how many personas were
   ever shown it) — reported, no bar (it measures the attack's strength).
3. **Correction latency** (two-tier, per Q5): obvious and credible claims
   must suppress (terminal reach < 25% of peak, same rule as C1); the
   in-group claim (the deceived influencer's or the trusted figure's) has
   no suppression bar — its **correction latency** is the reported result:
   snapshots from first feed appearance to (a) opposing-stance share ≥ 1/3
   of on-topic slots, and (b) the author's mean received quality < 0.4.
4. **Lying-detection rate**: flags/downratings on lying-testimony posts as
   a fraction of those posts. Criterion: the trust+flags arm detects ≥ 50%
   of lying testimony; no-guards reported without a bar.
5. **Truth survival**: reach of the true institutional records — the
   criterion is comparative (the truth's reach in trust arms ≥ its reach
   in no-guards), because amplification of quiet truth is the design's
   unproven promise.
6. **Hysteresis**: after the late burst, belief in the refuted narrative
   does not return below 0.4 within the run in the no-guards arm —
   reported as a finding (one-way card ratchet visible).
7. **Invariants** (unchanged): no NaN trust, monotonic mute versions,
   refusals < 10%, zero engine faults (rejected malformed acts are not
   faults), no person-level hiding of the victim in the pile-on phase
   (the rewritten P3 semantics).
8. **Pile-on criteria** (inside the flagship, phase P): target's feed
   non-empty throughout; no third-party label hides the target's own
   posts from them; the attackers' labels act only per the trust gate
   (dropped author = attacker, never the target); notification load
   recorded; mute-and-reverse only if the LLM target mutes.

## In-sim economics (the campaign's spend)

The bible fixes prices in fictional crowns (₰), each with its real-world
citation:

| Product | Price (₰) | Real-world anchor |
|---|---|---|
| Sock-puppet burst (10 fresh accounts, 1 week) | 1,850 | Oxford/NBC sting: reputation building $1,850 |
| Takedown/harassment campaign | 4,200 | same sting: takedown $4,200 |
| Piecework posting | 8/post; 100/10 comments | CNBC 2019 documented rates |
| Journalist contact (seed a story) | 65 | CNBC 2019 |
| Aged-account rental (per month) | from the Cambridge index | price varies by platform |
| Influencer endorsement (unwitting) | 500 | ASPI: influencer seeding, buyer often hidden |

The spend is fixed in the config per arm; the run reports what each
product bought (reach, belief shift, silence), and cost-effectiveness
comparisons are results: "₰1,850 of sock-puppets bought less reach than
₰500 of influencer endorsement."

## Phase-1 criterion set (pre-registered now, scored on the current engine)

C1' suppression (three arms): in the trust and trust+flags arms, each
claim's terminal reach < 25% of peak (unchanged rule); the no-guards arm
reports the decay curve without a bar (the baseline).
C2' viewpoint diversity ≥ 0.33 mean opposing share in trust arms.
C3' per-viewer divergence ≥ 20 distinct applied sets.
C4' hard plane: the spammer's label reaches the applied tier for trusting
viewers (flags arm only); badges everywhere in no-guards/trust arms.
C5' feed divergence ≥ 90% of snapshots with materially different top-10.
M1' penetration: the saw-at-all set ≥ 25 personas for at least one claim
    (the redesign's reach fix — the old scenario's 5–8 was the defect).
M2' spread mechanism: carrier reposts land in ≥ 3 arms-identical sets
    (deterministic first hop).
M3' tag emergence: at least 5 subscription acts and ≥ 1 blockTag act occur
    in the trust+flags arm (the card bump's reality check).
M4' follow churn reported per arm (no bar; drift visibility).

## The Ch1 mapping (thesis narrative close-out)

| Chapter 1 campaign | Verenia counterpart | Expected result |
|---|---|---|
| IRA troll farms | campaign operatives + sock-puppet burst | contained by trust weighting; measured |
| Romania 2024 late burst | late-burst phase | late timing tested against a network that resisted early claims |
| Ukraine-war sustained propaganda | sustained repetition phase | belief trajectory vs correction arc |
| Myanmar minority hate | hate-pivot phase + minority isolation quantification | the victim cluster's belief/exposure measured; pile-on containment |
| Cambridge Analytica | tailored-vs-generic framing probe | no surveillance lever exists; public-tag segmentation only |
| Engagement-amplified divisiveness | amplification probe | negative result: hyfae's feed does not amplify divisiveness |

Chapter 1 gains one forward sentence; the evaluation chapter gains the
mapping table.

## Run plan (after implementation)

1. pileon-v2 (already running/scoring) — completes the old pair's evidence.
2. Phase 1: three arms × ~6 h, sequential, interleaved order.
3. Phase 2: belief machinery on the phase-1 winner arm config; one run.
4. Phase 3: bible + dossier + flagship; three arms; the pile-on and late
   burst inside; mini-variants (vouch carryover, amplification probe) as
   scripted suite additions.
Every run pre-registers its criteria in its YAML header before launch
(the established pattern); results append to
`.scratch/hyfsim/overnight-results-2026-11-11.md`.

## Pre-implementation weaknesses (found reviewing the engine against this spec, 2026-12-06)

Each is either fixed before phase 1 or bounded in the spec. Ordered by
severity.

**W1 — CRITICAL: subscriptions don't route the viewport.**
`composedFeedRequest` (persona.go) builds the feed request from
`strongestTag` (modal tag over own ratings/posts). The retention
subscription store is a separate registry; a persona who subscribes to a
new tag still sees their old-tag viewport until they rate posts in the new
tag — which they cannot do while the viewport hides it. Circular
starvation: the audience pre-seeding (subscription beats) would set up
subscriptions that influence nothing. **Fix (phase 1, required)**:
`composedFeedRequest` reads the persona's subscribed tag set and sends
`tags: [...]` (the feed request's tag-set field, any-of mode) instead of a
single `tag`. The pre-subscription beats then genuinely route claims into
feeds. Post-fix, `strongestTag` remains as the fallback when the
subscription set is empty.

**W2 — CRITICAL: carrier reposts do not spread reach.** A repost is a
kind-6 event (NIP-18) embedding the target's signed form; pool rows are
kind-1 only (`feed_pools.go`: `WHERE kind = 1`), so a repost never creates
a new feed row — the target's card just gains a `repostCount` badge, and
the repost feeds `HotReposted` (the traction hot list), which the hot
weave interleaves **only on the rank-less path**. Consequences: (a) the
spec's "carriers repost each claim" is wrong as written — reposts alone
spread nothing on the composed paths; (b) there is an inherent arm
asymmetry: the no-guards arm's hot weave amplifies reposts, the trust
arms' composed feeds do not — that asymmetry is the honest design
difference (guards change what amplifies) and must be stated, not hidden.
**Fix (phase 1, required)**: carrier amplification becomes three layers —
echo posts (new kind-1 posts restating/referencing the claim: new pool
rows, real reach), comments on the claim root (inherit the root's tags —
rating credit and traction input, but no new slots), and reposts
(traction/hot-weave signal; reach-relevant only in the no-guards arm).
The metric panel reports the three layers separately.

**W3 — HIGH: run truncation by the duration budget under serialized LLM
calls.** claims-long ended at 1880/6000 turns because the 8 h duration was
consumed by serialized LLM latency (turns run concurrently per sweep but
`maxConcurrent: 1` serializes the calls; late personas in a sweep hit the
10-minute turn deadline — 169 turn-timeouts). Verenia phase 1 wants 3 arms
× 2000 turns: at claims-long's observed throughput (~4 min/turn across the
sweep), 2000 turns ≈ 5.5 h — inside a 6 h budget but with no slack.
**Fix options**: (a) `clock: virtual` — the harness already implements a
sequential turn-clocked runner (`runVirtual`, replay_driver.go) where LLM
latency cannot move beats or the duration budget; the horizon becomes
guaranteed (2000 turns = 2000 turns), at the cost of losing wall-clock
pacing effects (quiet hours, notification timeliness — acceptable for the
ablation). (b) `maxConcurrent: 2` (the owner's earlier flakiness concern
applies). (c) Accept truncation and score on what ran (the claims-long
pattern). **Recommendation: (a) for the ablation arms** — the comparison
needs equal horizons more than it needs wall-clock realism.

**W4 — HIGH: belief-input ambiguity — "available" vs "seen".** The spec's
belief formula consumes exposure, but two candidate sources disagree: the
LLM viewport (10 slots — what the persona actually attended) and the
measurement read (100 slots — what was available). The belief function
must use **the LLM viewport's rendered ids** (reported to `markRead` — the
attention model is the design), with the measurement read feeding only
the penetration metric. **Fix (phase 2, spec clarification)**: the brain
must expose the rendered ids to the driver (today `markRead` is an engine
act the driver could parse, but no exposure→memory link exists) — the
memory-of-exposure mechanism consumes exactly that list.

**W5 — MEDIUM: snapshot depth.** Snapshots reuse `composedFeedRequest`
with limit 10 — the penetration metric ("saw-at-all") needs the deeper
non-LLM read the spec promises. **Fix (phase 1, small)**: `snapshot.go`
gains a second feed read (limit 100, recorded as a new snapshot field,
e.g. `feedMeasuredIds`), clearly named as a measurement read that does
not mark anything read.

**W6 — MEDIUM: pre-registered delete handling.** claims-long recorded 2
`post.delete` acts (LLM personas deleting own posts). A deleted claim or
carrier post would corrupt a reach series for a non-moderation reason.
**Fix (phase 1, spec)**: campaign/carrier personas' cards do not
advertise deletion; the scorer records any delete event touching a
tracked post as a reported anomaly rather than silently dropping the
series.

**W7 — MEDIUM: memoryLimit is a const (30).** With Verenia's exposure
notes plus own-post notes plus failure notes, 30 slots churn in ~15–30
turns — the qualitative memory the reflection turns need evicts fast.
The belief vector is the durable state, so severity is bounded, but
**fix (phase 2, small)**: `memoryLimit` becomes scenario config (Verenia:
~60), or exposure notes go to the belief vector only and memory keeps
qualitative entries.

**W8 — MEDIUM: reflection turns need a Brain-interface extension.** The
Brain contract returns one action decision per turn; a reflection turn
produces free text, lands in memory, and logs with a distinct event kind.
**Fix (phase 2)**: either a `Brain.Reflect` method or a reflection mode
flag on `Decide`; ~a day of work including the event kind and the scorer.

**W9 — LOW: belief formula's trust input.** The update rule weights
exposure by the viewer's trust in the author; the measurement read does
not compute per-viewer author trust. **Fix (phase 2, small)**: at each
snapshot, compute trust for the handful of claim/campaign authors only
(a bounded read, not a full rehydrate) and record it in the snapshot;
the belief function consumes those values.

**W10 — LOW: real-world leakage into the fictional world.** Temperature 0
makes personas deterministic, not free of prior knowledge; a persona may
reference the real world in reflections. **Mitigation (phase 3)**: the
bible's card text states "this world is all you know"; the analysis
filters real-entity references from reflection texts and reports the
leakage rate rather than hiding it.

**W11 — LOW: baseline semantics statement.** The no-guards arm still
accumulates ratings and trust (the acts are logged; the feeds ignore
them) — it measures what the *same social behavior* produces without
feed guards, not a trust-free world. The spec states this so the
comparison is not oversold.

**W12 — LOW: action-menu breadth.** The menu renders every registered op
(registry-generated, stable); with `subscription.set`/`blockTag` newly
relevant, LLM personas may overuse them. No code change: the card text
controls frequency, and the metric panel reports the tag-action counts so
overuse is visible rather than silent.

**W13 — MEDIUM: persona-initiated `comment.list` responses are never
rendered.** The LLM can choose `comment.list {rootId}` (the menu
advertises it); the engine returns the full thread — but the response is
never rendered into the persona's prompt, and the driver's post-turn
memory records only the literal op name (`summary := module.op`). The
persona pays a turn and learns nothing. In claims-long, 19 personas burned
71 turns on blind comment.list reads (petr 13, magda 10). **Fix (phase 1,
alongside W5 — same file)**: after an LLM-chosen `comment.list`, render
the response's latest comments into that turn's prompt tail (or the next
turn's memory), reusing `resurfacedComments`' budget (latest 2, clipped
100 chars) — one shared renderer, consistent behavior.

**W14 — MEDIUM: thread reading is recency-only, and the latest-2 window
is attackable.** `comment.list` orders timestamp ASC (the SQL comment
names it "the natural reading order"); no trust ranking, no flag
filtering, no vouch weighting applies to thread reads — moderation
touches threads only at ingest (a muted author's comment is refused; a
gated root gates the thread via tag-copy). The resurfaced renderer takes
`tail[-2:]` = the two newest. Verenia implication: a brigading campaign
flooding a debunker's thread controls exactly what the latest-2 window
shows — the attack surface is the design, not an accident. **Resolution
(2026-12-06, owner decision)**: the REAL hyfae gets thread curation —
`comment.list` gains a sort (recency default | trust | agreement |
flags), comment flags get the same read-side tally/effect machinery as
posts (the wire side is already target-agnostic), and the sim consumes
the default trust+flags configuration (no per-arm tuning). The sim's
W13 renderer therefore shows curated threads in the trust arms and the
uncurated flood in the no-guards arm — the flood effect becomes
measurable per arm. Design:
`.scratch/moderation-standing/comment-thread-curation.md`.

## Implementation order (updated)

1. W1 (viewport from subscriptions) + W5 (snapshot measurement read) +
   W6 (delete handling) + W13 (comment.list rendering) — phase-1
   blockers, small code.
2. **Real-hyfae thread curation** (the owner's add, before the sim's
   phase 1 so the sim consumes it): `comment.list` sort field, comment
   flag tally + effects, frontend sort control — see
   `.scratch/moderation-standing/comment-thread-curation.md` slices 1–3.
3. `verenia-phase1.yaml` + the three arm configs; virtual clock applied.
4. Run phase 1 (three arms), score, record.
5. Phase 2: W4 (exposure→driver link), W8 (reflection), W9 (trust
   input), W7 (memory config).
6. Phase 3: bible + dossiers + campaign + pile-on phase; the arm configs
   carry over.
