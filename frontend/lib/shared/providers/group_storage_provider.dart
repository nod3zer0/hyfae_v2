import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/storage_models.dart';
import 'retention_provider.dart';
import 'storage_provider.dart';

@immutable
class GroupPolicy {
  const GroupPolicy({
    required this.groupKey,
    required this.members,
    required this.scope,
    required this.limits,
    required this.current,
    required this.explicit,
    required this.inherited,
    this.inheritedFromScopes = const <String>[],
    this.conflictingScopes = const <String>[],
    this.reason = '',
    this.memberScopes = const <GroupMemberScope>[],
    this.sourcePolicies = const <GroupMemberScope>[],
  });
  final String groupKey;
  final List<String> members;
  final String scope;
  final RetentionLimits limits;
  final bool current;
  final bool explicit;
  final bool inherited;
  final List<String> inheritedFromScopes;
  final List<String> conflictingScopes;
  final String reason;
  final List<GroupMemberScope> memberScopes;
  final List<GroupMemberScope> sourcePolicies;
  bool get hasConflict => conflictingScopes.isNotEmpty;
}

class GroupMemberScope {
  const GroupMemberScope({
    required this.tag,
    required this.scope,
    required this.configured,
    required this.limits,
  });
  final String tag;
  final String scope;
  final bool configured;
  final RetentionLimits limits;
}

final acceptedGroupStorageProvider = FutureProvider.family<TagUsage?, String>((
  ref,
  key,
) async {
  final rows = await ref.watch(storageTagsProvider.future);
  for (final row in rows) {
    if (row.groupId == key) return row;
  }
  return null;
});

final acceptedGroupPolicyProvider = FutureProvider.family<GroupPolicy?, String>((
  ref,
  key,
) async {
  final response = await ref.read(engineProvider).query(
    module: BackendEndpoints.retentionModule,
    operation: BackendEndpoints.retentionGroupPolicies,
    payload: const <String, Object?>{},
    // Boot-window congestion: the read re-issues idempotently.
    retries: 2,
  );
  final resolutionErrors = _groupStrings(response['resolutionErrors']);
  if (resolutionErrors.isNotEmpty) {
    throw StateError(
      'Accepted-group resolution failed for exact tags: ${resolutionErrors.join(', ')}; literal-tag controls remain available.',
    );
  }
  for (final raw
      in response['policies'] is List
          ? response['policies'] as List
          : const <Object?>[]) {
    if (raw is! Map) continue;
    final json = raw.map((key, value) => MapEntry(key.toString(), value));
    if (json['groupKey'] != key) continue;
    final members = json['members'] is List
        ? (json['members'] as List)
              .map((value) => value.toString())
              .toList(growable: false)
        : const <String>[];
    final memberScopes = <GroupMemberScope>[];
    if (json['memberScopes'] is List) {
      for (final value in json['memberScopes'] as List) {
        if (value is! Map) continue;
        final member = value.map(
          (key, value) => MapEntry(key.toString(), value),
        );
        memberScopes.add(
          GroupMemberScope(
            tag: member['tag']?.toString() ?? '',
            scope: member['scope']?.toString() ?? '',
            configured: member['configured'] == true,
            limits: RetentionLimits.fromJson(_groupMap(member['limits'])),
          ),
        );
      }
    }
    return GroupPolicy(
      groupKey: key,
      members: members,
      scope: json['scope']?.toString() ?? '',
      limits: RetentionLimits.fromJson(_groupMap(json['effectiveLimits'])),
      current: json['current'] == true,
      explicit: json['explicit'] == true,
      inherited: json['inherited'] == true,
      inheritedFromScopes: _groupStrings(json['inheritedFromScopes']),
      conflictingScopes: _groupStrings(json['conflictingScopes']),
      reason: json['reason']?.toString() ?? '',
      memberScopes: memberScopes,
      sourcePolicies: <GroupMemberScope>[
        for (final raw
            in json['sourcePolicies'] is List
                ? json['sourcePolicies'] as List
                : const <Object?>[])
          if (raw is Map)
            GroupMemberScope(
              tag: '',
              scope: raw['scope']?.toString() ?? '',
              configured: true,
              limits: RetentionLimits.fromJson(_groupMap(raw['limits'])),
            ),
      ],
    );
  }
  return null;
});

Map<String, Object?> _groupMap(Object? value) => value is Map
    ? value.map((key, value) => MapEntry(key.toString(), value))
    : const <String, Object?>{};
List<String> _groupStrings(Object? value) => value is List
    ? value.map((item) => item.toString()).toList(growable: false)
    : const <String>[];
