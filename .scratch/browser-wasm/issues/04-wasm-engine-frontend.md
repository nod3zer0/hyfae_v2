# 04 — Frontend: WasmHyfaeEngine + conditional imports

Status: resolved

## Answer

`flutter build web --wasm` is GREEN (was: dart:ffi compile error —
the measured 3-file blocker). All 173 frontend tests green; analyze
at the 10 pre-existing infos, zero errors.

- HyfaeEngine split: the abstract class stays in hyfae_engine.dart
  (36 importers unchanged); FfiHyfaeEngine moved to
  ffi_hyfae_engine.dart (it drags dart:ffi + path_provider + the event
  bridge with it — only engine_factory_io.dart imports it now).
- WasmHyfaeEngine (wasm_hyfae_engine.dart): third HyfaeEngine
  implementation, dart:js_interop only. Talks to the
  window.hyfaeWorkerBridge glue (hyfae_worker_bridge.dart declares the
  contract: init/send/shutdown/onEvent). Same
  EngineRequest/EngineEvent envelopes — send() jsonEncodes the
  request, _deliver decodes each event string. initialize() fails loud
  when the glue is missing (a wiring bug, not a runtime condition).
- engine_factory_stub.dart: THE conditional import
  (dart.library.js_interop -> web factory) — the single place the
  platform choice is made. bootstrap.dart calls createEngine() and
  never learns the platform; the MockHyfaeEngine fallback stays the
  explicit loud flagged path on every platform (honesty rule: on web,
  a missing glue/wasm logs and flags usingMockEngine, never silently
  mocks).
- wasm engine cannot be exercised in the VM test suite (dart:js_interop
  is web-only); its runtime validation is ticket 06's browser e2e.
  The bridge glue itself is ticket 05.

Third HyfaeEngine implementation for the web target:

- `lib/src/core/ffi/wasm_hyfae_engine.dart` — implements HyfaeEngine by
  JS-interoping the six hy_* symbols from the wasm module (loaded in the
  Worker; postMessage or a shared JS glue file). Same
  EngineRequest/EngineEvent envelopes, same send() semantics.
- Conditional imports: the three dart:ffi blockers
  (hyfae_bindings.dart, hyfae_event_bridge.dart, hyfae_loader.dart) are
  imported only by FfiHyfaeEngine; bootstrap.dart chooses the
  implementation via `if (dart.library.js_interop)` /
  `if (dart.library.ffi)` conditional export — the standard Flutter web
  pattern (a `hyfae_engine_factory.dart` pair:
  `factory_web.dart` / `factory_io.dart`).
- path_provider and dart:io imports in hyfae_engine.dart
  (FfiHyfaeEngine's dataDir) and media_downloader.dart must not be in
  the web build path — either conditional-import the whole FFI engine
  file, or guard the imports. Measured: dart:io is tolerated by
  dart2wasm, path_provider must not be *constructed* on web (its
  getApplicationDocumentsDirectory throws). Approach: keep the import
  (it compiles), branch at runtime in bootstrap (kIsWeb) — but verify
  `flutter build web --wasm` stays green; if path_provider drags in
  dart:ffi transitively, split by conditional import instead.
- bootstrap.dart's MockHyfaeEngine fallback must never fire on web for
  demos (honesty rule): web falls back to wasm engine or a loud
  UnsupportedError, never a silent mock.

Tests: existing 173 frontend tests target vm (Mock-based provider tests)
— they stay on the VM platform. Add a wasm-engine wire-shape test where
  testable (pure Dart parts: envelope encoding, factory selection).
