import 'dart:convert';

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

/// The engine loaded and refused to boot.
///
/// Distinct from "the engine is missing": a missing library or a missing wasm
/// glue leaves nothing to ask, and the app keeps running on the mock engine
/// behind its banner (bootstrap.dart, ticket 35). Here the library answered
/// `hy_init` with a nonzero status, which means the node exists and cannot
/// start - a data directory it cannot open, a key it cannot read. That is not
/// a degraded mode to shrug at, so it is a separate type the UI can refuse to
/// treat as one (user-testing ticket 01).
///
/// [stage] is the engine's own word for which step failed ("identity",
/// "store", "engine"), and it is what the screen branches on to pick an
/// explanation a user can act on. [message] is the verbatim engine text: not
/// localizable, so it is shown as a detail rather than as the sentence, and
/// copied out verbatim for a bug report. Either can be empty when the loaded
/// library predates `hy_last_error_json`, which is why the screen has an
/// unknown-stage branch instead of a guess.
class EngineInitException implements Exception {
  const EngineInitException({required this.stage, required this.message});

  /// Parses the `hy_last_error_json` payload. Tolerant by construction: this
  /// runs on the path that reports a failure, so a malformed or absent
  /// payload must degrade to an empty stage, never throw here.
  factory EngineInitException.fromJson(String? json) {
    if (json == null || json.isEmpty) {
      return const EngineInitException(stage: '', message: '');
    }
    try {
      final Map<String, Object?> decoded = (jsonDecode(json) as Map)
          .cast<String, Object?>();
      return EngineInitException(
        stage: decoded['stage'] as String? ?? '',
        message: decoded['message'] as String? ?? '',
      );
    } on Object {
      // Not JSON at all: an older engine returning a bare message string still
      // deserves to have that message shown.
      return EngineInitException(stage: '', message: json);
    }
  }

  final String stage;
  final String message;

  @override
  String toString() =>
      'EngineInitException(stage: $stage, message: ${message.isEmpty ? '<none>' : message})';
}
