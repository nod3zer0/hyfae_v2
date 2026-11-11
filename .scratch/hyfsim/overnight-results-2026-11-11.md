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
