# 04 — Frontend: WasmHyfaeEngine + conditional imports

Status: claimed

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
