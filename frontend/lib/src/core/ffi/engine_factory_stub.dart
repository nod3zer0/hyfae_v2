// The conditional-import selector between FfiHyfaeEngine (native: the
// cgo .so/.dylib/.dll through dart:ffi) and WasmHyfaeEngine (web: the
// Go wasm module in a Worker through the hyfaeWorkerBridge glue).
//
// This stub file is what every importer sees. The two real files below
// are chosen by the compiler:
//
//   engine_factory_io.dart    when dart.library.io exists (native)
//   engine_factory_web.dart   when dart.library.js_interop exists (web)
//
// This is the only place the choice is made — bootstrap.dart calls
// createEngine() and never learns which platform it is on, so the
// MockHyfaeEngine fallback path (and its usingMockEngine flag, ticket
// 35) stays platform-agnostic.

import 'package:frontend/src/core/ffi/hyfae_engine.dart';

import 'engine_factory_io.dart'
    if (dart.library.js_interop) 'engine_factory_web.dart' as impl;

/// Creates and initializes the platform's real engine, or throws.
/// Never returns a mock — the mock fallback is bootstrap.dart's
/// explicit, loud, flagged decision, not this factory's.
Future<HyfaeEngine> createEngine() => impl.createEngine();
