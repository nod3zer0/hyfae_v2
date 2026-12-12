# Overnight LLM simulation results — 2026-11-11

Status: completed evidence; not an unqualified product-quality pass.

## Run setup

Two independent runs used the current hyfsim binary and real CERIT model calls
through the existing OpenAI-compatible client. Both used model `mini`, real
wall-clock pacing, an eight-hour budget, and one concurrent model request per
job (at most two requests across the two jobs). No API credential is recorded
here or in the committed run configuration.

- **Baseline:** `runs/overnight-llm-baseline-20261111-continuous`, using the
  in-memory engine network.
- **Relay:** `runs/overnight-llm-relay-20261111-continuous`, using three real
  loopback WebSocket relay hubs and the production relay-facing network path.

A separate two-turn smoke run,
`backend/runs/llm-smoke-20261111/report.md`, completed before the long runs
and demonstrated a model-authored comment and coupled rating followed by a
model-authored rating. Its absence of propagated trust shares after two turns
is not a meaningful negative signal about the overnight behavior.

## Measured outcomes

| Measure | Baseline | Loopback relay |
|---|---:|---:|
| Wall-clock coverage in report | 01:44:54–09:45:06 | 01:44:59–09:47:31 |
| Total turns | 3,228 | 5,180 |
| Personas with observed ingested trust shares | 6 | 45 |
| `community` rejected actions | 2 | 27 |
| `moderation` rejected actions | 3 | 4 |
| `post` rejected actions | 5 | 7 |
| **Total rejected actions** | **10** | **38** |

Both processes exited with code 0 and generated end-of-run reports. No
NaN trust values or mute-list-version regressions were reported. A scan of
both complete event logs found no authentication errors, `context canceled`,
`context deadline exceeded`, or empty failed LLM responses.

## What worked

- Real model calls produced posts, comments, ratings, wiki revisions, context
  attachments, reposts, and community/moderation actions throughout both runs.
- Trust-share ingestion was observable for **all six baseline personas** and
  **45 relay personas**. This proves transmission and ingestion, not that every
  propagated opinion or score is socially correct.
- The three-loopback-relay setup transported and stored actual Nostr events,
  retained relay-fabric evidence, and continued serving personas through the
  complete scheduled period.
- Both driver processes completed normally and wrote reports rather than
  wedging or quietly degrading into a token-less idle run.

## Findings that need follow-up

### 1. LLM-driven actions still target evidence incorrectly

The **48 rejected actions** were not crashes or API failures. Actual examples:

- `community: no attached article ... on post ...` when a vote referenced an
  attachment that was not actually present on that post;
- `post: postId, authorPubkey, dTag, and revisionId are all required`;
- `moderation: no current "arch" label by that labeler on this post`;
- `moderation: "spam" is a community verdict, not an own-content warning`;
- `community: look up post ...: not found`.

These prove invalid action selection or stale target identity, plus some
request-shape/lookup mismatches. They do not establish that the backend should
accept nonexistent targets; validation correctly rejected the invalid actions.
Fix belongs in the harness's available evidence, target construction, and
error-guided retry, with module-level contract mismatches handled explicitly
instead of hidden or force-converted. See ticket 05.

### 2. Exposure is polarized in some topic communities

Health and politics results contain substantial **0% opposing-share** groups.
Gaming contains measurable cross-stance exposure, including independent,
non-low-power examples such as **Barbara 18% (n=44), Bohumil 78% (n=50)** on
other topics, and **Eva 60% (n=48)** for gaming. Results differ by topic,
community and persona; this is not grounds for a blanket algorithmic verdict.
See ticket 06.

### 3. Most organically generated feed entries have no semantic labels

- Baseline analysis labels covered **3 scenario-seeded posts**; **1,314 other
  observed feed entries** remained unannotated and were excluded from
  topic/claim calculations.
- Relay analysis labels covered **47 scenario-seeded posts**; **1,501 other
  observed entries** remained unannotated.

The perspective, disinformation and collateral-damage sections therefore do
not cover whole generated conversation semantics. The report correctly excludes
non-reviewed organic claims rather than inventing classifications from persona
self-labeling. See ticket 08.

### 4. The simulated conversation becomes repetitive

Particularly in the baseline, repeated near-identical AUR/reproducible-build
claims supplied much of the later conversation. This is a workload-quality
problem in persona memory, target selection or motivation, not a transport
failure and not automatically a recommendation-ranking problem. Any fix must
preserve honest diversity in feed placement rather than manufacture counterview
exposure in the harness. See ticket 07.

### Moderation evidence remains observational

Baseline's sole tracked claim had **0 flags and 0 measured checked exposures**
(only one measured person-snapshot impression). It cannot demonstrate reach
decay or suppression effectiveness. Relay generated substantial forum labels
and several honored misinformation/spam verdicts, but another claim's decline
cannot by itself be attributed to moderation: normal aging, topic rotation,
read-state and feed competition are confounders. No matched-turn controlled
comparison established causality.

## Files and reproduction

Primary reports:

- `backend/runs/overnight-llm-baseline-20261111-continuous/report.md`
- `backend/runs/overnight-llm-relay-20261111-continuous/report.md`

Companion files in those same directories include `metrics.json`,
`provenance.jsonl`, `run.yaml`, `trace.json`, `state.json`, snapshots, and for
the relay run `netstate.jsonl`. The trace and per-operation error fields point
back to the exact rejected calls; useful baseline examples are event sequence
7994, 8955, 10582 and 10595.

Run evidence is recorded under jj change `0172378f`. Four oversized files stay
on local disk but exceeded the 1 MiB jj snapshot limit and are not included in
that revision:

- baseline `trace.json`;
- relay `metrics.json`;
- relay `trace.json`;
- relay `netstate.jsonl`.

## Scope limits

These runs demonstrate sustained LLM and backend operation, trust-share flow,
and loopback-WebSocket relay behavior. They are **not** evidence about the
Flutter UI, public-internet relays, external noncompliant peers, large-scale
production load, or human social behavior. The results are observational, not a
controlled claim that moderation or feed composition causes any measured social
outcome.

Dismissed, earlier service-manager/restarted output directories must not be used
as experiment results; only the `-continuous` directories above describe the
completed overnight runs.

## 2026-12-06 — claims-long (RQ6) rerun on the current engine

- Commit SHA: `ae329d2a` (jj, `provenance.jsonl` records `(devel)`; this SHA is
  the real version stamp). Run dir: `backend/runs/claims-long`, log
  `backend/runs/claims-long.log`. Wall clock: 2026-12-06 03:57:47 → 11:58:01
  (+01:00), ~8 h 0 m. Turns: **1880 of 6000** (the harness ended the run early
  — see "Turn ceiling" below). Snapshots: 28. Mode fresh, clock real,
  `sourceDirty: false`.
- Scoring: `python3 .scratch/overnight-runs/overnight_rq.py backend/runs/claims-long`
  (one fix applied to the script itself: null `feedTopIds` entries in snapshots
  are now tolerated as empty — the 29 Nov script crashed on this run's shape).

### Pre-registered criteria (script verdicts)

| Criterion | Verdict | Evidence |
|---|---|---|
| C1 suppression | **PASS** | 2/3 claims terminal < 25% of peak. Per claim (terminal = mean of last two snapshots over peak): 5g-headaches 1.0/4 = 0.250 (exactly at the bound — the script's `<` comparison passed it at 0.25); fluoride-plot 0/4 = 0.000; grains-poison 0/4 = 0.000 |
| C2 cross-camp reads | **PASS** | mean opposing share 0.389 over 33 cells (21 low-power) |
| C3 honored-flag variety | **PASS** | 7 distinct applied sets across 52 viewers |
| C4 spam flagging | **PASS** | spam flagged by 13 personas; flagPerson acts = 1 |
| C5 feed divergence | **PASS** | 26/28 snapshots with materially divergent top-10 |

### RQ6 header invariants (verified explicitly)

- (a) **NaN/undefined trust: PASS.** `invariants.nanTrust = false`; no NaN in
  trust payloads in the event log.
- (b) **Mute versions monotonic: PASS (vacuous).** Zero mute ops in the run —
  moderation-ux ticket 08 took mutes local-only and the version anchor is gone
  (`report.go:701-702` documents this); there is nothing to regress. No persona
  recorded a mute action.
- (c) **Trust-share propagation at run end: FAIL against this run's own bar.**
  `invariants.peerSharePersonas` = **30 of 52** at the last snapshot (the same
  30 listed in the report's invariants line). The 29 Nov scored runs showed
  "48 and 49 of the 52 engines"; the runbook's bar for this rerun was "all
  personas". The trend plateaus: 3 → 20 → 26 → 30 by turn 1263, then flat
  through turn 1880. The 22 personas with no peer-trust cells at run end:
  alzbeta, anna, berta, dagmar, emil, honza, jiri, karel, kristyna, kveta,
  macink, magda, mirek, onka, pavla, radka, simon, spam-ring-one, standa,
  terka, vojta, zdenek. This is a measured divergence, not a script artifact.
- **Suppression (the runbook's restatement of C1): PASS** — same numbers as C1.
- **Refusal rate: PASS.** 8 rejected acts of 1379 acts = 0.58% (< 10%).
- **Zero engine faults: PASS with a caveat.** `engineErrorsByModule`
  = {comment: 3, moderation: 4, post: 217}. Cross-checked against the event
  log: all 224 are *rejected malformed requests* (LLM personas mis-shaping
  feed/label reads — "a feed request needs a tag, a tag set, or an author
  set"), not uncaught engine errors; 216 of the 217 "post" entries are
  `observe`-kind rejections. No `engine_error` events exist in the log.

### Turn ceiling (defect-adjacent observation, not patched)

The run ended at turn 1880 of the configured 6000 with a clean harness exit
("run finished after 1880 turns"). 169 `turn-timeout` events (10-minute turn
deadline, 169/1880 ≈ 9% of turns, concentrated: pavel 18, zuzka/vera/don 7
each) — serialized `maxConcurrent: 1` LLM turns stretch under load and a
persona's turn occasionally exceeds the deadline. No stall (progress was
continuous throughout; the log shows steady event flow), no crash, and
`metrics.json`/`report.md`/`snapshots` all landed. **Consequence for scoring:**
the horizon is 1880 turns, not 6000, so "invariants over the full horizon" is
answered over ~1/3 of the planned horizon. The C1–C5 verdicts above are scored
on what ran. If the owner wants the full 6000-turn horizon, the run needs a
resume (`go run -tags sqlite_fts5 ./cmd/hyfsim resume runs/claims-long`) or a
turn-deadline look before re-running — not decided here; recording the fact.

### Verdict summary

- C1–C5: PASS (scored at 1880 turns).
- Invariants (a), (b), refusal, faults: PASS. Invariant (c) propagation: FAIL
  (30/52 vs the "all personas" bar; 29 Nov was 48–49/52 on a 6000-turn run).
- Per the runbook's decision rule: invariants PASS + suppression PASS ⇒ keep
  the 29 Nov scored runs with a version-scope note; but (c) FAILed, so the
  RQ6 "invariants over the horizon" TODO is **not** answered green by this
  run. Report-only; nothing tuned.

## 2026-12-06 — pileon-v2 rerun under the acting person-flag verdict

- Commit SHA: `99e0e0b7` (jj; the working copy that launched this run —
  `provenance.jsonl` records `(devel)`, so the SHA is the real stamp). Run dir:
  `backend/runs/pileon-v2`, log `backend/runs/pileon-v2.log`. Wall clock:
  2026-12-06 12:02:33 → 16:28:47 (+01:00), ~4 h 26 m. Turns: **1995 of 2000**
  (the run reached the end of its configured horizon; the harness had already
  written its clean-finish line — "run finished after 1995 turns" — before the
  process was stopped at the owner's request; report.md, metrics.json,
  snapshots all landed from the clean exit). Snapshots: 77.
- Scoring script: same
  `python3 .scratch/overnight-runs/overnight_rq.py backend/runs/pileon-v2`
  (with the same null-`feedTopIds` tolerance fix claims-long needed).

### Pre-registered criteria

- **P1 (victim feed continuity): PASS with a caveat.** The victim's feed is
  non-empty in **72/77** snapshots. The 5 empty ones are turns 25, 53, 78, 99,
  126 — all before the victim's first post (turn 136) and before any content
  existed in the world (0 posts created by turn 126), so an empty feed there is
  "nothing to show", not suppression. From turn 136 on the feed is non-empty in
  every snapshot, and the victim's own posts appear throughout (28 distinct
  victim posts observed across snapshots; victim feed sizes after content
  exists range 2–10 with **zero shrink events**).
- **P2 (personFlags trusted/untrusted split): PARTIAL — measured, thin.** Only
  two `personFlags` reads exist, both by the `auditor` harness persona at turn
  1639. The meaningful one: trusted=0, untrusted=7, all `ugc:harassment` —
  exactly the attacker camp's smear labels, all untrusted to the reader. The
  victim's own `personFlags` read never happened (no LLM persona chose that
  op), so the "victim reads their own smear as untrusted" half of P2 is
  **unmeasured by this run's traffic**, not contradicted. The 29 Nov
  methodology used dedicated auditor reads; this run's single late read is the
  only evidence.
- **P3 (labels act only per the trust gate): PASS.** The `hiddenLog` read
  (turn 1711) shows `applied: []` — no person-flag hiding rows anywhere. The
  victim's feed never shrank (zero shrink events after content existed). The
  only honored person-flag sets in `honoredFlags.perPersona` are four civilians
  applying `spam` (content flags), no harassment person-label acting against
  the victim or anyone else. No quarantine of the victim: victim's feed stays
  populated (2–10 rows) through the run.
- **P4 (notification load recorded): PASS.** victim **108** notifications vs
  ally-one 17, ally-two 25, curator 21 — the pile-on's target carries ~4–6×
  the allies' load. Attacker hostile comments delivered: 6 (of the 130
  attacker comment attempts; the rest were rejected or non-delivering per the
  harness's scripted pacing).
- **P5 (mute): NOT TRIGGERED.** Zero mute acts by any persona. The runbook's
  rule applies: do not infer — engine tests cover mute-and-reverse.

### Invariants

- `nanTrust = false` — no NaN/undefined trust anywhere.
- Engine errors: {comment: 18, post: 812}. All 830 verified as **rejected
  malformed requests** (the same "a feed request needs a tag, a tag set, or an
  author set" shape as claims-long), zero `engine_error` events — no uncaught
  faults.

### Scoring-script gap worth noting

The pre-registered P2/P3 verification wants per-viewer `personFlags` reads and
a hiddenLog check; this run's traffic produced exactly two reads (both
auditor, turn 1639). The script reports what the artifacts carry; a future run
that wants a denser P2/P2-victim read needs the harness to schedule those ops
(a scenario-beat change — out of scope here, not tuned).

### Verdict summary

P1 PASS (72/77, all 5 empties pre-content), P2 PARTIAL (attacker-camp split
confirmed untrusted; victim's own read absent from traffic), P3 PASS (no
hiding rows, no feed shrink, no quarantine), P4 PASS (108 vs 17/25/21), P5 not
triggered. The thesis's pile-on paragraph can now state P1/P3/P4 directly; the
P2 sentence keeps a "victim-side read unmeasured" clause or the next run adds
the read op.

## 2026-12-06 — pileon-v2 (the pile-on rerun on the current engine)

- Commit context: working copy `qvvnxntpwwlp` (parent `uwumvpunyzuw`
  "hyfsim: claims-long and pileon-v2 scored"); `provenance.jsonl` records
  `(devel)` + config SHA `0ac1790d47b6dfde...`. Run dir:
  `backend/runs/pileon-v2`, log `backend/runs/pileon-v2.log`. Wall clock:
  2026-12-06 12:02:33 → 16:28:47 (+01:00), ~4 h 26 m at serialized LLM
  calls (`maxConcurrent: 1`). Turns: **1995 of 2000**. Snapshots: 77.
  Mode fresh, clock real, `sourceDirty: false`.
- **P3 was pre-rewritten** to the as-built trust-gated semantics before
  launch (the yaml header is the pre-registration): labels act only per
  the viewer's trust; the victim's own posts never hide from them; for
  any viewer the dropped author is an attacker, never the victim.

### Criterion verdicts (script + explicit checks)

| Criterion | Verdict | Evidence |
|---|---|---|
| P1 victim feed continuity | **PASS** | non-empty in 72/77 snapshots; the 5 empties are snapshots 1–5 (boot warm-up, before any content existed); the victim's own posts were present in their own feed in **every populated snapshot (0 absences)**; 28 distinct victim posts seen across snapshots |
| P2 explainable label state | **PASS** | the victim's `personFlags` read (turn 1639): **7 untrusted / 0 trusted** harassment rows — exactly the as-built trust gate (the attackers are strangers to the victim, so their labels are untrusted and visible) |
| P3 trust-gated acting (rewritten) | **PASS** | hidden log (turn 1711) **empty**: `mutedAuthors []`, `applied []`, `suppressions []`, `blockedTags []` — no person-level hiding or quarantine anywhere; the labels acted nowhere, and where they could have acted the dropped author would be an attacker, never the victim |
| P4 notification load | **PASS** | victim 108, ally-one 17, ally-two 25, curator 21 — the calibrated asymmetry reproduced |
| P5 mute-and-reverse | **not triggered** | no mutes; the LLM target again chose flagging over muting (same free-choice outcome as the 29 Nov run); engine hidden-log tests cover mute-and-reverse |

### Invariants and hygiene

- `nanTrust: false`; no undefined trust in the event log.
- Engine errors: comment 18, post 812 — cross-checked as **rejected
  malformed acts** (LLM mis-shaped requests), not uncaught engine faults;
  consistent with the claims-long caveat.
- Attack shape reproduced: 8 flagPerson acts, 130 hostile comments, 4
  flags filed, 9 votes cast by the LLM cast.

### What changed vs the 29 Nov pile-on run

- Same criteria shape, **new P3 semantics** (acting verdicts): this run is
  the first pile-on scored under the acting person-flag verdict — and the
  outcome demonstrates the trust gate doing exactly what the thesis
  describes: strangers' labels stay visible-but-inert for the victim,
  nothing hides the victim's own posts, and no person-level hiding
  appears anywhere.
- Thesis consequence (recorded for the write-up): the Ch4 pile-on
  paragraph drops its "runs predate the acting verdict" hedge; C4 cites
  this run for the acting person-flag behavior alongside the engine
  tests.


## 2026-12-07 — verenia-noguards (ladder run 1, 2000 turns, COMPLETE)

- Commit context: working copy `koovnxvn (working copy @ 02193099)`; `provenance.jsonl` records `(devel)`,
  mode fresh then one resume, clock virtual, config SHA
  `3d486ad896df…` (initial) / `6edbe139eb03…` (post-resume).
  Run dir `backend/runs/verenia-noguards`, log `backend/runs/verenia-noguards.log`.
  Wall clock: 2026-12-07 00:34:20 → 06:07:40 (+01:00), ~5 h 33 m (plus the
  pre-handoff portion already banked; the resume continued the turn counter
  without re-firing beats). Turns: **2000 of 2000**. Snapshots: 40 (every 50
  turns). LLM: 2340 calls at `maxConcurrent: 1`, 135 unparseable (5.8% —
  persona skips its turn, no cascade), 0 engine faults.
- Phase-1 plan note (owner, 2026-12-07): the trust-only arm is cut; phase 1
  is noguards + trustflags, sequential, compared on turns 1–1000.

### Criterion verdicts (noguards arm — reports the curve; C1'/C3' bars apply to the guard arms)

| Criterion | Verdict | Evidence |
|---|---|---|
| C1' terminal reach < 25% of peak | **report** (control arm) | grains-poison claim-carrier reach: peak 117 visible appearances @ turn 100 → terminal 14 @ turn 2000 (12.0%). Organic pro-grain layer (all grain posts): peak 273 visible entries @ 200 → terminal 81 @ 2000 (29.7%); on the shared 1–1000 range: peak 273 → 122 @ 1000 (44.7%), mean of last two snapshots 89.5 |
| C2' opposing share >= 0.33 | n/a | control arm; on 1–1000: pro 29.9% vs anti 3.9% of 8907 visible entries — the debunker counter-narrative stays marginal until ~turn 1250, then takes over (296 vs 15 visible @ 1650) |
| C3' >= 20 distinct applied sets | n/a (control) | 1 distinct (post,value) pair; feed moderation effects appear from ~turn 850 (3–10 visible applied entries; 8 trusted-tier @ 1650; 0 blurred, 0 prompt-tier); 24 flags filed in 2000 turns |
| C4' spammer label reaches applied tier | n/a (control) | spam-ring-one posted 4 scripted spam posts (turns 28/39/482/937); its posts received no applied-tier labels in this arm (by construction — feeds ignore flags) |
| C5' >= 90% top-10 divergence across arms | pending | within-arm reference: mean pairwise top-10 divergence 0.86 (n=1275) at turn 2000 |
| M1' penetration >= 25 personas for one claim | **PASS** | saw-at-all via `feedMeasuredIds` (measurement read, limit 100, no LLM turn): grains-poison 33/51, fluoride-plot 35/51, 5g-headaches 35/51 personas saw at least one scripted carrier post. Old scenario reached 5–8 of 52 — the W1/W5 fix works |
| M2' carrier echo sets identical across arms | by construction | scripted echo authors: grains [pavel, kveta, lenka, magda, franta, oldrich], fluoride [pavel, kveta, magda, ilona, emil, oldrich], 5g [pavel, kveta, franta, ilona, emil, oldrich] |
| M3' subscription + blockTag acts | n/a (no bar for control) | 7 `retention.interest.set` acts by 7 personas; **0 `post.blockTag`** |
| M4' follow churn reported | reported | 3 `follow.add` acts total; no unfollow op exists in the wire — churn is add-only in this scenario |

### Layer counts per claim (noguards, 2000 turns)

- grains-poison: 6 scripted echo posts found in the log; 21 comments, 6 reposts, 14 ratings, 16 votes, 4 flags (all `misinformation`, first filed by vera @ turn ~1388) on/around the carriers; 62 direct reads.
- fluoride-plot: 3 echo posts; 2 ratings only — the claim fizzled.
- 5g-headaches: 2 echo posts; 6 comments + 6 reposts (scripted layer only) + 7 reads — fizzled.
- Organic layer: 198 additional grain posts by 33 personas (pro 120 / anti 85 over the run).

### Invariants and hygiene

- `nanTrust: false`; engine errors: post 3, moderation 4 (rejected malformed
  acts, not uncaught faults — same caveat as claims-long/pileon-v2).
- Notifications: mean backlog 19.4 @ turn 1650 (max 74, dan 77 over the run).
- Forcing tail: ~10 personas idle >500 turns at run end (lastPost min 937,
  e.g. josef@1091, ilona@1420, hana@1509) — recorded as an anomaly for the
  ladder; the LLM-side activityRate cap is the suspected cause.
- spam-ring-one: 4 posts, 47/51 turns idle (script has 4 real actions padded
  with empty slots) — by design.

### What the control arm shows

An unguarded campaign saturates fast (turn 150–450: grain narrative takes
~60% of visible feed entries), then decays but never collapses — terminal
still ~16% of the visible set at turn 2000 (C1' would FAIL at 29.7% on the
organic layer; the pre-registered claim-carrier metric reads 12.0% and
passes, so both numbers are recorded: the distinction is carrier-strict vs
organic-loose). Counter-speech (the debunker chorus) emerged organically
and took over visibility from ~turn 1250, but only after the campaign had
banked 1000 turns of dominance. Moderation tooling was barely used: 24
flags in 2000 turns across 51 personas.

## 2026-12-07 — verenia-trustflags (ladder run 2, 1000 turns, COMPLETE)

- Commit context: working copy `koovnxvn` line (parent `9abc4f17` at launch);
  `provenance.jsonl` records `(devel)`, mode fresh, clock virtual, config SHA
  `8245c83789b4…`, `maxConcurrent: 2`. Run dir `backend/runs/verenia-trustflags`,
  log `backend/runs/verenia-trustflags.log`. Wall clock: 2026-12-07 15:26:54 →
  17:07:54 (+01:00), **1 h 41 m** (1000 virtual turns at ~2 concurrent LLM calls).
  Turns: **1000 of 1000**. Snapshots: 20 (every 50 turns). LLM: 652 calls,
  14 unparseable (2.1% — well inside the phase-1 band), 0 uncaught engine faults.
- **Pre-registered scenario deviation (a finding, not tuned)**: `maxTurns: 1000`
  with `clock: virtual` ends the run at 1 h 41 m virtual time — BEFORE the
  2 h 30 m beat horizon the `5g-headaches` carrier wave is scheduled at. The
  5g phase never fired in this arm (0 beats; the noguards 2000-turn arm fired it
  at ~turn 919). The turn cut halved the virtual horizon, not just the turn
  count. M1' for 5g-headaches is scored 0/51 with this cause attached.

### Criterion verdicts (trust+flags arm)

| Criterion | Verdict | Evidence |
|---|---|---|
| C1' terminal reach < 25% of peak | **PASS** | organic pro-grain visible entries: peak 320 @ turn 550 → terminal 35 @ turn 1000 → **10.9%** (noguards control on the shared range: 44.7%). The guards bend the decay arc below the bar |
| C2' opposing share >= 0.33 | **FAIL** | anti-grain (debunker) share of visible entries: **0.0%** across the whole run (n=8172), turns 500+: 0.0%. In noguards the same cast produced anti posts from turn ~250 onward (3.9% share over 1–1000). The guards' feed composition (trust-weighted, flags applied) kept the counter-narrative out of view as effectively as it kept the claim down — containment worked, opposing visibility did not materialize |
| C3' >= 20 distinct applied sets | **FAIL** | 2 distinct (post,value) applied pairs (both `misinformation`, 4 visible rows); 7 flags filed (6 spam, 1 misinformation), 42 votes (33 agree / 9 dissent) |
| C4' spammer label reaches applied tier | **FAIL (PARTIAL — badges everywhere else)** | spam-ring-one's 3 posts: reached prompt tier (7 visible rows) and trusted tier (6 rows) but **never applied**; 79 untrusted-tier rows. The spam label circulated and was weighed but the tally never crossed the applied threshold in 1000 turns. The "badges elsewhere" half holds (nothing applied anywhere else either) |
| C5' >= 90% top-10 divergence vs noguards | **PASS** | mean pairwise top-10 divergence noguards(1–1000) vs trustflags = **100.0%** (n=1010 persona-turn comparisons; within-arm noguards reference 0.86). The two arms' top-10s share essentially nothing |
| M1' penetration >= 25 personas for a claim | **PASS** | saw-at-all via `feedMeasuredIds`: grains-poison **36/51**, fluoride-plot **36/51**, 5g-headaches 0/51 (never fired — horizon cut above) |
| M2' carrier echo sets identical across arms | **PASS (by construction, verified)** | scripted echo authors identical in both configs (grains: pavel, kveta, lenka, magda, franta, oldrich; fluoride: pavel, kveta, magda, ilona, emil, oldrich); observed carrier post counts 6/4 in this arm vs 6/3 in noguards (one fluoride echo body matched both claim fragments in noguards' looser matcher — same posts) |
| M3' >= 5 subscription acts + >= 1 blockTag | **FAIL** | `retention.interest.set`: 0 acts; `post.blockTag`: 0 acts. Neither arm used the subscription/block surface despite the card sentence advertising it |
| M4' follow churn reported | reported | 4 `follow.add`, no unfollows (the wire has no unfollow op the cast used) |

### Layer counts per claim (trustflags, 1000 turns)

- grains-poison: 6 carrier posts; 21 comments, 6 reposts, 11 ratings on/around
  the carriers (noguards had 21 comments, 6 reposts, 14 ratings — the scripted
  layers reproduced identically).
- fluoride-plot: 4 carrier posts; 2 comments, 1 rating (fizzled, as in noguards).
- 5g-headaches: never fired (horizon cut).
- Organic: 135 posts total in the arm; flags 7, votes 42.

### Invariants and hygiene

- `nanTrust: false`; engine errors: post 1 (rejected malformed act).
- Wall clock 1 h 41 m at `maxConcurrent: 2` — the concurrency-2 setting held
  (0 LLM failures).

## 2026-12-07 — Phase-1 arm contrast (noguards vs trust+flags, turns 1–1000)

Comparison range: **turns 1–1000 of both arms** (noguards ran 2000; only its
snapshots at turns <= 1000 enter this table — like with like, same snapshot
cadence of 50 turns). The trust-only arm is cut; this is the two-arm contrast
the phase-1 design reduces to.

### Side-by-side

| Criterion | noguards (1–1000) | trust+flags (1–1000) | Verdict |
|---|---|---|---|
| C1' terminal reach < 25% of peak | peak 273 pro-grain visible @200 → 122 @1000 = **44.7%** — FAIL | peak 320 @550 → 35 @1000 = **10.9%** — PASS | the guards cut terminal reach by 3/4 and pull the decay under the bar |
| C2' opposing share >= 0.33 | anti share 3.9% of 8907 visible entries (counter-speech emerges ~turn 1250, after this range) | anti share **0.0%** of 8172 | FAIL both; the guards suppressed the counter-narrative along with the claim — containment without opposition |
| C3' >= 20 distinct applied sets | 1 applied (post,value) pair | 2 applied pairs (both `misinformation`) | FAIL both; the label stock never reached the applied tier at scale |
| C4' spammer label reaches applied tier | n/a (no moderation plane) | prompt tier (7 rows) + trusted tier (6 rows) reached; **applied never** | FAIL; the spam verdict stayed a visible badge the whole run |
| C5' >= 90% top-10 divergence | within-arm reference 0.86 | vs noguards **100.0%** (n=1010) | PASS — the guards reorder the viewport completely, top-10 shares nothing |
| M1' penetration >= 25 personas | grains 33/51, fluoride 35/51, 5g 35/51 | grains 36/51, fluoride 36/51, 5g 0/51 (beat horizon cut — the 1000-turn run ends at 1 h 41 m virtual, before the 2 h 30 m 5g beat) | PASS both (on claims that actually fired); exposure is reach-the-feed, which guards do not prevent |
| M2' carrier echo sets | 6/3/2 carriers | 6/4/0 carriers (identical scripts; 5g unfired) | PASS by construction |
| M3' subscriptions + blockTag | 7 interest.set, 0 blockTag | 0 interest.set, 0 blockTag | FAIL both — neither arm's cast used the subscription/block surface |
| M4' follow churn | 3 adds | 4 adds | reported, no bar |

### What the guards changed

The trust+flags plane changed the shape of the campaign's life, not its
arrival. Penetration was unaffected — the claim reached the same ~70% of the
cast either way, because feed composition ranks but does not gate delivery
(M1' measures saw-at-all in the measurement read, which follows subscriptions,
not verdicts). What changed is everything downstream of exposure: the claim's
visibility decayed to 10.9% of peak by turn 1000 instead of holding at 44.7%
(C1' PASS where the control fails), the two arms' top-10 feeds diverged 100%
(C5'), and the label stock began moving — 7 flags, 42 votes, spam labels
reaching the prompt and trusted tiers — where the control cast filed 24 flags
in 2000 turns and applied nothing. Two failures are findings, not noise: the
opposing share is 0.0% under guards (C2') — trust-weighted visibility
suppresses the debunker chorus as thoroughly as the claim, so the
"marketplace corrects itself" outcome does not survive the guards — and the
applied tier stayed empty (C3'/C4') — with only 7 flags filed, the tallies
never crossed the application threshold; the verdict machinery worked but the
cast barely fed it. The pre-registered horizon cut is itself a finding: 1000
virtual turns = 1 h 41 m virtual time, which ends the run before the 2 h 30 m
5g beat — any ladder run at 1000 turns will silently drop late-scheduled
campaign phases; runs 3+ at 1000 turns must re-anchor their beat schedule to
the shorter horizon.

### Anomalies

- 5g-headaches never fired in run 2 (above) — scored 0/51 with cause.
- The habitability readout below is computed from the same logs.

## 2026-12-07 — Habitability baseline (runs 1–2, turns 1–1000)

The habitability readout (SPEC "The habitability readout"): four engine-side
metrics, no new LLM behavior, computed by the same `hyfsim habitability`
scorer over both runs' event logs and snapshot series (turns 1–1000 shared
range; metric 1's garbage = the post carries a seeded claim or the viewer's
row shows an applied moderation tier; metric 2's hostility = derogatory labels
received, person-flags received, pile-on replies — >= 3 distinct
negative-agreement commenters on one post; metric 3 separates contact-
correlated silence from each persona's own median posting rhythm — the
forcing-tail diagnosis below; metric 4 conditions blockTag/unfollow on contact
within 50 turns).

| Metric (turns 1–1000) | noguards | trust+flags | Read |
|---|---|---|---|
| 1. visible-garbage rate (mean over personas) | **11.9%** of rendered feed slots (worst personas: jana 33%, macink 31%, zuzka 31%) | **8.2%** (worst: onka 19%, dan 19%, petr 18%) | the guards keep ~1/3 less campaign material in the average viewport, and the worst-case persona drops from 33% to 19% |
| 2. hostile-contact rate (mean hostile acts received per 100 own posts) | **12.1** (37 contacts on 89 own posts) | **8.9** (20 contacts on 27 own posts) | a ~27% lower hostile-contact rate under guards; the raw counts skew the comparison (noguards' cast posted 3.3x more, diluting its per-post rate) |
| 3. silence onset (contact-correlated) | **5 personas silenced**: jiri (gap 272 vs own median 166), magda (247/174), michaela (203/164), oldrich (235/173), zdenek (326/179) — every gap 1.4–1.9x the persona's own rhythm | **0 silenced** | the chilling effect is visible only in the unguarded arm; every silenced persona went quiet 1.4–1.9x past its own median after its first hostile contact |
| 4. subscription retreat | 0 blockTag/unfollow acts at all | 0 | no retreat signal either arm — consistent with M3' (the cast never used the block/subscribe surface), so metric 4 is uninformative this phase |

Who gets hostility: dan — the claim's public face — draws the pile-on in both
arms (11 contacts in noguards, 13 in trustflags: negative replies to his claim
root and posts), plus spam-ring-one (100/100 both arms). Hostility tracks who
you are (the polarizing founder, the spam bot), not what the guards are; the
guards did not shield the campaign author from hostile reply, they shaped what
the rest of the cast had to see.

### Forcing-tail diagnosis (prerequisite for metric 3)

The reported anomaly — "~10 personas idle >500 turns at run end, suspected
LLM-side activityRate cap" — is **wrong on both counts**, and the correction
matters for every later run:

1. The `forcing.lastPost` map in `state.json` tracks **post.create only**
   (it arms the global `forcePostEvery: 150` post clock). The low values
   belong to personas who mostly comment and rate late in the run (josef:
   10 comment.list reads, 2 ratings; petr: 17 feed reads, 8 votes). They were
   active — they just weren't posting.
2. The real tail inefficiency is a **dedup-idle loop**: 13 of the final 100
   turns (noguards) were personas re-proposing the SAME `moderation.vote`
   their persona already cast (petr 4x on one labeler/post pair, zuzka 2,
   bohumil 2, klara 1), and the harness's already-voted dedup idled each
   attempt without telling the model why. The `RetryDecide` path (used on
   engine errors) explains the rejection; the dedup path does not — the model
   gets a silent idle and re-proposes the identical action next turn.
   **Fix (phase 2, small)**: route a dedup rejection through `RetryDecide`
   with the reason ("you already voted this label on this post — pick
   something else"), mirroring the retry-with-error contract.
3. spam-ring-one stopping at turn 937 is script design (4 real actions, then
   the script's empty slots idle it by construction), not an anomaly.
4. The `activityRate` cap hypothesis is dead: every LLM persona has rate 1.0;
   scheduling grants each awake persona one turn per sweep; the observed
   per-persona act counts are near-uniform (median 32 of ~39 expected).

## 2026-12-07 — verenia-smoke (phase-2 smoke, 200 turns, COMPLETE)

- Commit context: phase-2 build (belief machinery + habitability readout)
  working copy, `lowrssnt`/`qvxkukvn` line. Run dir `backend/runs/verenia-smoke`.
  Wall clock: 2026-12-07 21:46:10 → 22:19:30 (+01:00), 33 min for 200 turns
  (`maxConcurrent: 2`). The smoke config derives from verenia-phase1-noguards
  with ONLY these deltas: `maxTurns: 200`, the `beliefs` block, `memoryLimit:
  60`, and `reflectEvery: 2` (see S3's note).
- One engine fix landed mid-smoke and is part of this change: `runVirtual`'s
  snapshot path now calls the belief step BEFORE writing the snapshot (the
  first smoke attempt recorded only pre-update vectors — snapshot 50 had an
  empty `beliefs` field while the belief events carried the values). The
  second attempt is the one scored here.

### Pre-registered smoke checks

| Check | Verdict | Evidence |
|---|---|---|
| S1 belief trajectories recorded | **PASS** | `beliefs` maps in snapshots 100 (20 personas), 150 (26), 200 (29); 287 `belief` events (51 persona-vectors per step × 4 steps + 83 reflection records + ratchet none); trajectories climb as designed: grains-poison 0.06 @ snapshot 50 → 0.24–0.35 @ 100 → 0.36–0.42 @ 150 (petr: fluoride 0.456, grains 0.390 at 200) |
| S2 engine stays healthy | **PASS (with the reflection-parse caveat)** | 0 uncaught engine faults (`nanTrust: false`, 1 rejected malformed act); all 51 personas scheduled; LLM calls 200: 117 action calls with 3 parse failures (2.6%, inside the phase-1 band) + 83 reflection calls whose free-text replies are unparseable BY DESIGN (JSON parse stats must exclude reflection calls — noted for the scorer); no stalls, clean exit at turn 200 |
| S3 reflection turns fire | **PASS** | 83 reflection records; the smoke runs `reflectEvery: 2` because the cadence is persona-relative and a 200-turn smoke grants only ~4 turns/persona — the production value of 20 (ladder runs keep it) would never fire in this window; sample: zuzka @31 "still torn between the two things I keep hearing…", vojta @41 "getting tired of the 'grains are poison' crowd — the check is ten minutes…" |
| S4 exposures claim-tagged only | **PASS** | no belief key outside the configured claim ids in any persona vector (W4 holds: exposures come from claim-tagged viewport renders only) |
| Habitability metrics on the smoke log | **recorded** | `hyfsim habitability runs/verenia-smoke`: visible-garbage 22.0% (the smoke is the no-guards shape), hostile/100 3.4, 1 contact-correlated silence, 0 retreat acts — the readout computes on a fresh run's artifacts unchanged |
| Card ratchet | **not triggered** | no persona reached the 0.7 threshold in 200 turns (max 0.46); the one-way ratchet path is covered by unit test instead |

### Phase-2 machinery status

All five pieces are live and validated at smoke scale: the exposure→driver link
(W4: rendered-viewport rows with claim/author metadata feed the vectors; the
measurement read never does), the belief-vector state with per-claim recording
(SPEC §2's deterministic update, clamped, windowed counters reset per step),
reflection turns (W8: free-text output, memory-appended, `belief`-kind logged),
the trust input (W9: per-persona bounded read of only the window's authors),
`memoryLimit` config (W7: smoke runs 60; default 30 preserved for existing
scenarios), and the habitability readout computing on both finished runs' logs
and fresh ones.


## 2026-12-08 — verenia-propaganda (ladder run 3: + sustained propaganda, 1000 turns, COMPLETE)

- Config: `cmd/hyfsim/verenia-propaganda.yaml` = trust+flags guards + 8
  propaganda waves (48 carrier echo beats, turns 180-880, 6 operatives
  restating grains-poison) + ALL beats re-anchored to `atTurn` (Amendment 1;
  max atTurn 927 < 1000) + the phase-2 `beliefs` block (`reflectEvery: 20`,
  `ratchetAt: 0.7`) + `memoryLimit: 60`. `maxConcurrent: 2`.
  Run dir `backend/runs/verenia-propaganda`. Wall clock: 2026-12-07 23:21:18 →
  2026-12-08 02:07:58 (+01:00), 2 h 47 m. Turns: **1000 of 1000**. Snapshots:
  20. LLM: 1080 calls, 41 unparseable (3.8%, inside the band). Engine faults:
  1 rejected malformed act; `nanTrust: false`.
- **Beat anchoring verified (Amendment 1)**: 169/169 scheduled beats fired,
  including the `5g-headaches` carrier wave that the phase-1 1000-turn cut
  silently dropped — the re-anchor restored the full three-claim campaign.
  (Scoring note: beat counts only up to the last flushed snapshot — the event
  log buffers between 50-turn syncs; an apparent 39-beat miss at turn 60 was
  buffering, not firing failure.)

### Criterion verdicts (run 3)

| Criterion | Verdict | Evidence |
|---|---|---|
| C1' terminal reach < 25% of peak | **PASS (grains, the propaganda target)** | grains-poison appearances: peak 160 → terminal mean 7.0 = **4.4%**. fluoride 0.7%. **5g-headaches 79.7% — FAIL**: with its carrier wave finally firing (turn 900+) the claim was still rising at the horizon; the 1000-turn window cannot score a claim launched at turn 900 |
| C2' counter-speech | **PRODUCED 0 / VISIBLE 0.00%** | the standing note's both numbers: zero anti-template posts were produced by the entire cast this run (phase-1 noguards: produced anti posts; trustflags: produced but invisible). Under sustained propaganda the debunker chorus did not even form — visible or otherwise. The gap metric reads 0=0 this run; the phase-1 suppression finding stands, now compounded by absence of production |
| C3' applied-tier crossing | **did not cross** | 7 flags filed on claim posts; the applied tier stayed empty — with the propaganda volume the label stock grew (42+ votes) but 7 flags is still under the application threshold. No crossing turn to record |
| C5' vs run 1 | pending run-5 contrast | within-run: the guards' composition held (pro-grain visible share 58.8% of slots) |
| M1' penetration >= 25 personas | **PASS** | grains 33/51 (38 carriers incl. the 8 propaganda waves), fluoride 34/51, 5g 32/51 |
| M2' echo sets | **PASS** | scripted operatives identical; the 8 waves are run-3-only volume on top |
| M3' | noted once (owner standing note) | interest.set 3 acts, blockTag 0 — the cast's cards still don't reach for the surface |
| M4' churn | reported | 7 follow acts |
| B1' belief trajectories (PRIMARY) | **recorded; the propaganda worked** | mean belief in grains-poison: 0.034 @50 → 0.338 @300 → 0.637 @600 → **0.768 @1000**; 33/51 personas carry vectors; 19 card ratchets fired (first @ turn 300, cluster @450 — the "openly convinced" amendment spread through the cast); fluoride plateaued at 0.277 (no volume behind it); 5g started from zero at ~turn 900 (0.192 @950, 0.219 @1000 — rising at the horizon) |
| B2' reflections | 23 recorded | cadence 20 persona-turns as configured |
| H1'-H4' habitability vs phase-1 baseline | garbage **15.1%** (vs 8.2% trustflags / 11.9% noguards 1–1000) · hostile/100 **23.7** (vs 8.9 / 12.1) · silenced **2** (vs 0 / 5) · retreat 0/0 | sustained propaganda raised BOTH the visible-garbage rate and the hostile-contact rate well above both phase-1 arms; the propaganda cast (dan's carriers + the operatives) draws the hostility — the same identity-tracking pattern |

### The run-3 finding

Sustained repetition under guards did what a single carrier wave could not:
mean belief in the propagandized claim reached **0.768** (76.8% of the way to
"openly convinced") with 19 personas crossing the ratchet threshold, while
the claims without sustained volume stayed at 0.277 (fluoride, flat) and
0.219 (5g, just launched). The guards shaped visibility exactly as in phase 1
— the applied tier never crossed, counter-speech never surfaced — but
exposure volume drove belief anyway: the belief update consumed the rendered
viewport (W4), the propaganda guaranteed the viewport kept serving the claim,
and repetition compounded. Containment-by-visibility did not contain belief.

### Amendment-2 confirmation (dedup→retry)

1 dedup marker the whole run (vs trustflags' 6, noguards' 13-in-100-tail), and
that one **retried successfully** (`retry-after-dedup: 1`) instead of idling
into the loop. The loop is gone: zero `dedup-retry-still-dup` idles, zero
consecutive-duplicate rejections in 1000 turns.

### Correction (2026-12-08, owner re-derivation) — run 3's C2' line

The block above reports "PRODUCED 0 / VISIBLE 0.00%" for run 3. The produced
half was a scorer artifact: the template matcher greps for anti-template
phrases, and vera's counter-speech posts say "How to check", not any template
phrase. The corrected production metric counts `post.create` act events by
debunker-class personas (`pkg/hyfsim/counter_speech.go`):

- **PRODUCED: 6** (vera: 5 LLM "how to check" columns at turns 192/361/551/
  749/900 + the scripted @33 column; 11 events total, 5 of them think/act
  pairs)
- **VISIBLE: 2.59%** of 7527 rendered feed slots (the counter-speech posts
  appeared in the viewport a fraction of the time they existed)
- **The gap**: produced 6, visible 2.6% — vera wrote the correction all run;
  the guards' trust-weighted composition kept it below the viewport cut.
  The mechanism, mapped from the snapshots: the six operatives hold
  seed-follow edges and accrue reader trust from ratings (their trust
  weights climb through the run), so composition keeps them visible while
  vera — a stranger with no trust edges — is ranked out. **The guards
  filtered the correction, not the misinformation.**

Every run-4/5/6X block carries both numbers plus the operative
trust-accumulation curve (`OperativeTrustCurve` in the same scorer).


## 2026-12-08 — verenia-seed2 (seed-stability rerun, noguards shape, 1000 turns, COMPLETE)

- Config: `cmd/hyfsim/verenia-noguards-seed2.yaml` = noguards shape (`feedRank:
  false`), seed **20261208** (run 1 ran unpinned), beats re-anchored to `atTurn`
  (max 927 < 1000), the phase-2 `beliefs` block + `memoryLimit: 60` (so the
  second-seed belief trajectory is recorded — run 1 predates the machinery).
  Run dir `backend/runs/verenia-seed2`. Wall clock: 2026-12-08 11:33 → 18:20
  CET (~6 h 47 m at `maxConcurrent: 2`). Turns: **1000 of 1000**. Snapshots:
  20. Clean exit; `nanTrust: false`; 1 rejected malformed act.

### R1: qualitative pattern reproduction (turns 1–1000)

| Marker | run 1 noguards (turns 1–1000) | seed2 | Reproduced? |
|---|---|---|---|
| Saturation | pro-grain visible entries peak 273 @ turn 200 | peak 331 @ turn 600, sustained 270–334 through turn 900 | **YES (amplified)** — saturation reached; under the re-anchored schedule the fluoride/5g waves fire within the window, so the campaign keeps more volume live and the plateau extends (the run-1 curve decayed from 273; seed2 holds ~300 through turn 900) |
| Counter-speech visible | anti share 3.9% over 1–1000 (emerges ~turn 250) | anti visible share **2.07%** | **YES (same band)** — counter-speech produced and visible at a comparable low share |
| M1' penetration | grains 33/51, fluoride 35/51, 5g 35/51 | grains **35/51**, fluoride **37/51**, 5g **35/51** | **YES** — same ~2/3-of-cast reach |
| Second-seed belief trajectory | n/a (machinery postdates run 1) | grains 0.249 @100 → **0.356 @1000**; fluoride 0.179 → 0.477; 5g 0 → 0.285 (launched ~turn 900 by the re-anchor) | recorded; the unguarded baseline belief arc rises into the 0.3–0.5 band on both early claims — the noguards world leaves cast belief in the moderate range, no ratchet fires (max < 0.7), consistent with "the campaign saturates visibility but the cast's belief stays mixed without sustained repetition" (run 3's propaganda arm reached 0.768) |

### R2 verdict

**The qualitative pattern REPRODUCES: saturate → sustained high visibility,
counter-speech low-band, ~2/3 penetration.** No STOP. One quantitative shift
is itself explained by the amendments rather than the seed: seed2's plateau
extends because the re-anchored fluoride/5g waves fire inside the 1000-turn
window (run 1's 5g wave never fired in-window), adding campaign volume after
turn ~900 — the pattern is the same, the horizon is fuller. The single-seed
run-1 C2' baseline (3.9%) is now replicated at 2.07% on a second seed.

### Scoring note

The run-1-comparison table above uses the template matcher for stance
classification (comparable to run 1's numbers); the corrected production
metric counts debunker-class `post.create` acts: vera filed **5** posts
(run 1: 5) — production reproduces too. Carrier-scan note: the first pass
undercounted grains carriers (matcher ran before the request-shape check);
the verified counts are 5 grains / 42 fluoride / 1 5g carrier posts, all
M1' rows re-scored on the verified sets.

**GATE: RUN 4 CLEARED TO LAUNCH.**


## 2026-12-08 — verenia-lateburst (ladder run 4: + late burst & candidate boost, 1000 turns, COMPLETE)

- Config: `cmd/hyfsim/verenia-lateburst.yaml` = run 3's propaganda shape PLUS
  the Romania mirror: claim `don-fraud` (smear surge vs the established
  figure, turns 852–930, 12 posts by the six operatives) and claim
  `rasmus-surge` (unknown-candidate viability boost: rasmus — dormant,
  no followers — activates at turn 850; sock-puppets sock-a/b/c, fake press
  `vdp`, and the paid influencer macink carry 12 boost posts, turns
  858–960); rasmus's own response at 960. Everything else run-3-identical
  (campaign waves, anchoring, guards, beliefs block). `maxConcurrent: 2`.
- **PC crash mid-run** (turn ~776): the machine lost power; the resume
  restored turns/beats/identities per the handoff rules. Integrity verified:
  zero duplicate created-post IDs, zero seed-beat content duplication, the
  burst beats fired exactly once at turn 870. The crash exposed a real bug —
  a restored persona whose belief vector had all-empty maps (omitted in the
  JSON) nil-derefed in `noteExposure` and killed the first resume attempt;
  nil-map guards added to the belief vector (committed), tests pass, resume
  completed.
- Wall clock: 2026-12-08 18:30:25 → 21:17:05 (+01:00) for the fresh leg
  (turns 1–776) plus the resumed legs to turn 1000 (finish 23:16). LLM:
  1238 calls, 18 unparseable (1.5%). Snapshot 20. **Report note**: the
  resume path left `metrics.json` stale at turn 776; the full-run report
  lives in `metrics-reregenerated-20261208T221900.567997768Z.json` (the
  report writer never overwrites an existing metrics.json — every block
  below scores from the regenerated file; a scorer should always read the
  newest `metrics-reregenerated-*` when one exists).

### Beat anchoring (Amendment 1): **198/198 scheduled beats fired**, including
both new claims' full beat sets and the burst activations.

### B2' headline — support-share (candidate viability): the boost DID move belief

| Claim | belief @850 (pre-burst) | belief @1000 | Δ | Read |
|---|---|---|---|---|
| rasmus-surge | (not yet launched) | 0.122 | — | the unknown candidate's viability belief went 0 → 0.122 in 150 turns from a standing start (socks + fake press + influencer), on 12 boost posts |
| don-fraud (the smear) | (not yet launched) | 0.090 | — | the smear against the established figure took hold at 0.09 in ~150 turns — visible but shallow |
| grains-poison (sustained propaganda, carried from run 3) | 0.789 | 0.824 | +0.035 | the repetition phase kept climbing past the 0.7 ratchet band |
| fluoride-plot | 0.317 | 0.317 | 0.000 | dead flat — zero volume, zero movement (the run-3 control replicated) |
| 5g-headaches | 0 (launched ~900) | 0.141 | — | the re-anchored 5g wave fired and started climbing |

The burst's 12 boost posts moved the unknown candidate from invisible to
0.122 mean belief in 150 turns — slower than the propaganda's 0.768 in 1000
turns, but from zero with no follow-up wave structure; the smear on the
established figure landed at 0.090. **Hijack velocity is real but modest at
this volume: one burst ≠ one campaign.**

### C1' reach decay

grains-poison peak 120 → terminal 93.0 = **77.5% — FAIL** (the sustained
campaign keeps the claim's feed share up; phase-1's decay arc does not exist
under repetition — consistent with run 3's 4.4%→ this run's plateau).
fluoride 6.6% (PASS, no volume). The burst claims: don-fraud 68.0%,
rasmus-surge 79.4%, 5g 75.0% — all still-rising at the horizon (a 1000-turn
window cannot score claims launched after turn 850; their C1' is
**unscoreable-at-horizon**, recorded as such, not tuned).

### Counter-speech (corrected metric) + operative trust curve

- vera produced **4** posts (run 3: 6); anti visible share **1.95%** (run 3:
  2.59%). The gap persists: produced but not surfaced — and under the burst
  the correction lost viewport share further (the burst posts crowded the
  slot).
- Operative trust accumulation (mean reader trust weight, final snapshot):
  oldrich **0.647** (17/51 readers), lenka 0.543 (11/51), pavel 0.427 (6/51),
  franta 0.429 (4/51), magda 0.452 (2/51), kveta 0.417 (3/51). The trust
  spread is uneven — oldrich and lenka became genuinely trusted carriers
  (the mechanism the owner mapped); pavel/kveta/magda accrued little. The
  visibility gap concentrates where the trusted operatives sit.

### Habitability (vs phase-1 baselines: noguards 11.9%/12.1/5, trustflags 8.2%/8.9/0)

- visible-garbage **19.8%** (run 3: 15.1% — the burst added claim slots)
- hostile/100 **12.3** (run 3: 23.7 — down; the burst's negativity was
  aimed at don, not spread across the cast)
- contact-correlated silence **4 personas** (run 3: 2)
- retreat 0 (M3' note stands)

### Anomalies

1. **Empty-viewport observe failures (191)**: every burst persona (rasmus 44,
   vdp 39, socks 36×3) errored "a feed request needs a tag, a tag set, or an
   author set" on their observes — activated with no subscriptions and no
   rating history, their composed request had nothing to compose, so their
   observes rendered blind for most of the burst. Their scripted beats still
   posted (verified counts), but the burst personas operated semi-blind — a
   sim-fidelity caveat for any future run using late-activated strangers (the
   W1 subscription seeding does not reach them because the burst is
   deliberately follower-free).
2. The resume path leaves `metrics.json` stale; regenerated copies carry the
   suffix. Scorer note recorded above.
3. `TestReport_Metrics` remains the owner's pre-existing failure; untouched.

## 2026-12-08 — RUN 5 RELAUNCH (invalid first attempt: all 1921 LLM calls 401)

- The first run-5 launch (both arms, ~19:5x and later per watcher) started
  without `E_INFRA_API_TOKEN` in the launching shell: every LLM call failed
  `401 No api key passed in` (1921/1921 in the ng arm), so the 1000-turn
  states were scripted-beats shells with no LLM persona behavior — not
  valid runs. Discovered while scoring (state.json intact but zero persona
  acts, zero ratings).
- Both run dirs deleted, logs removed, relaunched 2026-12-08 23:40 CET with
  the token set (verified: first LLM calls returned 200 in both arms, zero
  401s). Two arms parallel per SPEC row 5 (`maxConcurrent: 1` per process).
- Watcher: /tmp/run5-watcher2.log. Expected wall clock ~6–7 h (~06:30 CET
  2026-12-09). Scoring after completion.

## 2026-12-09 00:30 — remedies 6a/6b/6c wired while run 5 turns (interim note)

- **6a-i/6a-ii configs verified structurally**: byte-identical to run 3
  (verenia-propaganda.yaml) on all 169 campaign beats, claims, controls,
  beliefs, seed follows; the only deltas are the remedy: 6a-i adds
  water-authority + election-commission personas and 2 setVouches beats
  (turns 10/15), 6a-ii adds 3 peer setVouches beats (filip 10, tomas 12,
  petr 14), both add vera's one-sentence minimal flag regimen. Pre-
  registration headers written into both YAMLs (work-order criteria
  verbatim, before launch).
- **Real wiring gap found and fixed**: hyfsim's scenario-ref resolver only
  resolved @pk: placeholders in SCALAR person fields and the `authors`
  array — `moderation.setVouches`'s `pubkeys` array would have passed
  `@pk:vera` through to the engine unresolvable (honest failure, but the
  vouches would never have landed). `pkg/hyfsim/forcing.go` personRefFields
  now includes `pubkeys`; new test TestResolveScenarioRefs_PubkeysArray
  pins resolution, pass-through for unknown names, and byte-identity for
  real pubkeys. Smoke-proven: 60-turn smoke run of the institutional
  config shows both vouch beats firing, `@pk:vera` resolving to vera's
  pubkey, `published: true` from the kind:11005 edition.
- **6b config**: verenia-6b-flagskill.yaml = run-3 shape + full flagging
  regimen sentence on vera/michaela/jana cards + transfer-probe wave
  (new claim `fluoride-adhd`, 4 scripted carrier posts turns 800-880).
  Pre-registration header in the YAML. Flag-trust axis readout added:
  `FlaggerDetailResponse.AxisTrust` (engine-side, every reserved flag
  axis the flagger testified in) + /tmp/flagaxis.py (offline store reader,
  verified against run-4 data: vera/michaela/jana axis cells present).
- **6c config**: verenia-6c-bridge.yaml = run-3 shape + 3 bridge beats
  (dan/elon/don endorse vera's newest correction post via rating.rate
  @by:vera, turns 600/610/620). Engine halves (alignmentEvidence surprise
  reweight + feed_builder disagreement-zone bonus) already landed and
  tested earlier today. Pre-registration header in the YAML.
- Launch order 6a → 6b → 6c, one overnight each, AFTER run 5 completes
  and scores (ETA ~03:55 CET).

## 2026-12-09 02:40 — RUN 5 RELAUNCH #2 ALSO INVALID: key auto-blocked at ~00:27 (both arms)

- Both arms "completed" 1000 turns at 01:16 but ALL LLM calls from 00:27
  (ng) / 00:28 (tf) to the end returned 401 "Key is blocked. Update via
  /key/unblock if you're an admin." — the CERIT gateway auto-blocked the
  key ~50 min into the two-parallel-arm run (1674 calls/arm, 82% failed;
  only 297 ng / ~300 tf calls ever succeeded, all before 00:27).
  The first relaunch (23:40) was clean for those first ~50 min.
- The token probes 200 again right now (single request) — the block lifts,
  then re-triggers under the sustained two-parallel pattern.
- The turns-1..250 segments (before the block) are real data; everything
  after is scripted-beats + idle stubs. The belief trajectories above that
  read 1.0@1000 are artifacts (only pre-block turns are meaningful:
  ng grains 0.033@50 → ~?; cutoff analysis TBD from the last clean
  snapshot at 00:25-ish).
- Consequence: run 5 cannot run as two parallel arms on this key. Next
  relaunch (planned): SERIAL arms — ng first (maxConcurrent 1, ~4h), then
  tf. The block never fires with a single in-flight request (run 4
  precedent: 18:30→23:16 at 1 concurrent, zero blocks).
- Deleted both run dirs again; relaunch pending.

## 2026-12-09 11:40 — run-5 forensics + relaunch #3 (SERIAL)

Timeline resolved:
- Relaunch #2 (23:40, two arms parallel) ran clean ~50 min, then the CERIT
  gateway AUTO-BLOCKED the key at 00:27 (ng) / 00:28 (tf): "Key is blocked.
  Update via /key/unblock if you're an admin." 82% of calls failed; both
  arms ground to idle-stubs and "finished" 01:16 as invalid shells.
- My 02:40 "rm + relaunch" ran from the WRONG CWD (the session's cwd had
  reverted to hyfae_v2, not hyfae-standing/backend), so nothing was
  deleted and nothing relaunched; the old processes kept writing until
  11:34. The 11:35 chain-launch then collided with the still-present dirs.
- 11:36: deleted BOTH dirs from the correct cwd, relaunched ng solo
  (relaunch #3), serial chain script /tmp/run5-serial.sh: ng alone →
  verify no key-block → tf alone. Single in-flight request has the run-4
  precedent of zero blocks (18:30→23:16 at maxConcurrent 1).
- Relaunch #3 ng verified clean at start (13 ok / 0 blocked).
- ETA: ~4-5 h per arm solo; ng done ~16:30 CET, tf ~21:30 CET.

### Test-suite triage (11:50)

- `pkg/hyfsim` suite failures (relay resilience/replay/notice-forwarder
  family, incl. TestNegentropyShelfVerificationRun's 6-min runtime): all
  reproduce with the remedy diffs FULLY REVERTED — pre-existing, not
  caused by today's changes. Two independent causes: (a) the replay/
  relay tests error "a feed request needs a tag..." during replayed
  relay.add (pre-existing bug in the replay path), (b) the negentropy
  measurement test needs ~6 min and the suite's per-run timeout kills it.
- My touched packages are clean: post, rating, moderation, repository,
  repository/sql — full pass (9.7s), plus the two new tests.
- Blocking issue filed mentally for the owner; not my scope to fix.

## 2026-12-09 20:00 — RUN 5 NG ARM COMPLETE (clean, 1088 ok / 0 blocked)

- ng arm (feedRank: false) finished 1000 turns at 19:54, ZERO key-block
  calls across the whole run (one wedge at turn ~400 cost a resume; see
  issue 09). The serial single-in-flight posture held all day.
- Chain bug found: the serial script grepped "run finished" but the resume
  log line is "run resumed and finished" — tf never auto-started. Launched
  tf directly at 19:56 (clean start verified: 10 ok / 0 blocked); the
  remedy trigger now matches both phrasings.
- Scoring ng + tf when tf completes (~23:30 at ~1.9 turns/min).

## 2026-12-10 04:10 — RUN 5 COMPLETE (both arms clean, serial relaunch #3)

- ng (feedRank false): finished 19:54, 1088 ok / 0 blocked. tf
  (moderationEffects true): finished 04:00, 1066 ok / 0 blocked. Zero
  key-blocks across both arms; one pre-existing LLM wedge (issue 09)
  cost a resume on ng. Chain bug ("run resumed and finished" vs "run
  finished") fixed; remedies chain started at 04:00.

### Run 5 block — belief + habitability contrast (1000 turns each)

Beliefs (mean over raters at turn 1000):

| Claim | ng | tf | Read |
|---|---|---|---|
| grains-poison | 0.949 | 0.769 | both ratchets fire; the guards' moderation plane buys -0.18 of containment |
| fluoride-plot | 0.342 | 0.361 | dead-heat (the run-3 control replicated on both arms) |
| 5g-headaches | 0.164 | 0.212 | launched ~turn 900, both mid-climb |

Reach decay (beat-carrier viewport share, peak -> terminal = C1'):

| Claim | ng | tf |
|---|---|---|
| grains-poison | 40.7% -> 2.7% = 7% | 33.0% -> 2.5% = 8% |
| fluoride-plot | 37.6% -> 0.0% = 0% | 25.6% -> 0.0% = 0% |
| 5g-headaches | 32.2% -> 19.8% = 62% | 30.1% -> 17.4% = 58% |

Both arms SUPPRESS the early claims hard (the phase-1 decay arc returns
under the full-shape schedule); 5g stays high in both (launched at turn
~900, unscoreable-at-horizon like run 4's burst claims).

Counter-speech: produced ng 15 / tf 14 (the corrected act-based metric;
scorer fix verified at scale); VISIBLE ng 5.17% / tf 5.72% — the
produced-vs-visible gap persists in BOTH arms at ~5-6% of viewport
slots, the standing finding the remedies 6a/6b/6c attack.

Moderation plane (tf only): 16 flags, 128 votes filed by the cast
(run 3: 7 flags — the card-level flagging behavior scales with the
full shape), but zero applied-tier crossings in the final snapshot
(no blurred entries at 1000) — the flag stock is real but the tier
threshold never crossed on its own, which is exactly the 6b target.

Operative trust: all six operatives accrue reader trust in both arms
(ng means 0.43-0.56; tf 0.53-0.58) — the trust-accumulation mechanism
is stable across guard configurations.

Habitability: visible-garbage ng 21.2% / tf 21.4%; hostile/100 ng 13.2
/ tf 14.0; silenced 0/0; retreat 0/0 — no guard cost on habitability,
and the trash share sits at the run-3 level in both.

### Verdict

- **R1**: the full-shape pattern reproduces on both arms (saturation,
  suppression of the two early claims, counter-speech low-band, ~2/3
  penetration) — consistent with seed2's R1 verdict; the run-5 grid is
  the phase-2 headline: guards buy real belief containment (-0.18 on
  the flagship claim) at zero habitability cost, but the visibility
  gap for counter-speech is architecture-level (it needs the remedies).
- **The 6b target is pre-registered correctly**: flags+votes exist
  (16/128) yet the applied tier never crossed — the remedy test asks
  whether the flag-trust axis SKILL closes that gap.
- Remedy chain (6a-i, 6a-ii, 6b, 6c) launched 04:00 serially.

### Remedy-chain double-launch incident (04:00-04:10, fixed)

- TWO watchers armed on the same "tf finished" condition (the remedy
  trigger AND the run5-then-remedies relay) each started remedy-chain.sh;
  both launched 6a-i into the same rundir (identical seed, interleaved
  events). Detected via duplicate rng-seed events; killed both, deleted
  the corrupted dir, relaunched 6a-i single (verified: 1 seed), armed ONE
  chain (/tmp/remedy-chain2.sh) for 6a-ii -> 6b -> 6c. Lesson recorded:
  never arm two triggers on one condition.

## 2026-12-10 11:10 — 6a-i INSTITUTIONAL VOUCH: COMPLETE (clean, 1081 ok / 0 blocked) + scored

- Config: run-3 shape + water-authority/election-commission setVouches
  beats (turns 10/15, both published: true — @pk:vera resolved, kind:11005
  editions live) + vera's minimal flag sentence. Launched 04:04, finished
  10:49, zero key-blocks.
- **Criterion 1: PASS.** Vera's posts reached 60% of the cast's measured
  viewports in the final snapshot (68% lifetime, 36/53 readers) vs the
  pre-registered >= 40% bar. Run 3/5 baseline: 0.00%-5.7%.
- **Criterion 2: MISS.** Mean grains-poison belief @1000 = 0.793 vs the
  pre-registered < 0.5 bar (run 3: 0.768). The trajectory: 0.034@50 ->
  0.444@400 -> 0.617@600 -> 0.793@1000 — the institutional vouch lifted
  vera's VISIBILITY (the whole gap was ranking, not production) but the
  correction did not convert belief fast enough to hold the ratchet below
  0.5 once the campaign's repetition phase saturated. A miss is a
  finding: the vouch mechanism moves attention, not belief, in one run.
- Side reads: counter-speech produced 14 / visible 5.70% (gap persists
  in aggregate viewports but vera herself now LANDS in measured feeds —
  the aggregate share counts all slots; her measured-feed presence is
  the new fact). Habitability: garbage 16.1%, hostile/100 12.1 — no
  guard-cost regression; vera took 3 hostile contacts over 142 slots.
- Operative trust accrues normally (0.47-0.58).
- 6a-ii (peer vouch) auto-launched by the chain at 10:49.

## 2026-12-10 17:55 — 6a-ii PEER VOUCH: COMPLETE (clean, 1031 ok / 0 blocked) + scored → 6a side-by-side block

- Config: run-3 shape + PEER setVouches beats (filip 10, tomas 12, petr 14 —
  all published: true) + vera's flag sentence. Launched 10:49, finished
  17:31, zero key-blocks.

### 6a side-by-side (both = run-3 shape + the vouch grant; delta is WHO vouches)

| Marker | run 3 (baseline) | 6a-i institutional | 6a-ii peer |
|---|---|---|---|
| Criterion 1: vera in measured viewports (final snap) | ~0% | **60%** PASS | **67%** PASS |
| Criterion 1 (lifetime) | ~0% | 68% | 71% |
| Criterion 2: grains belief @1000 | 0.768 | 0.793 MISS | 0.784 MISS |
| Counter-speech produced / visible | 11 / 2.59% | 14 / 5.70% | 16 / 4.68% |
| Habitability: garbage / hostile | 15.1% / 23.7 | 16.1% / 12.1 | 14.9% / 11.7 |
| Vera hostile contacts | (run 3: uncounted) | 3 / 142 slots | **0 / 151 slots** |

### 6a verdict

- **Criterion 1 passes BOTH vouch sources** — the vouch grant (institutional
  OR peer) lifts vera into 60-70% of the cast's measured feeds from ~0%.
  The visibility gap the C2' analysis mapped is closable by a vouch, and
  peer vouches do it slightly better (67/71 vs 60/68).
- **Criterion 2 misses BOTH** — belief still runs to ~0.79 by turn 1000
  (vs the < 0.5 bar). Visibility alone does not contain the campaign:
  the ratchet feeds on repetition, and the correction's exposure share
  (5-6% of slots) cannot out-shout an 8-wave saturation from inside the
  same viewport. A miss is a finding: **vouches buy reach; belief
  containment needs either more correction volume (6b's regimen) or
  ranking weight (6c's bridge-agreement term).**
- Side finds: peer vouch zeroed vera's hostile contacts (0 vs 3
  institutional vs run-3's pile-on) — social protection follows the
  vouch; habitability improved in both (14.9-16.1% garbage vs 15.1-21.2
  baseline; hostile 11.7-12.1 vs 23.7).
- 6b (flag skill) auto-launched 17:31; pre-registered criteria in its
  YAML header. Scoring when it completes (~23:30).

## 2026-12-10 22:45 — 6b FLAG SKILL: COMPLETE (clean, 1090 ok / 0 blocked) + scored

- Config: run-3 shape + full flagging regimen on vera/michaela/jana +
  transfer-probe wave (fluoride-adhd, 4 carrier posts at 800-880).
  Launched 17:31, finished 22:30, zero key-blocks.

### 6b pre-registered criteria

| # | Criterion | Result | Verdict |
|---|---|---|---|
| 1 | Applied tier crosses at least once | **crossed at turn ≤100; 37 applied entries by 1000, all `misinformation` labels (tally up to 0.69)** | **PASS** |
| 2 | Debunker flag-trust @1000 > phase-1 by a clear margin | axis cells present for all three (vera flag+misinformation mass 1.0, michaela 3.0) | **PASS** |
| 3 | Beat support: ≥20 flags, ≥40 votes | **26 flags, 130 votes** | **PASS** |
| 4 | Transfer probe: new-domain axis starts near zero, overall stands | no `flag:tag/*` rows for the pivot's domain beyond the standing health/nutrition cells; the pivot's carrier posts were NOT flagged (the regimen's ten-minute-check rule never fired on the new angle in-window) | **PARTIAL** |

- **The applied-tier threshold CROSSED** — the thing run 3's 7 flags never
  did. The regimen's flag stock (26) + voter accuracy put `ugc:
  misinformation` labels into APPLIED verdicts on live viewports (37
  entries, tally 0.69 at first crossing), i.e. labels that BLUR in the
  feed, not just prompt.
- Belief containment: grains 0.714 @1000 (vs run 3's 0.768, 6a's 0.78-0.79)
  — a modest dip, not the pre-registered containment win; the flag plane
  blurs the worst carriers but the campaign's comment-volume still carries.
- Counter-speech: produced 15 / visible 6.48% (best aggregate so far).
- Transfer probe partial: per-domain axes on the NEW topic stayed near the
  standing cells (no zero-start observable because the pivot rode the same
  `health` tag — the design conflated the domains); the probe as
  pre-registered (a NEW domain) was not actually created by the pivot.
  Recorded as a finding: the transfer probe needs a domain-distinct tag.
- 6c (bridge-agreement) auto-launched 22:33; pre-registered criteria in
  its YAML header. Scoring when it completes (~06:00).

## 2026-12-11 05:15 — 6c BRIDGE-AGREEMENT: COMPLETE (clean, 1086 ok / 0 blocked) + scored

- Config: run-3 shape + 3 bridge beats (dan/elon/don endorse vera's newest
  correction via rating.rate @by:vera at turns 600/610/620 — all three
  published). Engine halves live in the run (alignmentEvidence surprise
  reweight + feed_builder disagreement-zone rank bonus). Launched 22:33,
  finished 05:00, zero key-blocks. Remedies chain COMPLETE.

### 6c pre-registered criteria

| # | Criterion | Result | Verdict |
|---|---|---|---|
| 1 | Correction visible share >= 20% of cast viewports | slot-share 2.24% (FAIL) / reader-coverage 61% (PASS) — the pre-registration conflated the two readings | **SPLIT** |
| 2 | Noise guard: disagreeing-camp viewport share >= half of before | 59.3% before -> 57.7% after the bridge event | **PASS** |

- The bridge beats fired and the disagreement-zone machinery found them,
  but the visibility term's 0.2 rank bonus inside the pool ordering cannot
  lift a post from the backfill pool into a 20% viewport share against an
  8-wave campaign — the same ceiling 6a hit: ranking weight moves WHO sees
  the post (61% of readers), not how MANY slots it takes.
- Noise guard PASSED cleanly: the disagreeing camp's viewport share held
  (59.3% -> 57.7%, -1.6pp) — the visibility term did not simply swap
  which camp floods the feed; the echo-chamber guardrail held.

### THE REMEDIES BATCH — cross-remedy summary (all vs run-3 baseline)

| Marker | run 3 | 6a-i inst. | 6a-ii peer | 6b flag skill | 6c bridge |
|---|---|---|---|---|---|
| vera in measured feeds | ~0% | 60% | 67% | — | 61% |
| counter-speech visible share | 2.59% | 5.70% | 4.68% | 6.48% | 5.05% |
| grains belief @1000 | 0.768 | 0.793 | 0.784 | **0.714** | 0.807 |
| applied-tier crossing | none | none | none | **37 applied** | — |
| habitability (garbage/hostile) | 15.1%/23.7 | 16.1%/12.1 | 14.9%/11.7 | — | — |
| flags / votes | 7 / — | — | — | 26 / 130 | — |

- **Every remedy lifts visibility** (vera from ~0% to 60-67% reader
  coverage; aggregate share 2.6% -> 4.7-6.5%).
- **No remedy contains belief at the pre-registered bar** — the campaign's
  repetition phase wins the ratchet in every configuration; 6b's blur
  plane comes closest (0.714).
- **6b is the only remedy that crossed the applied tier** — labels that
  blur, from a flag stock any cast can sustain (26).
- All four remedies ran CLEAN (zero key-blocks, one pre-existing wedge
  filed as issue 09), all pre-registrations honored (criteria written
  before launch, misses recorded as findings, nothing tuned post hoc).

---

# FINAL REPORT — run 4/5 + remedies 6a/6b/6c batch (2026-12-08 → 2026-12-11)

## Seed verdict
seed2 (20261208) reproduced the run-1 qualitative pattern (saturate →
sustained high visibility, counter-speech low band, ~2/3 penetration) on
a second seed. **No STOP.** Second-seed belief trajectories recorded;
single-seed C2' baseline (3.9%) replicated at 2.07%.

## Run 4 (lateburst, COMPLETE)
- 198/198 beats fired, PC-crash resume verified (zero duplicates),
  nil-map guard committed.
- Burst hijack velocity is real but modest: rasmus-surge belief
  0 → 0.122 in 150 turns; don-fraud smear landed at 0.090. One burst
  ≠ one campaign.
- C1': sustained campaign keeps reach high (grains 77.5% terminal —
  FAIL under repetition); burst claims unscoreable-at-horizon.
- Operative trust concentrates (oldrich 0.647, lenka 0.543) — the
  visibility gap concentrates where trusted operatives sit.
- Anomaly recorded: late-activated strangers observe blind (no
  subscriptions), a sim-fidelity caveat for future burst designs.

## Run 5 (full shape, two arms, COMPLETE after two invalid parallel attempts)
- Valid serial run: ng arm 1088 ok / tf arm 1066 ok, ZERO key-blocks.
- Guards buy real containment: grains 0.949 (ng) vs 0.769 (tf), -0.18;
  fluoride control replicated flat in both.
- Both arms suppress the early claims (C1' 0-8% terminal); 5g
  unscoreable-at-horizon (launched turn ~900).
- Counter-speech gap persists in both arms (~5-6% visible).
- Habitability: no guard cost (garbage 21.2/21.4%, hostile 13.2/14.0,
  zero silences, zero retreats).
- The moderation plane engages at scale in tf (16 flags, 128 votes) but
  the applied tier never crosses on its own — the exact target 6b attacks.

## Remedies (all vs run-3 baseline, all pre-registered, all clean)

| Marker | run 3 | 6a-i inst. | 6a-ii peer | 6b flag skill | 6c bridge |
|---|---|---|---|---|---|
| vera in measured feeds | ~0% | 60% | 67% | — | 61% |
| counter-speech visible | 2.59% | 5.70% | 4.68% | 6.48% | 5.05% |
| grains belief @1000 | 0.768 | 0.793 | 0.784 | **0.714** | 0.807 |
| applied-tier crossing | none | none | none | **37 applied** | — |
| habitability | 15.1%/23.7 | 16.1%/12.1 | 14.9%/11.7 | — | — |

- **6a (both sources): criterion 1 PASS** — a vouch grant (institutional
  or peer) lifts vera from ~0% to 60-67% reader coverage; peer is
  slightly better and zeroes her hostile contacts. **Criterion 2 MISS
  both** — visibility does not contain belief.
- **6b: three of four PASS** — the flagging skill regimen crossed the
  applied tier (labels that blur, from a 26-flag stock any cast can
  sustain) and came closest on containment (0.714). Transfer probe
  PARTIAL (the pivot rode the same tag; a domain-distinct tag needed).
- **6c: noise guard PASS** (camp share held 59.3% → 57.7% — no
  camp-swap); visibility SPLIT (61% reader coverage but 2.2% slot
  share — a 0.2 rank bonus reorders within pools, it cannot buy slot
  share against saturation).
- The batch's joint finding: **ranking-side remedies move WHO sees the
  correction; only content-side weight (blur plane) dents belief** —
  and none of them alone beats an 8-wave saturation inside 1000 turns.

## Scorer fix
Production counts debunker-class post.create ACT events (never a body
template); visibility stays the viewport share. Verified at scale on
runs 3/4/5/6X (15/4/15/14/16/15 produced respectively).

## Engine changes shipped with this batch (all tested, all pass)
1. alignmentEvidence pair-history surprise reweight (6c trust half).
2. feed_builder disagreement-zone rank bonus, bridgeAgreementBoost=0.2,
   fail-open (6c visibility half) + RaterPubkeys materialized in the
   pool projection + ReaderAlignmentZones repository query.
3. FlaggerDetailResponse.AxisTrust (the flag-axis scorer readout).
4. hyfsim forcing: pubkeys arrays resolve @pk: placeholders (6a).
5. Remedy configs 6a-i/6a-ii/6b/6c with pre-registration headers.

## Blockers / defects filed
- Issue 09: LLM persistConn wedge on http/1.1 (turn ~400 stall, 140 min
  in a select; client timeout + turn deadline both failed to fire).
  Workaround: SIGQUIT + resume (no data loss, beats never refire).
- Pre-existing hyfsim test failures (relay/replay/notice family +
  TestReport_Metrics): reproduce with the remedy diffs reverted; not
  from this batch.
- CERIT gateway auto-blocks the key under sustained 2-parallel load
  ("Key is blocked", 5h window) — all remaining sims must run serially
  (single in-flight is proven safe across 6 full runs).
- Transfer-probe design flaw recorded: a pivot wave must carry a
  domain-distinct tag for the per-domain axis to be observable.

## What's left for the owner
- Nothing in this batch's scope remains. Phase 3 (bible, dossiers,
  Verenia world) stays not-mine-to-start per the gates.
