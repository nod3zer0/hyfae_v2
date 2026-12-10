import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

class FlaggerKindCounts {
  const FlaggerKindCounts({this.held = 0, this.trusted = 0});

  factory FlaggerKindCounts.fromJson(Map<String, Object?> json) {
    return FlaggerKindCounts(
      held: (json['held'] as num?)?.toInt() ?? 0,
      trusted: (json['trusted'] as num?)?.toInt() ?? 0,
    );
  }

  final int held;
  final int trusted;
}

class FlaggerRosterItem {
  const FlaggerRosterItem({
    required this.labelerPubkey,
    this.overallTrust = 0,
    this.flagTrust = 0,
    this.postFlags = const FlaggerKindCounts(),
    this.personFlags = const FlaggerKindCounts(),
    this.mediaFlags = const FlaggerKindCounts(),
    this.actingPostFlags = 0,
    this.excludedTags = const <String>[],
  });

  factory FlaggerRosterItem.fromJson(Map<String, Object?> json) {
    Map<String, Object?> counts(String key) =>
        (json[key] as Map?)?.cast<String, Object?>() ?? const {};
    return FlaggerRosterItem(
      labelerPubkey: json['labelerPubkey']?.toString() ?? '',
      overallTrust: (json['overallTrust'] as num?)?.toDouble() ?? 0,
      flagTrust: (json['flagTrust'] as num?)?.toDouble() ?? 0,
      postFlags: FlaggerKindCounts.fromJson(counts('postFlags')),
      personFlags: FlaggerKindCounts.fromJson(counts('personFlags')),
      mediaFlags: FlaggerKindCounts.fromJson(counts('mediaFlags')),
      actingPostFlags: (json['actingPostFlags'] as num?)?.toInt() ?? 0,
      excludedTags: stringList(json['excludedTags']),
    );
  }

  final String labelerPubkey;
  final double overallTrust;
  final double flagTrust;
  final FlaggerKindCounts postFlags;
  final FlaggerKindCounts personFlags;
  final FlaggerKindCounts mediaFlags;
  final int actingPostFlags;
  final List<String> excludedTags;

  FlaggerRosterItem copyWith({List<String>? excludedTags}) {
    return FlaggerRosterItem(
      labelerPubkey: labelerPubkey,
      overallTrust: overallTrust,
      flagTrust: flagTrust,
      postFlags: postFlags,
      personFlags: personFlags,
      mediaFlags: mediaFlags,
      actingPostFlags: actingPostFlags,
      excludedTags: excludedTags ?? this.excludedTags,
    );
  }
}

class FlaggerRosterState {
  const FlaggerRosterState({
    this.items = const <FlaggerRosterItem>[],
    this.loading = true,
    this.actingIncomplete = false,
    this.error,
  });

  final List<FlaggerRosterItem> items;
  final bool loading;
  final bool actingIncomplete;
  final String? error;

  FlaggerRosterState copyWith({
    List<FlaggerRosterItem>? items,
    bool? loading,
    bool? actingIncomplete,
    Object? error = _unset,
  }) {
    return FlaggerRosterState(
      items: items ?? this.items,
      loading: loading ?? this.loading,
      actingIncomplete: actingIncomplete ?? this.actingIncomplete,
      error: identical(error, _unset) ? this.error : error as String?,
    );
  }

  static const Object _unset = Object();
}

class FlaggerFlag {
  const FlaggerFlag({
    required this.kind,
    required this.targetId,
    required this.namespace,
    required this.value,
    required this.reason,
    required this.createdAt,
    required this.acting,
    required this.effect,
    required this.weight,
    this.viewerVote,
  });

  factory FlaggerFlag.fromJson(Map<String, Object?> json) {
    final Object? vote = json['viewerVote'];
    return FlaggerFlag(
      kind: json['kind']?.toString() ?? '',
      targetId: json['targetId']?.toString() ?? '',
      namespace: json['namespace']?.toString() ?? '',
      value: json['value']?.toString() ?? '',
      reason: json['reason']?.toString() ?? '',
      createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
      viewerVote: vote is bool ? vote : null,
      acting: json['acting'] == true,
      effect: json['effect']?.toString() ?? '',
      weight: (json['weight'] as num?)?.toDouble() ?? 0,
    );
  }

  final String kind;
  final String targetId;
  final String namespace;
  final String value;
  final String reason;
  final int createdAt;
  final bool? viewerVote;
  final bool acting;
  final String effect;
  final double weight;
}

class FlaggerDetailView {
  const FlaggerDetailView({
    required this.labelerPubkey,
    this.overallTrust = 0,
    this.flagTrust = 0,
    this.excludedTags = const <String>[],
    this.flags = const <FlaggerFlag>[],
    this.actingIncomplete = false,
  });

  factory FlaggerDetailView.fromJson(Map<String, Object?> json) {
    return FlaggerDetailView(
      labelerPubkey: json['labelerPubkey']?.toString() ?? '',
      overallTrust: (json['overallTrust'] as num?)?.toDouble() ?? 0,
      flagTrust: (json['flagTrust'] as num?)?.toDouble() ?? 0,
      excludedTags: stringList(json['excludedTags']),
      flags: (json['flags'] as List? ?? const <Object?>[])
          .whereType<Map>()
          .map((row) => FlaggerFlag.fromJson(row.cast<String, Object?>()))
          .toList(growable: false),
      actingIncomplete: json['actingIncomplete'] == true,
    );
  }

  final String labelerPubkey;
  final double overallTrust;
  final double flagTrust;
  final List<String> excludedTags;
  final List<FlaggerFlag> flags;
  final bool actingIncomplete;
}

List<String> stringList(Object? raw) {
  return (raw as List? ?? const <Object?>[])
      .map((value) => value.toString())
      .toList(growable: false);
}

final flaggerRosterProvider =
    NotifierProvider.autoDispose<FlaggerRosterController, FlaggerRosterState>(
      FlaggerRosterController.new,
    );

class FlaggerRosterController extends Notifier<FlaggerRosterState> {
  int _refreshGeneration = 0;

  @override
  FlaggerRosterState build() {
    unawaited(refresh());
    return const FlaggerRosterState(loading: true);
  }

  Future<void> refresh() async {
    final int generation = ++_refreshGeneration;
    try {
      final payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationFlaggerRoster,
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
      );
      if (!ref.mounted || generation != _refreshGeneration) return;
      final items = (payload['items'] as List? ?? const <Object?>[])
          .whereType<Map>()
          .map((row) => FlaggerRosterItem.fromJson(row.cast<String, Object?>()))
          .toList(growable: false);
      state = state.copyWith(
        items: items,
        loading: false,
        actingIncomplete: payload['actingIncomplete'] == true,
        error: null,
      );
    } catch (error) {
      if (!ref.mounted || generation != _refreshGeneration) return;
      state = state.copyWith(loading: false, error: error.toString());
    }
  }

  Future<void> setExclusion(String labeler, String tag, bool excluded) async {
    final response = await ref.read(engineProvider).request(
      module: BackendEndpoints.moderationModule,
      operation: BackendEndpoints.moderationSetFlaggerExclusion,
      type: EngineOperationType.command,
      payload: <String, Object?>{
        'labeler': labeler,
        'tag': tag,
        'excluded': excluded,
      },
    );
    if (response.type == 'error') {
      throw Exception(response.payload['message'] ?? 'Command failed');
    }
    final payload = response.payload;
    if (!ref.mounted) return;
    final tags = stringList(payload['tags']);
    state = state.copyWith(
      items: state.items
          .map(
            (item) => item.labelerPubkey == labeler
                ? item.copyWith(excludedTags: tags)
                : item,
          )
          .toList(growable: false),
    );
    ref.invalidate(flaggerDetailProvider(labeler));
    await refresh();
  }
}

final flaggerDetailProvider = FutureProvider.autoDispose
    .family<FlaggerDetailView, String>((ref, labeler) async {
      final payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationFlaggerDetail,
        payload: <String, Object?>{'labeler': labeler},
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
      );
      return FlaggerDetailView.fromJson(payload);
    });
