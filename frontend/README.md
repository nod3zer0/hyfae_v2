# Hyfae frontend

The Flutter client is primarily presentation and platform integration.
Business logic lives in the Go engine (ADR 0020), reached through JSON over
native FFI or the browser worker/WASM bridge—not a local HTTP server.

For a reviewer walkthrough, see
[../docs/reviewer-guide.md](../docs/reviewer-guide.md). Build one engine tier
and then choose **Try the demo** at the account gate; no public relays are
needed for that local dataset.

## Structure

- `lib/src/app/` — bootstrap, account gate, recovery, multiple account slots,
  demo seeding, first-run tour, and engine-init failure surfaces.
- `lib/src/core/` — request/event contracts, native FFI loader/bindings,
  browser worker bridge, and account storage.
- `lib/modules/` — feed, DM, notifications, profile/network map, search,
  settings, trust, and WoT-history surfaces.
- `lib/shared/` — `EngineHelper`, provider conventions, theme tokens,
  diagnostics, telemetry, and shared widgets.
- `lib/l10n/` — English/Czech sources driven by `l10n.yaml`.
- Native ABI: `../backend/cmd/hyfae_ffi/main.go` defines the ten exports;
  the native build generates `backend/libhyfae.h` through cgo.

Build artifacts are not source. `make -C backend all` places the native
library under `linux/`; `make -C backend wasm` writes `web/hyfae.wasm` and the
matching `wasm_exec.js`. Android and Windows have separate engine targets in
`backend/Makefile`.

## Engine access

Every provider call goes through `EngineHelper`
(`lib/shared/engine/engine_helper.dart`): `sendQuery` for queries and
`sendCommand` for commands. Do not call `engine.send` directly from feature
providers. The Notifier/autoDispose family, ordering, errors, subscriptions,
and resume conventions are documented in
[lib/shared/engine/README.md](lib/shared/engine/README.md).

The generated operation contract is [BACKEND_API.md](BACKEND_API.md).
Regenerate it from `backend/` with:

```sh
go run ./cmd/apidocgen \
  -out ../frontend/BACKEND_API.md \
  -ops-out ../frontend/BACKEND_API.json
```

Do not hand-edit either generated output.

## Module visibility

The frontend asks the engine registry (`net.modules`) which modules stand.
A module omitted through `disabledModules` is absent, so its operations and
subscriptions do not stand and its UI entry points are hidden. Wiki and
fact-check modules are deleted outright, not hidden feature flags.

## UI rules and verification

- Read `../docs/agents/design-doctrine.md` before UI work.
- `test/design_doctrine_guard_test.dart` enforces tokens, raw-color, icon,
  border, and font-size rules.
- `test/theme_contrast_test.dart` checks WCAG ratios over real token values.
- All user-facing copy goes through `lib/l10n/`.
- New or changed screens need reviewed output from the real Linux renderer,
  not only provider/widget tests.

Build and release commands: [../docs/building.md](../docs/building.md).
Test layers, including real Chromium: [../docs/testing.md](../docs/testing.md).
