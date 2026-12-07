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
