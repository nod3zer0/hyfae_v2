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
go test -tags sqlite_fts5 -p 1 -timeout 30m ./...
```

- `sqlite_fts5` enables the FTS5 module required by the pure-Go store.
- `-p 1` avoids parallel-package shared-state SQLite races.
- `-timeout 30m` gives the serial real-engine simulator package room to finish; Go's default 10-minute timeout can kill a suite that is still making progress.

Useful package scopes:

```sh
go test -tags sqlite_fts5 -p 1 ./pkg/v3/modules/post ./pkg/v3/modules/comment
go test -tags sqlite_fts5 -p 1 ./pkg/v3/network
go test -tags sqlite_fts5 -p 1 ./pkg/v3/repository/...
go test -tags sqlite_fts5 -p 1 -timeout 30m ./pkg/hyfsim/
```

The backend suites cover module behavior and wire contracts, migrations and
retention, relay/backfill/convergence behavior, WebRTC/media logic, crypto,
and simulator scenarios. Some simulator tests boot real engines; they are
not all small unit tests.

`go test -race` has a known upstream go-nostr v0.52.3 limitation around
`ConnectWithTLS`/`Relay.close`. Do not describe the entire repository as
race-tested or as free of every flaky test.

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
- `live_refresh_test.dart` checks cache-first navigation and both refresh
  controls. `live_resources_test.dart` checks usage growth after a successful
  publish, the rendered usage chart, live relay-capacity changes, and
  restoration of the platform default. Both are opt-in public-relay tests that
  create a throwaway identity and publish benign, uniquely tagged content, so
  run them with isolated document storage:

  ```sh
  live_root=$(mktemp -d)
  mkdir -p "$live_root/config" "$live_root/documents"
  printf 'XDG_DOCUMENTS_DIR="%s"\n' "$live_root/documents" \
    > "$live_root/config/user-dirs.dirs"
  XDG_CONFIG_HOME="$live_root/config" \
    HYFAE_LIVE_RELAY=wss://relay.primal.net \
    flutter test integration_test/live_refresh_test.dart -d linux
  rm -rf "$live_root"
  # Each live test creates a fresh identity, so give the second a fresh slot.
  live_root=$(mktemp -d)
  mkdir -p "$live_root/config" "$live_root/documents"
  printf 'XDG_DOCUMENTS_DIR="%s"\n' "$live_root/documents" \
    > "$live_root/config/user-dirs.dirs"
  XDG_CONFIG_HOME="$live_root/config" \
    HYFAE_LIVE_RELAY=wss://relay.primal.net \
    flutter test integration_test/live_resources_test.dart -d linux
  rm -rf "$live_root"
  ```

  The test is skipped unless `HYFAE_LIVE_RELAY` is set. `default` selects
  `wss://nrl.ceskar.xyz`; any explicit WebSocket relay URL can be used instead.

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
