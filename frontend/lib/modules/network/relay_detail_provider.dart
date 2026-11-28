import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';

class RelayTagSource {
  const RelayTagSource({required this.tag, required this.kind, this.score = 0});

  final String tag;
  final String kind; // "observed" | "adopted"
  final double score;
}

/// One relay's detail readout, composed from the two reads the network view
/// already exposes: `relay.map` (the atlas row: roles, health, NIP-11
/// limitations, the AIMD pressure state, the peer verdicts, the tags it is
/// a source for) and `rendezvous.coverage.get` (this relay's slice of
/// follow coverage). Both are reads; the screen refetches on invalidate
/// like netState does, never on a timer.
class RelayDetailModel {
  const RelayDetailModel({
    required this.url,
    this.addresses = const <String>[],
    this.type,
    required this.connected,
    required this.pinned,
    required this.alive,
    required this.latencyMs,
    required this.subCount,
    required this.congested,
    required this.wipedForMe,
    required this.userDisabled,
    required this.degraded,
    required this.temporary,
    this.supportedNIPs = const <int>[],
    this.maxLimit,
    this.maxSubscriptions,
    this.authRequired = false,
    this.paymentRequired = false,
    this.monitorTopics = const <String>[],
    this.peerVerdicts = const <String, String>{},
    this.pressureReqPerSec,
    this.pressureFailures = 0,
    this.pressurePunished = false,
    this.lastError,
    this.lastSeen,
    this.lastAlive,
    this.coveredFollows,
    this.uniqueFollows,
    this.tags = const <RelayTagSource>[],
  });

  final String url;
  final List<String> addresses;
  final String? type;
  final bool connected;
  final bool pinned;
  final bool alive;
  final int latencyMs;
  final int subCount;
  final bool congested;
  final bool wipedForMe;
  final bool userDisabled;
  final bool degraded;
  final bool temporary;

  // NIP-11 limitations; null maxLimit means "not fetched", never "no
  // limits" - the map row carries the same honesty rule.
  final List<int> supportedNIPs;
  final int? maxLimit;
  final int? maxSubscriptions;
  final bool authRequired;
  final bool paymentRequired;

  final List<String> monitorTopics;
  final Map<String, String> peerVerdicts;

  // The AIMD request-pressure state: the current allowance in requests
  // per second, the consecutive failure count, and whether the state has
  // ever left the default. Null when the network layer is absent.
  final double? pressureReqPerSec;
  final int pressureFailures;
  final bool pressurePunished;

  final String? lastError;
  final DateTime? lastSeen;
  final DateTime? lastAlive;

  // The coverage contribution: how many followed authors this relay
  // carries, and how many it alone carries (the "load-bearing" number).
  final int? coveredFollows;
  final int? uniqueFollows;

  // The tags this relay is a source for, observed or adopted.
  final List<RelayTagSource> tags;

  /// Parses one relay's detail out of the two raw op payloads. Kept as a
  /// static parse so a widget test can drive it without an engine,
  /// matching NetStateSnapshot.parseForTest's idiom.
  static RelayDetailModel? parse({
    required Map<String, Object?> mapPayload,
    required Map<String, Object?> coveragePayload,
    required String relayId,
  }) {
    final List<dynamic> relays =
        (mapPayload['relays'] as List<dynamic>? ?? const <dynamic>[]);
    Map<String, Object?>? row;
    for (final dynamic r in relays) {
      if (r is Map<String, Object?> && r['id'] == relayId) {
        row = r;
        break;
      }
    }
    if (row == null) {
      return null;
    }

    // The tags whose sources name this relay, with the honest distinction
    // the map already carries: observed (this node watched traffic) vs
    // adopted (a peer signal or monitor report brought it in).
    final List<RelayTagSource> tags = <RelayTagSource>[];
    final List<dynamic> mapTags =
        (mapPayload['tags'] as List<dynamic>? ?? const <dynamic>[]);
    for (final dynamic t in mapTags) {
      if (t is! Map<String, Object?>) {
        continue;
      }
      final List<dynamic> sources =
          (t['sources'] as List<dynamic>? ?? const <dynamic>[]);
      for (final dynamic s in sources) {
        if (s is Map<String, Object?> && s['relay'] == relayId) {
          tags.add(
            RelayTagSource(
              tag: t['tag'] as String? ?? '',
              kind: s['kind'] as String? ?? 'observed',
              score: (s['score'] as num?)?.toDouble() ?? 0,
            ),
          );
        }
      }
    }

    // The relay's slice of the coverage readout, matched by URL (the
    // relay's ID is its URL everywhere the two ops meet).
    int? covered;
    int? unique;
    final List<dynamic> perRelay =
        (coveragePayload['perRelay'] as List<dynamic>? ?? const <dynamic>[]);
    for (final dynamic c in perRelay) {
      if (c is Map<String, Object?> && c['relayUrl'] == relayId) {
        covered = c['coveredCount'] as int? ?? 0;
        unique = c['uniqueCount'] as int? ?? 0;
        break;
      }
    }

    final Map<String, Object?>? facts =
        row['facts'] as Map<String, Object?>?;
    final Map<String, Object?>? pressure =
        row['pressure'] as Map<String, Object?>?;
    final int lastSeenSec = row['lastSeen'] as int? ?? 0;
    final int lastAliveSec = row['lastAlive'] as int? ?? 0;
    final Map<String, String> verdicts = <String, String>{};
    final Map<String, Object?>? rawVerdicts =
        row['peerVerdicts'] as Map<String, Object?>?;
    rawVerdicts?.forEach((k, v) => verdicts[k] = v.toString());

    return RelayDetailModel(
      url: relayId,
      addresses: (row['addresses'] as List<dynamic>? ?? const <dynamic>[])
          .whereType<String>()
          .toList(),
      type: row['type'] as String?,
      connected: row['connected'] as bool? ?? false,
      pinned: row['pinned'] as bool? ?? false,
      alive: row['alive'] as bool? ?? false,
      latencyMs: row['latencyMs'] as int? ?? 0,
      subCount: row['subCount'] as int? ?? 0,
      congested: row['congested'] as bool? ?? false,
      wipedForMe: row['wipedForMe'] as bool? ?? false,
      userDisabled: row['userDisabled'] as bool? ?? false,
      degraded: row['degraded'] as bool? ?? false,
      temporary: row['temporary'] as bool? ?? false,
      supportedNIPs: (facts?['supported_nips'] as List<dynamic>? ??
              const <dynamic>[])
          .whereType<num>()
          .map((n) => n.toInt())
          .toList(),
      maxLimit: facts?['max_limit'] as int?,
      maxSubscriptions: facts?['max_subscriptions'] as int?,
      authRequired: facts?['auth_required'] as bool? ?? false,
      paymentRequired: facts?['payment_required'] as bool? ?? false,
      monitorTopics:
          (row['monitorTopics'] as List<dynamic>? ?? const <dynamic>[])
              .whereType<String>()
              .toList(),
      peerVerdicts: verdicts,
      pressureReqPerSec: pressure == null
          ? null
          : (pressure['reqPerSec'] as num?)?.toDouble(),
      pressureFailures: pressure?['failures'] as int? ?? 0,
      pressurePunished: pressure?['punished'] as bool? ?? false,
      lastError: row['lastErr'] as String?,
      lastSeen: lastSeenSec <= 0 ? null : _fromUnix(lastSeenSec),
      lastAlive: lastAliveSec <= 0 ? null : _fromUnix(lastAliveSec),
      coveredFollows: covered,
      uniqueFollows: unique,
      tags: tags,
    );
  }

  static DateTime _fromUnix(int sec) =>
      DateTime.fromMillisecondsSinceEpoch(sec * 1000, isUtc: true);
}

/// One relay's composed detail. Fetched on demand - the page exists only
/// while a reader watches it, the same posture netState polls under.
/// Deliberately propagates failures (the coverage provider's rule): "this
/// relay never spoke to us" and "the read failed" are different statements.
final relayDetailProvider = FutureProvider.family<RelayDetailModel?, String>((
  ref,
  relayId,
) async {
  final engine = ref.watch(engineProvider);
  final results = await Future.wait(<Future<Map<String, Object?>>>[
    EngineHelper.sendQuery(
      engine: engine,
      module: BackendEndpoints.relayModule,
      operation: BackendEndpoints.relayMap,
    ),
    EngineHelper.sendQuery(
      engine: engine,
      module: BackendEndpoints.rendezvousModule,
      operation: BackendEndpoints.rendezvousCoverageGet,
    ),
  ]);
  return RelayDetailModel.parse(
    mapPayload: results[0],
    coveragePayload: results[1],
    relayId: relayId,
  );
});
