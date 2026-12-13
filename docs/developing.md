# Developing Hyfae

How to work in this tree: the everyday loop, the conventions, and how to
extend the system without breaking its seams. Architecture background is in
[`architecture.md`](architecture.md); build/test/ship commands are in
[`building.md`](building.md).

## Prerequisites

- Go 1.25+ (backend), Flutter 3.9+ / Dart 3.9+ (frontend)
- `jj` (Jujutsu) — **this repo is worked exclusively through jj, never git**
  (`jj status`, `jj describe`, `jj new`). The working copy auto-commits; a
  detached HEAD in raw git output is normal, not a problem.
- Android SDK + NDK only for Android builds (paths in `backend/Makefile`).

## The everyday loop

```sh
make ci        # full local gate: build, vet, native tests (fts5), wasm suite, analyze
make engines   # rebuild the engine binaries for all tiers — required after
               # ANY backend change before frontend tests are meaningful
cd frontend && flutter run              # run the app (desktop/mobile)
cd frontend && flutter run -d chrome    # browser tier (WASM)
```

Non-negotiables encoded above:

- Every Go test touching the store needs `-tags sqlite_fts5` (pure-Go
  modernc driver builds FTS5 only under that tag); sqlite suites also need
  `-p 1` (they share temp state).
- The ffi suites open `frontend/linux/libhyfae.so` directly — engine
  binaries are gitignored and exist only as the last `make engines` left
  them. A stale `.so` behind green tests is the exact bug the stamping
  regime (`docs/building.md`) exists to prevent; rerun `make engines` after
  backend changes before trusting either suite.
- The tree is deliberately **not formatter-clean**: format only files you
  edited, never a whole-tree `gofmt`/`dart format` (buries the review diff).
  Same for `dart format` on `lib/`, `test/`, `integration_test/` — never.
- Known, accepted flake: `TestRelayModuleFfiRoundTrip` (~1-in-3 teardown
  ghost connection, ticketed). Everything else is deterministic.
- `go test -race` is blocked upstream in go-nostr v0.52.3; don't "fix" it
  locally.

## Backend: adding or changing a module

A module is the unit of capability. The contract (`docs/adr/0002`,
`0003`): a module implements `module.Module` (pure data / service split),
declares its operations and its Nostr subscription filters, and receives
**narrow host interfaces** — never the whole engine.

1. Create `backend/pkg/v3/modules/<name>/` implementing the contract.
2. Register it: modules self-register via `init()` into
   `pkg/v3/module.Registered()`; the standard set is imported (blank) by
   `pkg/v3/modules/standard`, which the engine imports. For host-provided
   services, follow the `relayhost`/`suggesthost`/`net` pattern in
   `cmd/hyfae_ffi/engine.go` — a pseudo-module registered under a well-known
   ID that the real modules resolve.
3. Declare wire shapes as typed request/response structs — they are what
   `cmd/apidocgen` renders.
4. Regenerate the API docs and let the freshness gate prove it:
   `go run ./cmd/apidocgen` produces `backend/pkg/v3/API.md` and
   `frontend/BACKEND_API.md` (the latter is copied for the frontend — do
   not hand-edit either). `apidoc_freshness_test.go` fails the suite when
   they drift. The generated `frontend/BACKEND_API.json` is the manifest
   used by the Dart and Go conformance checks.
5. If the module must NOT stand by default, remove it from the standard
   manifest in the same change and hide its frontend surfaces. An absent
   module answers "unknown module"; do not add an enabled flag or leave
   dead source directories behind.

Wire/storage format changes: update every producer and consumer in the same
change and delete the old shape (repo CLAUDE.md — no backward
compatibility, no dual encodings, no shims).

### Store changes

All persistence lives in one SQLite store (`pkg/v3/repository`). Schema is
`repository/sql/schema.sql`; queries are sqlc-generated under
`repository/sql/db/`. When you change schema or queries, update
`backend/docs/ERD-notes.md` (the diagram prose) in the same change.

## Frontend: adding a surface

1. **Read `docs/agents/design-doctrine.md` first.** Theme tokens only, no
   raw colors, no emoji-as-icon; `frontend/test/design_doctrine_guard_test.dart`
   and `theme_contrast_test.dart` enforce this in the normal suite.
2. Engine access is `EngineHelper` only (`lib/shared/engine/engine_helper.dart`):
   `sendQuery`/`sendCommand`. Never call `engine.send` directly. The full
   provider house style (Notifier + autoDispose family, ordering rule,
   error shape) is codified in `lib/shared/engine/README.md`; follow the
   existing feed and thread providers before writing a new one.
3. Engine-pushed events: subscribe in the surface's `build()` and cancel in
   `ref.onDispose`; register resume refresh via `observeAppResume`. Pure
   request/response surfaces don't subscribe at all.
4. No codegen (riverpod_generator): ~44 hand-written providers are the
   convention. No hardcoded-state providers — delete, don't park.
5. Localization goes through `lib/l10n/` (`l10n.yaml`); no literal UI
   strings — the sweep rebuilt tab labels as call-time l10n for a reason.
6. New/changed screens are verified by a reviewed screenshot on the
   desktop Flutter embed (`flutter test integration_test -d linux`), not
   by a provider test alone.

## Conventions that outlive any single ticket

- **ADRs** (`docs/adr/`, currently through `0056`): every hard-to-reverse or
  trade-off decision gets one, with the rejected alternatives. When an ADR
  is superseded, say so inside it — the history is the point.
- **Issue tracker**: specs and tickets live as markdown under
  `.scratch/<feature-slug>/` — typically a `spec.md` plus numbered
  `issues/` files; conventions in `docs/agents/issue-tracker.md`.
- **VCS**: describe the change when a ticket finishes
  (`jj describe -m "..."`, then `jj new`) — per ticket, not per edit.
- **Domain language**: `CONTEXT.md` is the glossary; terms there are
  opinionated, not descriptive. Use them consistently in code, ADRs and
  docs.
- **Tests pin contracts, not implementation**: the wire tests, the API
  freshness gate, the archdoc anchor test, the design-doctrine guard —
  these are the load-bearing tests; ordinary suite tests the behavior.

## Extending the system — where the seams are

| Want to add… | Do it… |
|---|---|
| A new operation on existing data | new op on the owning module + regenerate `API.md` |
| A new content type | new module with its own kinds + subscription filters (see `docs/adr/0023` custom kinds registry) |
| A new transport for bytes | `pkg/rtc` / `pkg/chunking` are the seam; relays never carry bytes (ADR 0051) |
| A new client surface | new frontend module reading through `EngineHelper`; hide it when its module is absent (registry introspection) |
| A new moderation signal | flags-as-proposals plumbing (ADR 0030); verdicts land in the two-tier sheet (ADR 0052) |

Things that are deliberate and should not be "fixed" casually: traction
resurfacing read posts (ADR 0032), agreement never derived only stated
(ADR 0039), per-tag scoping everywhere (ADR 0029), carry-don't-transcode
(ADR 0006), no payment/zaps — resource sharing via WoT (ADR 0007).

## Simulation and long runs

`pkg/hyfsim` drives scripted (and LLM-brained) personas against real engine
instances for overnight adversarial campaigns (`backend/runs/overnight-campaign/`,
`.scratch/hyfsim/`); `backend/llmbridge` is the LLM persona sidecar. If you
change ingest, ranking, or moderation, expect the campaign reports — not
unit tests — to be the evidence. Full detail: [`hyfsim.md`](hyfsim.md);
the test-suite map is [`testing.md`](testing.md).
