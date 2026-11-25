# Testing Hyfae

What the suites are, what each one pins, and how to run them. The one
command that runs everything is `make ci` (details in
[`building.md`](building.md)); this page is the map underneath it.

## The load-bearing idea

Tests here mostly pin **contracts**, not implementation: wire shapes, the
module registry, doc-freshness, design rules. Several "documents" are
test-enforced — a doc that drifts from the code fails the suite:

| Gate | Where | What fails |
|---|---|---|
| API freshness | `backend/pkg/v3/apidoc_freshness_test.go` | `API.md` / `frontend/BACKEND_API.md` no longer match the module registry |
| Frontend↔backend conformance | `frontend/test/backend_contract_conformance_test.dart` | a `(module, operation)` pair the frontend sends is absent from the generated manifest |
| Unused-ops | `backend/pkg/v3/unused_ops_test.go` | registered ops nothing calls |
| Archdoc anchors | `backend/pkg/v3/archdoc_test.go` | a `%% @src` anchor in `backend/docs/v3-class-diagrams.md` names a missing file/symbol |
| ERD freshness | `pkg/erddoc` `TestERD_IsUpToDate` | committed ERD `.mmd` behind `schema.sql` (rerun `make -C backend erd` after a migration) |
| Design doctrine | `frontend/test/design_doctrine_guard_test.dart` | raw colors, emoji-as-icon, one-sided borders, fontSize ratchet |
| Theme contrast | `frontend/test/theme_contrast_test.dart` | WCAG ratios over the real token values |
| Build stamp | `frontend/test/build_stamp_test.dart` | stamp plumbing in `app_stamp.dart` |

## Backend (Go, native tier)

`go test -tags sqlite_fts5 -p 1 ./...` — 300+ test files across the engine.
Two flags are mandatory, not stylistic:

- `-tags sqlite_fts5`: the store's full-text search builds only under this
  tag with the pure-Go `modernc` driver.
- `-p 1`: the sqlite suites share temp state and race under parallel
  package execution.

Areas worth knowing:

- `pkg/v3/modules/*` — per-module behavior and wire contracts.
- `pkg/v3/repository` — store behavior, migrations, compaction, retention.
- `pkg/v3/network` — relay pool, backfill, convergence.
- `pkg/hyfsim/*_test.go` — the simulator's own suite (adversarial relay
  scenarios, replay, oversight) doubles as end-to-end tests: each scenario
  boots real engine instances.
- `cmd/hyfae_ffi` — FFI round-trip (`TestRelayModuleFfiRoundTrip`, the
  known ~1-in-3 teardown flake), boot contract, extension signer.

Known limitation, deliberate: `go test -race` is blocked upstream in
go-nostr v0.52.3 (reports inside the library's `ConnectWithTLS` vs
`Relay.close`). The tree is race-run clean where the library permits.

## Backend (Go, browser tier)

The js-contract packages must keep compiling **and behave identically**
under the wasm runtime, so their tests run under Node, not `go test`:

```sh
cd backend && make wasmtest
```

This compiles each package's tests with `GOOS=js GOARCH=wasm -tags nop2p`
(`-c` into `build/wasmtest/`) and executes them with `wasm_exec_node.js` —
because `go test` cannot run the js build constraint directly. The packages
whose js twins ARE the browser contract: `pkg/blobfile`, `pkg/rtc`,
`pkg/v3/modules/media`, `pkg/browsercheck`; plus the extension-signer and
identity tests in `cmd/hyfae_ffi` (`TestExtensionSigner`,
`TestEncryptRoundTripDropsNothing`, `TestAccountFor_`).

`make ci` also runs `GOOS=js GOARCH=wasm go vet` on these packages — vet
catches dead code the linker would silently drop.

## Frontend (Flutter)

```sh
cd frontend && flutter test                       # 179 unit/widget test files
flutter test integration_test                     # on a device/emulator
flutter analyze lib test integration_test --no-fatal-infos
```

- `test/` — widget and provider tests per surface, plus the contract gates
  above. The ffi suites open `frontend/linux/libhyfae.so` directly, so run
  `make engines` (repo root) after any backend change first — a stale
  engine behind green tests is the exact bug the stamp regime kills.
- `integration_test/` — `relay_media_test.dart` (full app against a real
  engine: relay + media flow) and `screenshot_test.dart` (the screenshot
  gate: new/changed screens are verified by capturing the running browser
  tier against the intended design; no UI ticket closes without it).
- `--no-fatal-infos`: one pre-existing analyzer INFO is accepted
  (`library_private_types_in_public_api` in `hyfae_bindings.dart` — correct
  FFI shape, not worth breaking the public API over). Errors and warnings
  stay fatal.

## When you change…

| Change | Must run |
|---|---|
| Any backend code | `make engines` before any `flutter test` |
| Schema or sqlc queries | `make -C backend erd`, commit the diagram in the same change |
| Module ops / wire shapes | `go run ./cmd/apidocgen`, freshness tests green |
| UI | design-doctrine tests + screenshot gate |
| Ranking / ingest / moderation | hyfsim campaigns, not just unit tests — see [`hyfsim.md`](hyfsim.md) |

## Running the simulator's tests

`go test -tags sqlite_fts5 -p 1 ./pkg/hyfsim/` covers the harness itself
(scenario configs, replay determinism, relay fault injection). The
end-to-end evidence, though, is a real campaign run — [`hyfsim.md`](hyfsim.md).
