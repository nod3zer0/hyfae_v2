import 'package:frontend/src/core/contracts/backend_contracts.dart';

/// The transport seam every frontend module talks to. Implementations:
///
/// - [FfiHyfaeEngine] (ffi_hyfae_engine.dart, native only): the cgo
///   .so/.dylib/.dll through dart:ffi.
/// - [WasmHyfaeEngine] (wasm_hyfae_engine.dart, web only): the Go wasm
///   module in its Worker through the hyfaeWorkerBridge glue.
/// - [MockHyfaeEngine] (mock_hyfae_engine.dart, tests only — never a
///   demo, ticket 35).
///
/// Which implementation a build gets is decided once, in
/// engine_factory_stub.dart's conditional import; nothing else in the
/// app is platform-aware.
abstract class HyfaeEngine {
  Stream<EngineEvent> get events;

  Future<void> initialize();

  Future<void> shutdown();

  Future<int> send(EngineRequest request);
}
