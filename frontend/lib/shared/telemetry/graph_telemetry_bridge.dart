import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import 'graph_telemetry_snapshot.dart';
import 'telemetry_service.dart';

/// Root-mounted field-study reporter. It queries only while sharing is
/// explicitly enabled, records changed snapshots immediately, and leaves the
/// ordinary telemetry batcher to carry ongoing session events.
final graphTelemetryBridgeProvider = Provider<void>((ref) {
  final reporter = GraphTelemetryReporter(ref);
  reporter.start();
  ref.onDispose(reporter.dispose);
});

class GraphTelemetryReporter {
  GraphTelemetryReporter(this.ref);

  final Ref ref;
  Timer? _timer;
  bool _busy = false;
  String? _lastFingerprint;

  TelemetryService get _telemetry => TelemetryService.instance;

  void start() {
    _telemetry.addListener(_telemetryChanged);
    _timer = Timer.periodic(
      const Duration(seconds: 15),
      (_) => unawaited(capture()),
    );
    unawaited(capture());
  }

  void _telemetryChanged() {
    if (!_telemetry.shareEnabled) {
      _lastFingerprint = null;
      return;
    }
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
      final snapshot = studyGraphSnapshotFromPayload(payload, _telemetry);
      final fingerprint = jsonEncode(snapshot.toJson());
      if (fingerprint == _lastFingerprint) return;
      _lastFingerprint = fingerprint;
      _telemetry.recordGraph(snapshot);
      unawaited(_telemetry.flushNow());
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
  TelemetryService telemetry,
) {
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
  void addRelay(Map<dynamic, dynamic> row, {required bool selfRelay}) {
    if (relays.length == 100) return;
    final url = row['url']?.toString() ?? '';
    if (url.isEmpty) return;
    final users = <String>[
      for (final user in (row['users'] as List? ?? const <Object?>[]))
        if (shown.contains(personAlias(user.toString())))
          personAlias(user.toString()),
    ];
    final parsed = Uri.tryParse(url);
    var host = parsed?.host.isNotEmpty == true ? parsed!.host : url;
    if (host.length > 255) host = host.substring(0, 255);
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

  for (final raw in (payload['relays'] as List? ?? const <Object?>[])) {
    if (raw is Map) addRelay(raw, selfRelay: false);
  }
  for (final raw in (payload['selfRelays'] as List? ?? const <Object?>[])) {
    if (raw is Map) addRelay(raw, selfRelay: true);
  }

  return TelemetryGraphSnapshot(
    people: people,
    follows: follows,
    relays: relays,
  );
}
