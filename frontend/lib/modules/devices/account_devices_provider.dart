import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';

@immutable
class AccountDeviceStatus {
  const AccountDeviceStatus({
    required this.deviceId,
    required this.current,
    required this.state,
    required this.lastSeenAt,
    required this.lastStream,
    required this.lastRevision,
    required this.conflicts,
  });

  final String deviceId;
  final bool current;
  final String state;
  final int lastSeenAt;
  final String lastStream;
  final int lastRevision;
  final int conflicts;

  factory AccountDeviceStatus.fromJson(Map<String, Object?> json) =>
      AccountDeviceStatus(
        deviceId: json['deviceId']?.toString() ?? '',
        current: json['current'] == true,
        state: json['state']?.toString() ?? 'registered',
        lastSeenAt: (json['lastSeenAt'] as num?)?.toInt() ?? 0,
        lastStream: json['lastStream']?.toString() ?? '',
        lastRevision: (json['lastRevision'] as num?)?.toInt() ?? 0,
        conflicts: (json['conflicts'] as num?)?.toInt() ?? 0,
      );
}

final accountDevicesProvider =
    FutureProvider.autoDispose<List<AccountDeviceStatus>>((ref) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.syncModule,
            operation: BackendEndpoints.syncDevices,
          );
      final rows = payload['devices'];
      if (rows is! List) return const <AccountDeviceStatus>[];
      return rows
          .whereType<Map>()
          .map(
            (row) => AccountDeviceStatus.fromJson(
              row.map((key, value) => MapEntry(key.toString(), value)),
            ),
          )
          .toList(growable: false);
    });
