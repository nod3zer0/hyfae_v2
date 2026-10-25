// Web: drive the Go wasm module (in its Worker) through the
// hyfaeWorkerBridge glue. Selected by engine_factory_stub.dart's
// conditional import; do not import directly.

import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/wasm_hyfae_engine.dart';

Future<HyfaeEngine> createEngine({BootRequest account = BootRequest.unlockExisting}) async {
  final WasmHyfaeEngine wasmEngine = WasmHyfaeEngine(account: account);
  await wasmEngine.initialize();
  return wasmEngine;
}
