import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../services/sync_service.dart';

/// The device condition the host pushes (the resource policy's
/// observation, spec .scratch/data-saver): the network's billing class,
/// power state, and battery level. Unknown readings are their zero
/// values and fall open — a host that cannot report battery state must
/// not silently silence a node.
class DeviceCondition {
  const DeviceCondition({
    this.metered = false,
    this.charging = false,
    this.batteryPct = -1,
  });

  final bool metered;
  final bool charging;
  final int batteryPct;

  Map<String, Object?> toJson() => <String, Object?>{
    'Metered': metered,
    'Charging': charging,
    'BatteryPct': batteryPct,
  };
}

/// The user's resource policy (one row in the data-saver screen). Field
/// names mirror the Go struct's JSON tags — the wire shape is the
/// contract, and a drift breaks at parse time, not at runtime.
class ResourcePolicy {
  const ResourcePolicy({
    this.meteredPosture = 0,
    this.unmeteredPosture = 0,
    this.batteryPosture = 0,
    this.batteryThresholdPct = 0,
    this.dailyCapBytes = 0,
    this.relayCapacity = 0,
    this.serveParticipation = true,
  });

  factory ResourcePolicy.fromJson(Map<String, Object?> json) => ResourcePolicy(
    meteredPosture: (json['MeteredPosture'] as num?)?.toInt() ?? 0,
    unmeteredPosture: (json['UnmeteredPosture'] as num?)?.toInt() ?? 0,
    batteryPosture: (json['BatteryPosture'] as num?)?.toInt() ?? 0,
    batteryThresholdPct: (json['BatteryThresholdPct'] as num?)?.toInt() ?? 0,
    dailyCapBytes: (json['DailyCapBytes'] as num?)?.toInt() ?? 0,
    relayCapacity: (json['RelayCapacity'] as num?)?.toInt() ?? 0,
    serveParticipation: json['ServeParticipation'] as bool? ?? true,
  );

  final int meteredPosture;
  final int unmeteredPosture;
  final int batteryPosture;
  final int batteryThresholdPct;
  final int dailyCapBytes;
  final int relayCapacity;
  final bool serveParticipation;

  Map<String, Object?> toJson() => <String, Object?>{
    'MeteredPosture': meteredPosture,
    'UnmeteredPosture': unmeteredPosture,
    'BatteryPosture': batteryPosture,
    'BatteryThresholdPct': batteryThresholdPct,
    'DailyCapBytes': dailyCapBytes,
    'RelayCapacity': relayCapacity,
    // Carried explicitly: the zero must not silently turn serving
    // off — a round-trip through JSON that dropped the field would
    // read as "the user asked the node to stop serving".
    'ServeParticipation': serveParticipation,
  };
}

class UsageBucket {
  const UsageBucket({required this.start, required this.bytes});

  factory UsageBucket.fromJson(Map<String, Object?> json) {
    final parsed = DateTime.tryParse(json['start']?.toString() ?? '');
    if (parsed == null) {
      throw const FormatException('usage bucket has no start');
    }
    return UsageBucket(
      start: parsed.toLocal(),
      bytes: (json['bytes'] as num?)?.toInt() ?? 0,
    );
  }

  final DateTime start;
  final int bytes;
}

class RelayCapacityReading {
  const RelayCapacityReading({
    this.active = 0,
    this.limit = 0,
    this.configuredLimit = 0,
    this.reduced = false,
  });

  factory RelayCapacityReading.fromJson(Map<String, Object?> json) =>
      RelayCapacityReading(
        active: (json['active'] as num?)?.toInt() ?? 0,
        limit: (json['limit'] as num?)?.toInt() ?? 0,
        configuredLimit: (json['configuredLimit'] as num?)?.toInt() ?? 0,
        reduced: json['reduced'] == true,
      );

  final int active;
  final int limit;
  final int configuredLimit;
  final bool reduced;
}

/// The engine's answer to net.dataSaver.get: the stored policy, the last
/// condition the host pushed, the evaluated posture, and today's usage.
class DataSaverReading {
  const DataSaverReading({
    required this.policy,
    required this.posture,
    required this.usedBytes,
    required this.dayStart,
    required this.hourly,
    required this.relayCapacity,
    this.metered = false,
    this.charging = false,
    this.batteryPct = -1,
  });

  factory DataSaverReading.fromJson(Map<String, Object?> json) {
    final condition =
        (json['condition'] as Map?)?.cast<String, Object?>() ?? const {};
    final relay =
        (json['relayCapacity'] as Map?)?.cast<String, Object?>() ?? const {};
    return DataSaverReading(
      policy: ResourcePolicy.fromJson(
        (json['policy'] as Map?)?.cast<String, Object?>() ?? const {},
      ),
      posture: (json['posture'] as num?)?.toInt() ?? 0,
      usedBytes: (json['usedBytes'] as num?)?.toInt() ?? -1,
      dayStart: json['dayStart'] as String? ?? '',
      hourly: (json['hourly'] as List? ?? const [])
          .whereType<Map>()
          .map((row) => UsageBucket.fromJson(row.cast<String, Object?>()))
          .toList(growable: false),
      relayCapacity: RelayCapacityReading.fromJson(relay),
      metered: condition['Metered'] as bool? ?? false,
      charging: condition['Charging'] as bool? ?? false,
      batteryPct: (condition['BatteryPct'] as num?)?.toInt() ?? -1,
    );
  }

  final ResourcePolicy policy;
  final int posture;
  final int usedBytes;
  final String dayStart;
  final List<UsageBucket> hourly;
  final RelayCapacityReading relayCapacity;
  final bool metered;
  final bool charging;
  final int batteryPct;
}

/// The posture vocabulary, mirrored from Go's Posture constants. The
/// names are the screen's segmented-control labels; keep them in step.
const int postureFull = 0;
const int postureMaintenanceOff = 1;
const int postureQuiet = 2;

/// The current data-saver state: what the user set, what the engine is
/// doing about it, and today's metered spend. Writes invalidate it directly;
/// the visible screen also re-reads usage and relay health on a slow cadence.
final dataSaverProvider = FutureProvider<DataSaverReading>((ref) async {
  final timer = Timer(dataSaverRefresh, ref.invalidateSelf);
  ref.onDispose(timer.cancel);
  final payload = await ref
      .watch(engineProvider)
      .query(
        module: BackendEndpoints.netModule,
        operation: BackendEndpoints.netDataSaverGet,
      );
  return DataSaverReading.fromJson(payload);
}, retry: (_, _) => null);

/// Usage and connection health change while the screen is open. Re-read after
/// each answer; no timer or engine query runs after the last listener leaves.
@visibleForTesting
Duration dataSaverRefresh = const Duration(seconds: 15);

/// Persists the policy through net.dataSaver.set and refreshes the
/// reading. The engine answers with the fresh state, which is what the
/// screen shows next. Takes the engine, not a Ref: a provider-level
/// helper would need Ref, a widget call site has WidgetRef, and the two
/// do not unify — the engine is the one thing both can hand over.
Future<void> saveDataSaverPolicy(
  HyfaeEngine engine,
  ResourcePolicy policy,
) async {
  await engine.command(
    module: BackendEndpoints.netModule,
    operation: BackendEndpoints.netDataSaverSet,
    payload: <String, Object?>{'Policy': policy.toJson()},
  );
  try {
    await SyncService.applyMutation(
      engine,
      stream: 'settings',
      recordId: 'data-saver',
      module: BackendEndpoints.netModule,
      operation: BackendEndpoints.netDataSaverSet,
      payload: {'Policy': policy.toJson()},
      localView: {'Policy': policy.toJson()},
    );
  } catch (error) {
    debugPrint('data saver sync failed: $error');
  }
}

/// Pushes the device condition through net.hostState. The host (the
/// platform shell) calls this on connectivity/battery changes and on
/// resume; the engine re-evaluates the posture and answers it, so a
/// caller that wants the transition can read it.
Future<int> pushDeviceCondition(
  HyfaeEngine engine,
  DeviceCondition condition,
) async {
  final payload = await engine.query(
    module: BackendEndpoints.netModule,
    operation: BackendEndpoints.netHostState,
    payload: condition.toJson(),
  );
  return (payload['Posture'] as num?)?.toInt() ?? 0;
}

/// The daily cap in MB, as the screen's number field reads and writes
/// it. The wire unit is bytes; MB is the user-facing unit. 0 = off.
int capToMb(int bytes) => bytes <= 0 ? 0 : (bytes / (1024 * 1024)).round();

int mbToCap(int mb) => mb <= 0 ? 0 : mb * 1024 * 1024;

/// Formats today's usage for the usage row. -1 (no meter) renders as
/// the honest "no cap set" rather than a number.
String formatDailyUsage(int usedBytes, {int? capBytes}) {
  if (usedBytes < 0) return '';
  final mb = usedBytes / (1024 * 1024);
  if (mb >= 1) {
    final cap = capBytes != null && capBytes > 0
        ? ' / ${capToMb(capBytes)} MB'
        : '';
    return '${mb.toStringAsFixed(1)} MB$cap';
  }
  final cap = capBytes != null && capBytes > 0
      ? ' / ${capToMb(capBytes)} MB'
      : '';
  if (usedBytes < 1024) return '$usedBytes B$cap';
  return '${(usedBytes / 1024).toStringAsFixed(0)} KB$cap';
}
