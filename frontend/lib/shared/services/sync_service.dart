import 'dart:convert';

import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';

/// Authenticated, self-encrypted account synchronization. The source mutation
/// has already run locally; sibling devices apply the accepted revision once.
abstract final class SyncService {
  static Future<Map<String, Object?>> upsert(
    HyfaeEngine engine, {
    required String stream,
    required String recordId,
    Map<String, Object?> payload = const {},
    bool deleted = false,
    String? rawEvent,
    String? applyModule,
    String? applyOperation,
    Map<String, Object?>? applyPayload,
  }) async {
    final response = await engine.request(
      module: BackendEndpoints.syncModule,
      operation: BackendEndpoints.syncUpsert,
      type: EngineOperationType.command,
      payload: <String, Object?>{
        'stream': stream,
        'recordId': recordId,
        'payload': payload,
        if (deleted) 'deleted': true,
        if (rawEvent != null) 'rawEvent': rawEvent,
        if (applyModule != null && applyOperation != null)
          'apply': <String, Object?>{
            'module': applyModule,
            'operation': applyOperation,
            'payload': applyPayload ?? const <String, Object?>{},
          },
      },
    );
    return response.payload;
  }

  static Future<Map<String, Object?>> applyMutation(
    HyfaeEngine engine, {
    required String stream,
    required String recordId,
    required String module,
    required String operation,
    required Map<String, Object?> payload,
    Map<String, Object?> localView = const {},
    bool deleted = false,
  }) {
    return upsert(
      engine,
      stream: stream,
      recordId: recordId,
      payload: localView,
      deleted: deleted,
      applyModule: module,
      applyOperation: operation,
      applyPayload: payload,
    );
  }

  static Future<List<Map<String, Object?>>> list(
    HyfaeEngine engine,
    String stream, {
    bool conflicts = false,
  }) async {
    final response = await engine.request(
      module: BackendEndpoints.syncModule,
      operation: BackendEndpoints.syncList,
      type: EngineOperationType.query,
      payload: {'stream': stream},
    );
    return (response.payload[conflicts ? 'conflicts' : 'records'] as List? ??
            const [])
        .whereType<Map>()
        .map((row) => row.cast<String, Object?>())
        .toList(growable: false);
  }

  /// Forward the exact signed event bytes carried by a post/comment response.
  /// network.Note.Raw is base64-encoded JSON on the ABI; sync expects the JSON.
  static Future<void> outbox(HyfaeEngine engine, Map note) async {
    final id = note['ID']?.toString() ?? '';
    final encoded = note['Raw']?.toString() ?? '';
    if (id.isEmpty || encoded.isEmpty) return;
    final rawEvent = utf8.decode(base64Decode(encoded));
    await upsert(
      engine,
      stream: 'outbox',
      recordId: id,
      rawEvent: rawEvent,
      payload: const {},
    );
  }
}
