import 'dart:async';
import '../../src/core/ffi/hyfae_engine.dart';
import '../../src/core/contracts/backend_contracts.dart';

/// Helper utilities for engine request/response patterns
///
/// Wraps the common pattern of sending a request and waiting for a response,
/// used across 37+ locations in the codebase
class EngineHelper {
  /// Sends a request and waits for the matching response event
  ///
  /// Returns the response event (either 'result' or 'error' type)
  static Future<EngineEvent> sendRequest({
    required HyfaeEngine engine,
    required String module,
    required String operation,
    required EngineOperationType type,
    Map<String, Object?>? payload,
    Duration timeout = const Duration(seconds: 4),
  }) async {
    final reqId = DateTime.now().millisecondsSinceEpoch;

    // Subscribed *before* send() is awaited: engine.events is a broadcast
    // stream, which never buffers for late subscribers. An engine that
    // can respond synchronously within send() itself (e.g. a test double)
    // would otherwise emit its event with nobody listening yet, and this
    // would wait out the full timeout for an event that already happened.
    final futureEvent = engine.events
        .firstWhere(
          (e) =>
              e.module == module &&
              e.operation == operation &&
              e.requestId == reqId &&
              // 'ack' is what the backend sends for a successful command whose
              // handler returns a nil payload (see cmd/hyfae_ffi/engine.go's
              // handleRequest) — commands with no data to return never produce a
              // 'result' event, so omitting 'ack' here made every such command
              // time out unconditionally regardless of backend speed.
              (e.type == 'result' || e.type == 'error' || e.type == 'ack'),
        )
        .timeout(timeout);

    await engine.send(
      EngineRequest(
        requestId: reqId,
        module: module,
        operation: operation,
        type: type,
        payload: payload ?? {},
      ),
    );

    return futureEvent;
  }

  /// Sends a query and returns the result payload
  ///
  /// Throws if the response is an error
  static Future<Map<String, Object?>> sendQuery({
    required HyfaeEngine engine,
    required String module,
    required String operation,
    Map<String, Object?>? payload,
    Duration timeout = const Duration(seconds: 4),
  }) async {
    final event = await sendRequest(
      engine: engine,
      module: module,
      operation: operation,
      type: EngineOperationType.query,
      payload: payload,
      timeout: timeout,
    );

    if (event.type == 'error') {
      throw Exception(event.payload['message'] ?? 'Query failed');
    }

    return event.payload;
  }

  /// Sends a command (fire-and-forget or wait for completion)
  ///
  /// Commands typically don't return data, just success/failure
  static Future<void> sendCommand({
    required HyfaeEngine engine,
    required String module,
    required String operation,
    Map<String, Object?>? payload,
  }) async {
    final event = await sendRequest(
      engine: engine,
      module: module,
      operation: operation,
      type: EngineOperationType.command,
      payload: payload,
    );

    if (event.type == 'error') {
      throw Exception(event.payload['message'] ?? 'Command failed');
    }
  }
}
