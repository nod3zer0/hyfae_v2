import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'account_devices_provider.dart';

@immutable
class SyncRecordView {
  const SyncRecordView({
    required this.stream,
    required this.recordId,
    required this.deviceId,
    required this.revision,
    required this.createdAt,
    required this.deleted,
    required this.payload,
    required this.rawEvent,
  });

  final String stream;
  final String recordId;
  final String deviceId;
  final int revision;
  final int createdAt;
  final bool deleted;
  final Object? payload;
  final String rawEvent;

  factory SyncRecordView.fromJson(Map<String, Object?> json) => SyncRecordView(
    stream: json['stream']?.toString() ?? '',
    recordId: json['recordId']?.toString() ?? '',
    deviceId: json['deviceId']?.toString() ?? '',
    revision: (json['revision'] as num?)?.toInt() ?? 0,
    createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
    deleted: json['deleted'] == true,
    payload: json['payload'],
    rawEvent: json['rawEvent']?.toString() ?? '',
  );
}

@immutable
class SyncConflictView {
  const SyncConflictView({
    required this.stream,
    required this.recordId,
    required this.conflicting,
    required this.canonical,
    required this.reviewed,
  });

  final String stream;
  final String recordId;
  final SyncRecordView conflicting;
  final SyncRecordView? canonical;
  final bool reviewed;

  factory SyncConflictView.fromJson(Map<String, Object?> json) {
    final canonical = json['canonical'];
    return SyncConflictView(
      stream: json['stream']?.toString() ?? '',
      recordId: json['recordId']?.toString() ?? '',
      conflicting: SyncRecordView.fromJson(
        (json['conflicting']! as Map).cast<String, Object?>(),
      ),
      canonical: canonical is Map
          ? SyncRecordView.fromJson(canonical.cast<String, Object?>())
          : null,
      reviewed: json['reviewed'] == true,
    );
  }
}

final syncConflictsProvider =
    FutureProvider.autoDispose<List<SyncConflictView>>((ref) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.syncModule,
            operation: BackendEndpoints.syncConflicts,
          );
      final rows = payload['conflicts'];
      if (rows is! List) return const <SyncConflictView>[];
      return rows
          .whereType<Map>()
          .map(
            (row) => SyncConflictView.fromJson(
              row.map((key, value) => MapEntry(key.toString(), value)),
            ),
          )
          .toList(growable: false);
    });

Future<void> reviewSyncConflict(
  WidgetRef ref,
  SyncConflictView conflict,
) async {
  final event = await ref
      .read(engineProvider)
      .request(
        module: BackendEndpoints.syncModule,
        operation: BackendEndpoints.syncConflictReview,
        type: EngineOperationType.command,
        payload: <String, Object?>{
          'stream': conflict.stream,
          'recordId': conflict.recordId,
          'deviceId': conflict.conflicting.deviceId,
          'revision': conflict.conflicting.revision,
        },
      );
  if (event.type == 'error') throw StateError(event.payload.toString());
  ref.invalidate(syncConflictsProvider);
  ref.invalidate(accountDevicesProvider);
}
