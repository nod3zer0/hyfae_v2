# Evaluation and evidence

This page maps evidence to the claims it can support. It intentionally keeps
**implementation tests**, **runtime demonstrations**, and **social-simulation
outcomes** separate. A green unit suite does not prove human social effects;
a simulator belief value is not a measured human belief.

## Evidence layers

| Layer | Command or artifact | What it establishes | What it does not establish |
|---|---|---|---|
| Native Go suite | `cd backend && go test -tags sqlite_fts5 -p 1 ./...` | Module, repository, network, crypto, and simulator-harness behavior | Public-relay availability or UI rendering |
| API/schema/architecture gates | Tests listed in [testing.md](testing.md#contract-and-documentation-gates) | Generated API/ERD freshness, frontend operation conformance, diagram source anchors | Semantic truth of all hand-written prose |
| Node-WASM suite | `make -C backend wasmtest` | JS-specific engine twins under the Go WASM runtime | Real OPFS, browser workers, browser networking, or pixels |
| Flutter unit/widget suite | `cd frontend && flutter test` | Providers, widgets, contracts, localization, design tokens | Every real engine/platform integration |
| Rendered Linux scenarios | `cd frontend && flutter test integration_test -d linux` | Real-engine demo operations and rasterized desktop UI | iOS behavior or a signed, updateable Android release |
| Chromium E2E | [../tool/e2e/README.md](../tool/e2e/README.md) | Built web app through real pages, OPFS/IndexedDB, local relays, media flows | Cross-browser behavior or public-internet reliability |
| hyfsim campaigns | `backend/runs/`, [hyfsim.md](hyfsim.md) | Mechanism-level outcomes in repeatable scenario definitions | Human studies, statistical generality, production scale |
| Stamped builds | `make testbuild`, `tool/verify_stamp.sh` | Artifact/source identity | Artifact correctness or device support |

The dated [final submission sweep](../.scratch/final-submission-sweep/map.md)
records the last broad manual verification pass. It is historical evidence
for that change, not a promise that every later revision remains green.

## Simulation method

`hyfsim` drives real engine instances through the same `engine.Handle` path
used by clients. Personas may be deterministic scripts or LLM-driven agents;
scenario beats schedule campaigns and faults. Reports, snapshots, traces,
configuration copies, and provenance are preserved under `backend/runs/`.

The Verenia experiments compare configurations such as:

- **NG (no guards):** `controls.feedRank: false`, disabling the trust-weighted
  feed-ranking path for the scenario.
- **TF (trust + flags):** `controls.moderationEffects: true`, enabling
  moderation effects alongside the default trust-aware composition.

The scenario's **belief** value is a synthetic exposure/trust/repetition
formula with an optional one-way card ratchet. LLM reflections provide
additional text, not an independent human measurement. Hostile-contact rates
use authored-post count as a visibility proxy, not measured feed impressions.
Most experiments are single runs per arm over 1,000 virtual turns; a second
seed replicated one baseline's qualitative pattern, not every treatment.
Results below are therefore mechanism probes, not statistical estimates.

Pre-registration and full scoring narrative:

- [Verenia design and criteria](../.scratch/hyfsim/verenia/SPEC.md)
- [Dated results log](../.scratch/hyfsim/overnight-results-2026-11-11.md)

## Principal findings

### 1. Early two-arm contrast: reach fell, counter-speech did not improve

The phase-1 comparison uses the shared turns 1–1,000 from
`verenia-noguards` and `verenia-trustflags`.

| Measure | NG | TF | Reading |
|---|---:|---:|---|
| Organic pro-grain terminal reach / peak | 44.7% | 10.9% | The TF run met the pre-registered <25% reach-decay bar; NG did not |
| Counter-speech share of visible entries | 3.9% | 0.0% | Both missed the 0.33 diversity target; TF also hid the correction |
| Distinct applied `(post, value)` sets | 1 | 2 | Both missed the target of 20 |
| Mean cross-arm top-10 divergence | — | 100% | The arms produced materially different viewports |

### 2. Sustained propaganda defeated visibility-only containment

In `verenia-propaganda`, eight repeated campaign waves drove mean synthetic
belief in `grains-poison` from 0.034 at turn 50 to **0.768 at turn 1,000**;
19 persona card ratchets fired. Counter-speech was produced, but the corrected
scorer measured only **2.59% visible share**. Seven flags did not cross the
applied-moderation tier. The result contradicts any simple claim that trust-
weighted visibility alone contains a sustained influence campaign.

Primary artifacts: [configuration](../backend/cmd/hyfsim/verenia-propaganda.yaml),
[report](../backend/runs/verenia-propaganda/report.md).

### 3. Full-shape pair: a belief difference with no habitability improvement

The valid serial run-5 pair is `verenia-full-ng` and `verenia-full-tf`, each
1,000 turns. Earlier parallel attempts were excluded after authentication
failures left scripted shells without genuine language-model behavior.

| Measure at turn 1,000 | NG | TF |
|---|---:|---:|
| Mean `grains-poison` belief | 0.949 | 0.769 |
| Mean `fluoride-plot` belief | 0.342 | 0.361 |
| Mean `5g-headaches` belief (late launch) | 0.164 | 0.212 |
| Counter-speech visible share | 5.17% | 5.72% |
| Visible-garbage rate | 21.2% | 21.4% |
| Hostile contacts per 100 authored posts | 13.2 | 14.0 |
| Contact-correlated silences / retreats | 0 / 0 | 0 / 0 |
| Flags / votes | — | 16 / 128 |
| Applied-tier crossings in final snapshot | — | 0 |

The 0.18 lower flagship-claim belief in TF is one paired-run observation, not
a general treatment estimate. The late 5G claim was still rising and cannot be
scored as terminal suppression.

Primary artifacts: [NG report](../backend/runs/verenia-full-ng/report.md),
[TF report](../backend/runs/verenia-full-tf/report.md), and their adjacent
`run.yaml`, `metrics.json`, `trace.json`, and `provenance.jsonl` files.

### 4. Remedies improved some visibility metrics but missed the belief bar

The remedy runs used the run-3 propaganda shape and pre-registered criteria.

| Marker | Run 3 baseline | Institutional vouch (6a-i) | Peer vouch (6a-ii) | Flag skill (6b) | Bridge agreement (6c) |
|---|---:|---:|---:|---:|---:|
| Correction author in measured reader feeds | ~0% | 60% | 67% | — | 61% |
| Counter-speech visible share | 2.59% | 5.70% | 4.68% | 6.48% | 5.05% |
| Mean grains belief at turn 1,000 | 0.768 | 0.793 | 0.784 | **0.714** | 0.807 |
| Applied-tier crossings | none | none | none | **37** | — |

No remedy met the pre-registered belief-containment target. Flag skill was
the only remedy that crossed the applied/blur tier. Bridge agreement met its
noise guard (59.3% → 57.7% disagreeing-camp share) but not a 20% slot-share
target; its 61% reader-coverage result measures a different quantity.

The defensible joint finding is narrow: ranking-side remedies changed **who
saw the correction**, while only the content-side flag/blur plane reduced the
synthetic belief metric relative to its baseline—and still did not beat the
campaign within the run horizon.

### 5. Late bursts moved the synthetic metric modestly

In `verenia-lateburst`, a 12-post unknown-candidate boost moved mean candidate
viability belief from zero to **0.122** in 150 turns; the accompanying smear
reached **0.090**. The sustained `grains-poison` campaign reached **0.824**.
The report's own interpretation stands: one burst is not one sustained
campaign. Late-activated strangers also lacked subscriptions and observed
many feeds “blind,” which is a simulator-fidelity limitation.

## Performance and scale observations

These are single recorded profiles, not benchmark distributions:

- A delayed-feed Chromium profile with 300 seeded posts and 100 ms relay
  delay rendered 30 visible posts over 324 frames: p50 16.7 ms, p95/p99
  16.8 ms, with one 50.1 ms frame and one 58 ms long task.
- An isolated world-scale gate held 1,002 authors, 100 tags, 100 ledger
  scopes, and 100 health rows and passed in 63.72 s. An earlier sharded run
  missed nine want publications inside its 60 s drain under load.

Neither establishes production-scale performance, mobile performance, or a
stable service-level objective.

## Reproduce the evidence

Start with the short scripted simulator, which needs no LLM credential:

```sh
cd backend
go run -tags sqlite_fts5 ./cmd/hyfsim run cmd/hyfsim/example.yaml --rundir runs/reviewer-smoke
go test -tags sqlite_fts5 -p 1 ./pkg/hyfsim/
```

The flagship runs require an external OpenAI-compatible model and credentials,
hours of wall time, and substantially more disk than the short example. Blank
`baseUrl` and `apiKeyEnv` fields in the checked-in YAML resolve to
`https://llm.ai.e-infra.cz/v1` and `E_INFRA_API_TOKEN`; edit the configuration
for another provider. Use new output directories; never overwrite the
preserved evidence:

```sh
cd backend
E_INFRA_API_TOKEN=... go run -tags sqlite_fts5 ./cmd/hyfsim \
  run cmd/hyfsim/verenia-full-noguards.yaml --rundir runs/reviewer-ng
E_INFRA_API_TOKEN=... go run -tags sqlite_fts5 ./cmd/hyfsim \
  run cmd/hyfsim/verenia-full-trustflags.yaml --rundir runs/reviewer-tf
```

Treat reruns as new experimental observations, not byte-for-bit replays.
Model services, agent behavior, code revisions, and earlier resume incidents
affect outcomes. Cite the exact run directory, arm, turn range, metric
definition, and any late-launch or low-power caveat.

## Claims the evidence does not support

- that Hyfae eliminates misinformation, echo chambers, or free riding;
- that the simulator's formula predicts real human beliefs;
- that one or two runs establish statistically general treatment effects;
- that hermetic relays prove public-relay reachability;
- that Linux rendering proves Android/iOS behavior;
- that Node-WASM tests alone prove browser storage, workers, or media;
- that cross-compilation proves a signed, updateable mobile release.
