import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import 'cohort_telemetry.dart';
import 'graph_telemetry_snapshot.dart';
import 'network_health_telemetry.dart';
import 'study_relay_host.dart';
import 'telemetry_service.dart';

/// Root-mounted field-study reporter. It queries only while sharing is
/// explicitly enabled, records changed snapshots immediately, and leaves the
/// ordinary telemetry batcher to carry ongoing session events.
final graphTelemetryBridgeProvider = Provider<GraphTelemetryReporter>((ref) {
  final reporter = GraphTelemetryReporter(ref);
  reporter.start();
  ref.onDispose(reporter.dispose);
  return reporter;
});

class GraphTelemetryReporter {
  GraphTelemetryReporter(this.ref);

  final Ref ref;
  Timer? _timer;
  bool _busy = false;
  bool _wasEnabled = false;
  int _captureCount = 0;
  Set<String> _ownRelayUrls = <String>{};
  String? _lastFingerprint;
  String? _lastCohortFingerprint;

  TelemetryService get _telemetry => TelemetryService.instance;

  void start() {
    _wasEnabled = _telemetry.shareEnabled;
    _telemetry.addListener(_telemetryChanged);
    _timer = Timer.periodic(
      const Duration(seconds: 15),
      (_) => unawaited(capture()),
    );
    unawaited(capture());
  }

  void _telemetryChanged() {
    final enabled = _telemetry.shareEnabled;
    if (!enabled) {
      _lastFingerprint = null;
      _lastCohortFingerprint = null;
      _wasEnabled = false;
      return;
    }
    // Upload status notifications must not recursively trigger graph captures
    // and flushes. Only the off-to-on transition starts an immediate capture.
    if (_wasEnabled) return;
    _wasEnabled = true;
    unawaited(capture());
  }

  Future<void> capture() async {
    if (_busy || !_telemetry.shareEnabled) return;
    _busy = true;
    try {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.rendezvousModule,
            operation: BackendEndpoints.rendezvousStudySnapshot,
            retries: 1,
          );
      final manualOwn = <String>{
        for (final row in (payload['selfRelays'] as List? ?? const <Object?>[]))
          if (row is Map && (row['url']?.toString().isNotEmpty ?? false))
            row['url'].toString(),
      };
      if (_ownRelayUrls.isEmpty || manualOwn.isNotEmpty) {
        _ownRelayUrls = manualOwn;
      }

      _captureCount++;
      var cohortChanged = false;
      if (_captureCount % 4 == 1) {
        try {
          final healthPayload = await ref
              .read(engineProvider)
              .query(
                module: BackendEndpoints.netModule,
                operation: BackendEndpoints.netState,
              );
          final indexing =
              healthPayload['indexing'] as Map<dynamic, dynamic>? ??
              const <dynamic, dynamic>{};
          final ownList =
              indexing['ownList'] as Map<dynamic, dynamic>? ??
              const <dynamic, dynamic>{};
          _ownRelayUrls = <String>{
            ..._ownRelayUrls,
            for (final url in ownList['relays'] as List? ?? const <Object?>[])
              url.toString(),
          };
          _telemetry.recordNetworkHealth(
            studyNetworkHealthFromPayload(
              healthPayload,
              _telemetry,
              _ownRelayUrls,
            ),
          );
          final cohortPayload = await ref
              .read(engineProvider)
              .query(
                module: BackendEndpoints.rendezvousModule,
                operation: BackendEndpoints.rendezvousStudyCohort,
              );
          final cohort = CohortSnapshot.fromJson(cohortPayload);
          final cohortFingerprint = jsonEncode(cohort.toJson());
          if (cohortFingerprint != _lastCohortFingerprint) {
            _lastCohortFingerprint = cohortFingerprint;
            _telemetry.recordCohort(cohort);
            cohortChanged = true;
          }
        } on Object catch (error) {
          debugPrint('network-health telemetry capture failed: $error');
        }
      }

      final snapshot = studyGraphSnapshotFromPayload(
        payload,
        _telemetry,
        ownRelayUrls: _ownRelayUrls,
      );
      final fingerprint = jsonEncode(snapshot.toJson());
      final graphChanged = fingerprint != _lastFingerprint;
      if (graphChanged) {
        _lastFingerprint = fingerprint;
        _telemetry.recordGraph(snapshot);
      }
      if (graphChanged || cohortChanged) {
        unawaited(_telemetry.flushNow());
      }
    } on Object catch (error, stack) {
      // Research instrumentation must never break the participant's app, but
      // a silent conversion failure makes the whole live view look "off".
      // Keep the diagnostic local and free of graph payload content.
      debugPrint('graph telemetry capture failed: $error\n$stack');
    } finally {
      _busy = false;
    }
  }

  void dispose() {
    _timer?.cancel();
    _telemetry.removeListener(_telemetryChanged);
  }
}

@visibleForTesting
TelemetryGraphSnapshot studyGraphSnapshotFromPayload(
  Map<String, dynamic> payload,
  TelemetryService telemetry, {
  Set<String> ownRelayUrls = const <String>{},
}) {
  String personAlias(String pubkey) =>
      telemetry.graphAlias(pubkey, prefix: 'p');
  String relayAlias(String url) => telemetry.graphAlias(url, prefix: 'r');

  final people = <TelemetryGraphPerson>[];
  for (final raw in (payload['people'] as List? ?? const <Object?>[]).take(
    250,
  )) {
    if (raw is! Map) continue;
    final row = Map<String, dynamic>.from(raw);
    final pubkey = row['pubkey']?.toString() ?? '';
    if (pubkey.isEmpty) continue;
    final tags = <String, double>{};
    final rawTags = row['trustTags'];
    if (rawTags is Map) {
      final entries = rawTags.entries.toList()
        ..sort((a, b) => a.key.toString().compareTo(b.key.toString()));
      for (final entry in entries.take(12)) {
        final tag = entry.key.toString();
        if (tag.isEmpty) continue;
        tags[tag.length > 64 ? tag.substring(0, 64) : tag] =
            (entry.value as num?)?.toDouble() ?? 0;
      }
    }
    people.add(
      TelemetryGraphPerson(
        id: personAlias(pubkey),
        followed: row['followed'] == true,
        follower: row['follower'] == true,
        trust: (row['trust'] as num?)?.toDouble() ?? 0,
        trustFound: row['trustFound'] == true,
        trustTags: tags,
        agreement: (row['agreement'] as num?)?.toDouble() ?? 0,
        agreementFound: row['agreementFound'] == true,
        following: (row['following'] as num?)?.toInt() ?? 0,
        followers: (row['followers'] as num?)?.toInt() ?? 0,
        posts: (row['posts'] as num?)?.toInt() ?? 0,
        replies: (row['replies'] as num?)?.toInt() ?? 0,
      ),
    );
  }

  final shown = <String>{'self', for (final person in people) person.id};
  final self = payload['self']?.toString() ?? '';
  final follows = <TelemetryGraphFollow>[];
  for (final raw in (payload['follows'] as List? ?? const <Object?>[])) {
    if (follows.length == 500) break;
    if (raw is! Map) continue;
    final fromRaw = raw['from']?.toString() ?? '';
    final toRaw = raw['to']?.toString() ?? '';
    if (toRaw.isEmpty) continue;
    final from = fromRaw == self ? 'self' : personAlias(fromRaw);
    final to = personAlias(toRaw);
    if (!shown.contains(from) || !shown.contains(to)) continue;
    follows.add(TelemetryGraphFollow(from: from, to: to));
  }

  final relays = <TelemetryGraphRelay>[];
  var relaysTruncated = (payload['relaysTruncated'] as num?)?.toInt() ?? 0;
  void addRelay(Map<dynamic, dynamic> row, {required bool selfRelay}) {
    final url = row['url']?.toString() ?? '';
    if (url.isEmpty) return;
    final users = <String>[
      for (final user in (row['users'] as List? ?? const <Object?>[]))
        if (shown.contains(personAlias(user.toString())))
          personAlias(user.toString()),
    ];
    final host = studyRelayHost(url);
    final id = relayAlias(url);
    final kind = row['kind']?.toString() ?? 'both';
    final disabled = selfRelay && row['disabled'] == true;
    final existingIndex = relays.indexWhere((relay) => relay.id == id);
    if (existingIndex >= 0) {
      final existing = relays[existingIndex];
      relays[existingIndex] = TelemetryGraphRelay(
        id: id,
        host: host,
        kind: existing.kind == kind ? kind : 'both',
        users: <String>{...existing.users, ...users}.toList(),
        disabled: existing.disabled || disabled,
        self: existing.self || selfRelay,
      );
      return;
    }
    if (relays.length >= 100) {
      relaysTruncated++;
      return;
    }
    relays.add(
      TelemetryGraphRelay(
        id: id,
        host: host,
        kind: kind,
        users: users,
        disabled: disabled,
        self: selfRelay,
      ),
    );
  }

  // Own relays are the participant's actual configuration and must survive a
  // large peer-advertised set. Peer rows consume only the remaining capacity.
  for (final url in ownRelayUrls) {
    addRelay(<String, Object?>{'url': url, 'kind': 'general'}, selfRelay: true);
  }
  for (final raw in (payload['selfRelays'] as List? ?? const <Object?>[])) {
    if (raw is Map) addRelay(raw, selfRelay: true);
  }
  for (final raw in (payload['relays'] as List? ?? const <Object?>[])) {
    if (raw is Map) addRelay(raw, selfRelay: false);
  }

  return TelemetryGraphSnapshot(
    people: people,
    follows: follows,
    relays: relays,
    relaysTruncated: relaysTruncated,
  );
}

@visibleForTesting
TelemetryNetworkHealthSnapshot studyNetworkHealthFromPayload(
  Map<String, dynamic> payload,
  TelemetryService telemetry,
  Set<String> selfRelayUrls,
) {
  final reading =
      payload['reading'] as Map<dynamic, dynamic>? ??
      const <dynamic, dynamic>{};
  final pending =
      reading['pending'] as Map<dynamic, dynamic>? ??
      const <dynamic, dynamic>{};
  final indexing =
      payload['indexing'] as Map<dynamic, dynamic>? ??
      const <dynamic, dynamic>{};
  final ownList =
      indexing['ownList'] as Map<dynamic, dynamic>? ??
      const <dynamic, dynamic>{};
  final ownUrls = <String>{
    ...selfRelayUrls,
    for (final url in ownList['relays'] as List? ?? const <Object?>[])
      url.toString(),
  };
  final rawRelays = reading['relays'] as List? ?? const <Object?>[];
  final relays = <TelemetryNetworkRelayHealth>[];
  final seen = <String>{};
  var relaysTruncated = 0;

  int? timestamp(Object? value) {
    if (value is! String || value.isEmpty) return null;
    final DateTime? parsed = DateTime.tryParse(value);
    if (parsed == null) return null;
    final int seconds = parsed.toUtc().millisecondsSinceEpoch ~/ 1000;
    return seconds > 0 ? seconds : null;
  }

  void addRelay(Map<dynamic, dynamic> row, {required bool selfRelay}) {
    final url = row['relay']?.toString() ?? '';
    if (url.isEmpty) return;
    final id = telemetry.graphAlias(url, prefix: 'r');
    if (!seen.add(id)) return;
    if (relays.length >= 100) {
      relaysTruncated++;
      return;
    }
    relays.add(
      TelemetryNetworkRelayHealth(
        id: id,
        host: studyRelayHost(url),
        self: selfRelay,
        connected: row['connected'] == true,
        alive: row['alive'] == true,
        userDisabled: row['userDisabled'] == true,
        subscriptions: (row['subscriptions'] as num?)?.toInt() ?? 0,
        latencyMs: (row['latencyMs'] as num?)?.toInt() ?? 0,
        usefulness: (row['usefulness'] as num?)?.toDouble() ?? 0,
        degraded: row['degraded'] == true,
        temporary: row['temporary'] == true,
        congested: row['congested'] == true,
        wipedForMe: row['wipedForMe'] == true,
        errorKind: studyNetworkErrorKind(row['lastError']?.toString()),
        lastAttemptTs: timestamp(row['lastAttempt']),
        lastSuccessTs: timestamp(row['lastSuccess']),
        lastPublishTs: timestamp(row['lastPublish']),
      ),
    );
  }

  bool isSelf(Map<dynamic, dynamic> row) =>
      ownUrls.contains(row['relay']?.toString()) || row['pinned'] == true;

  // As with the graph, preserve the participant's own rows before peer rows.
  for (final raw in rawRelays) {
    if (raw is Map && isSelf(raw)) addRelay(raw, selfRelay: true);
  }
  for (final raw in rawRelays) {
    if (raw is Map && !isSelf(raw)) addRelay(raw, selfRelay: false);
  }

  return TelemetryNetworkHealthSnapshot(
    relays: relays,
    wantedIds: (pending['wantedIds'] as num?)?.toInt() ?? 0,
    inFlightFetches: (pending['inFlightFetches'] as num?)?.toInt() ?? 0,
    relaysTruncated: relaysTruncated,
  );
}
