import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

@immutable
class RetentionLimits {
  const RetentionLimits({
    this.maxAuthoredAgeSeconds,
    this.maxUniqueItems,
    this.maxEvictableMediaBytes,
    this.maxEvictableBytes,
  });

  /// Null omits the pointer on the wire. An explicit zero remains meaningful.
  final int? maxAuthoredAgeSeconds;
  final int? maxUniqueItems;
  final int? maxEvictableMediaBytes;
  final int? maxEvictableBytes;

  factory RetentionLimits.fromJson(
    Map<String, Object?>? json,
  ) => RetentionLimits(
    maxAuthoredAgeSeconds: (json?['maxAuthoredAgeSeconds'] as num?)?.toInt(),
    maxUniqueItems: (json?['maxUniqueItems'] as num?)?.toInt(),
    maxEvictableMediaBytes: (json?['maxEvictableMediaBytes'] as num?)?.toInt(),
    maxEvictableBytes: (json?['maxEvictableBytes'] as num?)?.toInt(),
  );

  Map<String, Object?> toJson() => <String, Object?>{
    if (maxAuthoredAgeSeconds != null)
      'maxAuthoredAgeSeconds': maxAuthoredAgeSeconds,
    if (maxUniqueItems != null) 'maxUniqueItems': maxUniqueItems,
    if (maxEvictableMediaBytes != null)
      'maxEvictableMediaBytes': maxEvictableMediaBytes,
    if (maxEvictableBytes != null) 'maxEvictableBytes': maxEvictableBytes,
  };
}

@immutable
class RetentionConfig {
  const RetentionConfig({
    required this.perFriend,
    required this.perTag,
    required this.storedPosts,
    this.global = const RetentionLimits(),
    this.personDefaults = const RetentionLimits(),
    this.tagDefaults = const RetentionLimits(),
    this.scopes = const <String, RetentionLimits>{},
  });

  final int perFriend;
  final int perTag;
  final int storedPosts;
  final RetentionLimits global;
  final RetentionLimits personDefaults;
  final RetentionLimits tagDefaults;
  final Map<String, RetentionLimits> scopes;

  factory RetentionConfig.fromJson(Map<String, Object?> payload) {
    final config = _map(
      payload.containsKey('config') ? payload['config'] : payload,
    );
    final scopes = <String, RetentionLimits>{};
    final rawScopes = config['scopes'];
    if (rawScopes is Map) {
      for (final entry in rawScopes.entries) {
        scopes[entry.key.toString()] = RetentionLimits.fromJson(
          _map(entry.value),
        );
      }
    }
    return RetentionConfig(
      perFriend: _int(config['perFriend']),
      perTag: _int(config['perTag']),
      storedPosts: _int(payload['storedPosts']),
      global: RetentionLimits.fromJson(_map(config['global'])),
      personDefaults: RetentionLimits.fromJson(_map(config['personDefaults'])),
      tagDefaults: RetentionLimits.fromJson(_map(config['tagDefaults'])),
      scopes: scopes,
    );
  }

  Map<String, Object?> toJson() => <String, Object?>{
    'perFriend': perFriend,
    'perTag': perTag,
    'global': global.toJson(),
    'personDefaults': personDefaults.toJson(),
    'tagDefaults': tagDefaults.toJson(),
    if (scopes.isNotEmpty)
      'scopes': <String, Object?>{
        for (final entry in scopes.entries) entry.key: entry.value.toJson(),
      },
  };

  RetentionLimits? explicitScope(String scope) => scopes[scope];
}

@immutable
class RetentionCandidate {
  const RetentionCandidate({
    required this.objectId,
    required this.kind,
    required this.reason,
    required this.bytes,
    required this.protectedObject,
    required this.likelyRefetch,
    required this.controllingScopes,
  });
  final String objectId;
  final String kind;
  final String reason;
  final int bytes;
  final bool protectedObject;
  final bool likelyRefetch;
  final List<String> controllingScopes;
  factory RetentionCandidate.fromJson(Map<String, Object?> json) =>
      RetentionCandidate(
        objectId: json['objectId']?.toString() ?? '',
        kind: json['kind']?.toString() ?? '',
        reason: json['reason']?.toString() ?? '',
        bytes: _int(json['bytes']),
        protectedObject: json['protected'] == true,
        likelyRefetch: json['likelyRefetch'] == true,
        controllingScopes: _strings(json['controllingScopes']),
      );
}

@immutable
class RetentionScopeStatus {
  const RetentionScopeStatus({
    required this.scope,
    required this.kind,
    required this.explicit,
    required this.uniqueItems,
    required this.eligibleItems,
    required this.limits,
    required this.outOfCap,
  });
  final String scope;
  final String kind;
  final bool explicit;
  final int uniqueItems;
  final int eligibleItems;
  final RetentionLimits limits;
  final bool outOfCap;
  factory RetentionScopeStatus.fromJson(Map<String, Object?> json) =>
      RetentionScopeStatus(
        scope: json['scope']?.toString() ?? '',
        kind: json['kind']?.toString() ?? '',
        explicit: json['explicit'] == true,
        uniqueItems: _int(json['uniqueItems']),
        eligibleItems: _int(json['eligibleItems']),
        limits: RetentionLimits.fromJson(_map(json['limits'])),
        outOfCap: json['outOfCap'] == true,
      );
}

@immutable
class RetentionExecution {
  const RetentionExecution({
    required this.logicalRemoved,
    required this.orphansRemoved,
    required this.rebuildableRemoved,
    required this.skippedProtected,
    required this.partialFailures,
  });
  final int logicalRemoved;
  final int orphansRemoved;
  final int rebuildableRemoved;
  final int skippedProtected;
  final List<String> partialFailures;
  factory RetentionExecution.fromJson(Map<String, Object?> json) =>
      RetentionExecution(
        logicalRemoved: _int(json['logicalRemoved']),
        orphansRemoved: _int(json['orphansRemoved']),
        rebuildableRemoved: _int(json['rebuildableRemoved']),
        skippedProtected: _int(json['skippedProtected']),
        partialFailures: _strings(json['partialFailures']),
      );
}

@immutable
class RetentionPlan {
  const RetentionPlan({
    required this.planId,
    required this.status,
    required this.proposedConfig,
    required this.requiresConfirmation,
    required this.selected,
    required this.removed,
    required this.scopes,
    required this.uniqueCandidateCount,
    required this.excessUniqueItems,
    required this.currentEvictableMediaBytes,
    required this.targetEvictableMediaBytes,
    required this.excessEvictableMediaBytes,
    required this.mediaSelectedCount,
    required this.mediaSelectedBytes,
    required this.mediaState,
    required this.execution,
    required this.mediaRemovedBytes,
  });

  final String planId;
  final String status;
  final RetentionConfig proposedConfig;
  final bool requiresConfirmation;
  final List<RetentionCandidate> selected;
  final List<RetentionCandidate> removed;
  final List<RetentionScopeStatus> scopes;
  final int uniqueCandidateCount;
  final int excessUniqueItems;
  final int currentEvictableMediaBytes;
  final int targetEvictableMediaBytes;
  final int excessEvictableMediaBytes;
  final int mediaSelectedCount;
  final int mediaSelectedBytes;
  final String mediaState;
  final RetentionExecution execution;
  final int mediaRemovedBytes;

  int get likelyRefetchCount =>
      selected.where((candidate) => candidate.likelyRefetch).length;
  int get protectedCount =>
      selected.where((candidate) => candidate.protectedObject).length +
      removed.where((candidate) => candidate.protectedObject).length;
  bool get partial =>
      status.contains('partial') || execution.partialFailures.isNotEmpty;

  factory RetentionPlan.fromJson(Map<String, Object?> json) {
    final media = json['mediaSelected'];
    var mediaBytes = 0;
    var mediaCount = 0;
    if (media is List) {
      mediaCount = media.length;
      for (final row in media.whereType<Map>()) {
        mediaBytes += _int(row['bytes']);
      }
    }
    return RetentionPlan(
      planId: json['planId']?.toString() ?? '',
      status: json['status']?.toString() ?? '',
      proposedConfig: RetentionConfig.fromJson(_map(json['proposedConfig'])),
      requiresConfirmation: json['requiresConfirmation'] == true,
      selected: _maps(
        json['selected'],
      ).map(RetentionCandidate.fromJson).toList(growable: false),
      removed: _maps(
        json['removed'],
      ).map(RetentionCandidate.fromJson).toList(growable: false),
      scopes: _maps(
        json['scopes'],
      ).map(RetentionScopeStatus.fromJson).toList(growable: false),
      uniqueCandidateCount: _int(json['uniqueCandidateCount']),
      excessUniqueItems: _int(json['excessUniqueItems']),
      currentEvictableMediaBytes: _int(json['currentEvictableMediaBytes']),
      targetEvictableMediaBytes: _int(json['targetEvictableMediaBytes']),
      excessEvictableMediaBytes: _int(json['excessEvictableMediaBytes']),
      mediaSelectedCount: mediaCount,
      mediaSelectedBytes: mediaBytes,
      mediaState: json['mediaState']?.toString() ?? 'unavailable',
      execution: RetentionExecution.fromJson(_map(json['execution'])),
      mediaRemovedBytes: _int(json['mediaRemovedBytes']),
    );
  }
}

enum RetentionDefaultKind { global, person, tag }

@immutable
class RetentionUpdate {
  const RetentionUpdate({
    this.scope,
    this.limits,
    this.defaultKind,
    this.removeScope = false,
  });
  final String? scope;
  final RetentionLimits? limits;
  final RetentionDefaultKind? defaultKind;
  final bool removeScope;
}

@immutable
class RetentionSetResult {
  const RetentionSetResult({
    required this.status,
    required this.config,
    this.plan,
  });
  final String status;
  final RetentionConfig config;
  final RetentionPlan? plan;
  factory RetentionSetResult.fromJson(Map<String, Object?> json) =>
      RetentionSetResult(
        status: json['status']?.toString() ?? '',
        config: RetentionConfig.fromJson(json),
        plan: json['plan'] is Map
            ? RetentionPlan.fromJson(_map(json['plan']))
            : null,
      );
}

final retentionProvider =
    AsyncNotifierProvider<RetentionNotifier, RetentionConfig>(
      RetentionNotifier.new,
    );

class RetentionNotifier extends AsyncNotifier<RetentionConfig> {
  @override
  Future<RetentionConfig> build() => _fetch();

  Future<RetentionConfig> _fetch() async {
    final payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.retentionModule,
          operation: BackendEndpoints.retentionGet,
          // Boot-window congestion: the read re-issues idempotently.
          retries: 2,
        );
    return RetentionConfig.fromJson(payload);
  }

  Future<RetentionPlan> previewRetentionPolicy(RetentionUpdate change) async {
    final current = state.value ?? await future;
    final response = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.retentionModule,
          operation: BackendEndpoints.retentionPreview,
          payload: _payloadFor(current, change),
          timeout: const Duration(seconds: 30),
          // The preview re-reads the plan it previews: idempotent, and its
          // 30s window already admits a slow walk — a boot-burst timeout
          // re-issues rather than surfacing.
          retries: 2,
        );
    return RetentionPlan.fromJson(response);
  }

  Map<String, Object?> _payloadFor(
    RetentionConfig current,
    RetentionUpdate change,
  ) {
    final payload = <String, Object?>{};
    if (change.scope != null) payload['scope'] = change.scope;
    if (change.removeScope) payload['removeScope'] = true;
    if (change.limits != null) payload['limits'] = change.limits!.toJson();
    final kind = change.defaultKind;
    if (kind != null && change.limits != null) {
      final proposed = <String, Object?>{
        'perFriend': kind == RetentionDefaultKind.person
            ? (change.limits!.maxUniqueItems ?? current.perFriend)
            : current.perFriend,
        'perTag': kind == RetentionDefaultKind.tag
            ? (change.limits!.maxUniqueItems ?? current.perTag)
            : current.perTag,
        'global': kind == RetentionDefaultKind.global
            ? change.limits!.toJson()
            : current.global.toJson(),
        'personDefaults': kind == RetentionDefaultKind.person
            ? change.limits!.toJson()
            : current.personDefaults.toJson(),
        'tagDefaults': kind == RetentionDefaultKind.tag
            ? change.limits!.toJson()
            : current.tagDefaults.toJson(),
      };
      payload['config'] = proposed;
    }
    return payload;
  }

  Future<RetentionSetResult> updateRetentionPolicy(
    RetentionUpdate change,
  ) async {
    final current = state.value ?? await future;
    final response = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.retentionModule,
          operation: BackendEndpoints.retentionSet,
          payload: _payloadFor(current, change),
          timeout: const Duration(seconds: 30),
        );
    final result = RetentionSetResult.fromJson(response);
    if (result.status == 'applied') state = AsyncData(result.config);
    return result;
  }

  Future<RetentionPlan> apply(String planId) async {
    final response = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.retentionModule,
          operation: BackendEndpoints.retentionApply,
          payload: <String, Object?>{'planId': planId, 'confirm': true},
          timeout: const Duration(minutes: 3),
        );
    final plan = RetentionPlan.fromJson(response);
    state = AsyncData(plan.proposedConfig);
    return plan;
  }

  Future<RetentionConfig> cancel(String planId) async {
    final response = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.retentionModule,
          operation: BackendEndpoints.retentionCancel,
          payload: <String, Object?>{'planId': planId},
        );
    final config = RetentionConfig.fromJson(response);
    state = AsyncData(config);
    return config;
  }

  Future<void> refresh() async {
    ref.invalidateSelf();
    await future;
  }
}

Map<String, Object?> _map(Object? value) => value is Map
    ? value.map((Object? key, Object? value) => MapEntry(key.toString(), value))
    : const <String, Object?>{};

List<Map<String, Object?>> _maps(Object? value) => value is List
    ? value.whereType<Map>().map(_map).toList(growable: false)
    : const <Map<String, Object?>>[];

List<String> _strings(Object? value) => value is List
    ? value.map((Object? item) => item.toString()).toList(growable: false)
    : const <String>[];

int _int(Object? value) => (value as num?)?.toInt() ?? 0;
