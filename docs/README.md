# Documentation index

Start with [reviewer-guide.md](reviewer-guide.md) if this is a thesis review.
The documents below are separated by status so historical ideas are not
mistaken for current behavior.

## Orientation and current product

| Document | Scope |
|---|---|
| [../README.md](../README.md) | Project entry point and demo/build commands |
| [../VISION.md](../VISION.md) | Motivation, research hypothesis, and current scope |
| [../OVERVIEW.md](../OVERVIEW.md) | One-page implementation map |
| [../CONTEXT.md](../CONTEXT.md) | Canonical current vocabulary |
| [reviewer-guide.md](reviewer-guide.md) | Guided source/demo/evidence tour |
| [using.md](using.md) | User-facing workflows |
| [architecture.md](architecture.md) | Current client, engine, network, trust, and storage architecture |
| [limitations.md](limitations.md) | Explicit correctness, privacy, interoperability, and evidence boundaries |

## Reproduction and evaluation

- [building.md](building.md) — prerequisites, per-tier builds, signing,
  release artifacts, and build stamps.
- [testing.md](testing.md) — native, WASM, Flutter, rendered, and browser
  test layers.
- [evaluation.md](evaluation.md) — what the recorded evidence supports and
  the principal simulation results.
- [hyfsim.md](hyfsim.md) — simulator model, commands, scenarios, and outputs.
- [request-scheduler.md](request-scheduler.md) — request priority,
  coalescing, cancellation, and admission.
- [../tool/e2e/README.md](../tool/e2e/README.md) — real-Chromium browser
  harness and flow selection.
- [../.scratch/final-submission-sweep/map.md](../.scratch/final-submission-sweep/map.md)
  — dated verification record, not a permanent guarantee for later changes.
- [user-study-dashboard.md](user-study-dashboard.md) — public collector
  deployment, admin dashboard, backups, deletion, and privacy controls.
- [user-study-guide.md](user-study-guide.md) — optional participant activities,
  consent, data collected, shared study tag, and deletion instructions.

## Generated and source-anchored references

| Artifact | Generated/checked from | Regeneration or check |
|---|---|---|
| [../frontend/BACKEND_API.md](../frontend/BACKEND_API.md) | Standard Go module registry | `go run ./cmd/apidocgen -out ../frontend/BACKEND_API.md -ops-out ../frontend/BACKEND_API.json` from `backend/` |
| [../frontend/BACKEND_API.json](../frontend/BACKEND_API.json) | Module/operation names | Same command; consumed by the Dart conformance test |
| [../backend/pkg/v3/API.md](../backend/pkg/v3/API.md) | Same registry, backend copy | `go run ./cmd/apidocgen -out pkg/v3/API.md` from `backend/` |
| [../backend/docs/ERD-notes.md](../backend/docs/ERD-notes.md), [../backend/docs/ERD.mmd](../backend/docs/ERD.mmd), [../backend/docs/ERD.svg](../backend/docs/ERD.svg), and [../backend/docs/ERD-full.svg](../backend/docs/ERD-full.svg) | `repository/sql/schema.sql` plus reviewed notes | `make -C backend erd`; freshness test; overview/full SVGs rendered with `make -C backend docs` |
| [../backend/docs/v3-class-diagrams.md](../backend/docs/v3-class-diagrams.md) | Manually selected type seams with source anchors | `TestArchitectureDoc_*` checks anchors and module census, not prose semantics |

[diagrams.md](diagrams.md) is the canonical diagram guide, including ERD
reading rules and verification limits. Open the [rendered gallery](../backend/docs/rendered.html) for the overview, nine domain ERDs, and all eight class diagrams.

Generated files must not be hand-edited. Historical design studies are not
API references.

## Protocol specifications

[nips/README.md](nips/README.md) indexes every active custom kind, the full
wire specifications, reused upstream NIPs, and retired assignments. These are
Hyfae draft protocols, not upstream NIPs.

- [nips/content-requests.md](nips/content-requests.md) — current two-phase
  event discovery and relay fulfillment.
- [nips/webrtc-signaling.md](nips/webrtc-signaling.md) — relay-signaled
  WebRTC media transfer.
- [nips/trust-refresh.md](nips/trust-refresh.md) — sliced trust shares and
  complete-refresh retraction.
- [nips/compromise-and-migration.md](nips/compromise-and-migration.md) —
  viewer-evaluated compromise and migration attestations.
- [nips/coordination.md](nips/coordination.md) — relay health, capabilities,
  notice forwarding, observation, and author reconciliation.
- [adr/0023-custom-kinds-registry.md](adr/0023-custom-kinds-registry.md) —
  complete active and retired kind registry.

## Architecture decisions

[adr/README.md](adr/README.md) indexes all 56 records and suggests a short
current-decision reading list. ADRs preserve history: follow retirement,
amendment, and supersession notes instead of treating every original decision
as active.

## Historical material

[archive/README.md](archive/README.md) contains superseded product, wiki,
market, topic-graph, UI, and transport studies. These documents are useful
for design rationale only. Unlinked drawing sources under `docs/` are also
not authoritative unless a current guide references them.

Agent-facing conventions live under [agents/](agents/); they are development
instructions, not reviewer-facing architecture. Per-feature tickets under
`.scratch/` are working records and should not override current guides or
source.
