# Testing Hyfae

Use the layer that exercises the changed behavior. `make ci` is the broad
local gate, not a substitute for rendered or real-browser tests. Evaluation
results and their limits are in [evaluation.md](evaluation.md).

## Fresh-checkout setup

```sh
make -C backend all
cd frontend && flutter pub get && cd ..
make ci
```

The native engine build is required because Flutter FFI suites open
`frontend/linux/libhyfae.so`. Rebuild it after backend changes. `make engines`
also works but unnecessarily requires the Android NDK when only the local
test gate is wanted.

## Contract and documentation gates

| Gate | Location | Failure it detects |
|---|---|---|
| API freshness | `backend/pkg/v3/apidoc_freshness_test.go` | Generated Markdown/JSON differs from the standard module registry |
| Frontend↔backend conformance | `frontend/test/backend_contract_conformance_test.dart` | Flutter sends an operation absent from the generated manifest |
| Unused operations | `backend/pkg/v3/unused_ops_test.go` | Registered operation has no consumer under the test's rules |
| Architecture anchors/census | `backend/pkg/v3/archdoc_test.go` | Diagram source symbol/file disappears or module capabilities drift |
| ERD freshness | `backend/pkg/erddoc/` | Generated ERD differs from schema and reviewed notes |
| Design doctrine | `frontend/test/design_doctrine_guard_test.dart` | Raw colors, emoji-as-icon, prohibited borders/font sizes |
| Theme contrast | `frontend/test/theme_contrast_test.dart` | Theme-token WCAG contrast regression |
| Build stamp plumbing | `frontend/test/build_stamp_test.dart` | About screen and `dev` fallback drift |

Source-anchor tests do not prove prose semantics. Review hand-written guides
when behavior changes, especially transport and retired-feature claims.

## Native backend

```sh
cd backend
go test -tags sqlite_fts5 -p 1 ./...
```

- `sqlite_fts5` enables the FTS5 module required by the pure-Go store.
- `-p 1` avoids parallel-package shared-state SQLite races.

Useful package scopes:

```sh
go test -tags sqlite_fts5 -p 1 ./pkg/v3/modules/post ./pkg/v3/modules/comment
go test -tags sqlite_fts5 -p 1 ./pkg/v3/network
go test -tags sqlite_fts5 -p 1 ./pkg/v3/repository/...
go test -tags sqlite_fts5 -p 1 ./pkg/hyfsim/
```

The backend suites cover module behavior and wire contracts, migrations and
retention, relay/backfill/convergence behavior, WebRTC/media logic, crypto,
and simulator scenarios. Some simulator tests boot real engines; they are
not all small unit tests.

`go test -race` has a known upstream go-nostr v0.52.3 limitation around
`ConnectWithTLS`/`Relay.close`. Do not describe the entire repository as
race-tested or as free of every flaky test. `TestRelayModuleFfiRoundTrip` has
a documented teardown-flake history; record the actual failure and revision
rather than hiding it behind a blanket “everything else is deterministic”
claim.

`TestFollowObserved_CountsWindowAndWeeks` also has a date-sensitive fixture:
its `now.AddDate(0, 0, -9)` “last week” event can fall two ISO weeks back and
be correctly pruned by the implementation. On those dates its expected count
is `0`, not the fixture's `1`. This is a test-fixture defect, not evidence that
follow-observation reconciliation is broken.

## JS/WASM backend

```sh
make -C backend wasmtest
```

This compiles tests with `GOOS=js GOARCH=wasm -tags nop2p` and runs them under
Node through Go's `wasm_exec_node.js`. It covers `pkg/blobfile`, `pkg/rtc`,
`pkg/v3/modules/media`, `pkg/browsercheck`, selected repository mirror/
checkpoint contracts, and extension-signer/identity tests in `cmd/hyfae_ffi`.

Node executes the WASM semantics but supplies host-like facilities. It does
not prove real browser OPFS behavior, worker lifecycle, IndexedDB, CORS,
WebRTC browser policy, or rendering. Use the Chromium harness for those.

`make ci` additionally runs JS vet and compiles the browser engine.

## Flutter unit and widget tests

```sh
cd frontend
flutter analyze lib test integration_test --no-fatal-infos
flutter test
```

Analyzer INFO findings are non-fatal; warnings and errors remain fatal.
Tests cover providers, widgets, operation conformance, account flows,
localization, theme/design rules, and platform seams. FFI tests require the
fresh native library described above.

## Rendered and real-engine integration tests

```sh
make -C backend all
cd frontend
flutter test integration_test -d linux
```

- `demo_walk_test.dart` seeds the demo and exercises real engine operations:
  identity, feed, post/comment/rating writes, content warnings, vouching, and
  blocking. It does not render every widget.
- `screenshot_test.dart` drives scenarios on the Linux embed with real fonts
  and rasterization. Review changed images; a completed test alone is not a
  visual design review.
- `relay_media_test.dart` is an Android-only diagnostic requiring a
  separately prepared holder and `RELAYRUN_*` inputs; other platforms skip it
  during the directory run. It logs `MEDIA OUTCOME` rather than asserting
  success. Do not count its zero exit code alone as proof of a media transfer.

## Real Chromium E2E

The browser harness builds the real web app, starts a local relay and Blossom
fixture, and drives actual browser pages:

```sh
cd backend && go build -o bin/relayhub ./cmd/relayhub && cd ..
cd tool/e2e
dart pub get
dart run bin/wasm_e2e.dart \
  --flow transport_defaults,unlock_twice,compose_image,avatar_reload
```

See [../tool/e2e/README.md](../tool/e2e/README.md) for all flows, environment
overrides, and two-tab media/performance scenarios. It is Chromium-only and
uses deterministic local infrastructure, not public relays.

## What to run after a change

| Change | Required focused evidence |
|---|---|
| Backend behavior | Changed packages plus directly affected callers; rebuild native engine before Flutter FFI tests |
| Schema or queries | Repository tests, `make -C backend erd`, ERD freshness test |
| Module operations or wire structs | Regenerate both API outputs; API freshness + Dart conformance tests |
| Browser-specific Go code | `make -C backend wasmtest`; relevant Chromium flow for browser integration |
| UI | Focused widget tests, design/contrast tests, and reviewed Linux screenshot |
| Ranking/ingest/moderation/notices | Focused behavior tests plus an appropriate pre-registered hyfsim scenario |
| Release configuration | Local `make ci`, artifact build/stamp verification, and relevant tagged-workflow logic |

Keep failed or negative findings visible. Do not narrow an assertion, remove
an adversarial case, or retune a simulation criterion merely to obtain a
green submission record.
