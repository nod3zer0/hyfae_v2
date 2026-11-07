import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/blocked_tags_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../profile/mutes_provider.dart';

class HiddenMutedAuthor {
  const HiddenMutedAuthor({
    required this.pubkey,
    required this.mutedAt,
    required this.undoAction,
  });

  factory HiddenMutedAuthor.fromJson(Map<String, Object?> json) =>
      HiddenMutedAuthor(
        pubkey: json['pubkey']?.toString() ?? '',
        mutedAt: (json['mutedAt'] as num?)?.toInt() ?? 0,
        undoAction: json['undoAction']?.toString() ?? '',
      );

  final String pubkey;
  final int mutedAt;
  final String undoAction;
}

class HiddenBlockedTag {
  const HiddenBlockedTag({
    required this.tag,
    required this.blockedAt,
    required this.tombstones,
    required this.undoAction,
  });

  factory HiddenBlockedTag.fromJson(Map<String, Object?> json) =>
      HiddenBlockedTag(
        tag: json['tag']?.toString() ?? '',
        blockedAt: (json['blockedAt'] as num?)?.toInt() ?? 0,
        tombstones: (json['tombstones'] as num?)?.toInt() ?? 0,
        undoAction: json['undoAction']?.toString() ?? '',
      );

  final String tag;
  final int blockedAt;
  final int tombstones;
  final String undoAction;
}

class HiddenContentLog {
  const HiddenContentLog({
    this.mutedAuthors = const <HiddenMutedAuthor>[],
    this.blockedTags = const <HiddenBlockedTag>[],
  });

  factory HiddenContentLog.fromJson(Map<String, Object?> json) {
    List<T> rows<T>(String key, T Function(Map<String, Object?>) decode) =>
        (json[key] as List? ?? const <Object?>[])
            .whereType<Map>()
            .map((Map row) => decode(row.cast<String, Object?>()))
            .toList(growable: false);
    return HiddenContentLog(
      mutedAuthors: rows<HiddenMutedAuthor>(
        'mutedAuthors',
        HiddenMutedAuthor.fromJson,
      ),
      blockedTags: rows<HiddenBlockedTag>(
        'blockedTags',
        HiddenBlockedTag.fromJson,
      ),
    );
  }

  final List<HiddenMutedAuthor> mutedAuthors;
  final List<HiddenBlockedTag> blockedTags;

  bool get isEmpty => mutedAuthors.isEmpty && blockedTags.isEmpty;
}

final hiddenContentLogProvider =
    NotifierProvider.autoDispose<
      HiddenContentLogController,
      AsyncValue<HiddenContentLog>
    >(HiddenContentLogController.new);

class HiddenContentLogController
    extends Notifier<AsyncValue<HiddenContentLog>> {
  int _generation = 0;

  @override
  AsyncValue<HiddenContentLog> build() {
    unawaited(refresh());
    return const AsyncValue<HiddenContentLog>.loading();
  }

  Future<void> refresh() async {
    final int generation = ++_generation;
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationHiddenLog,
      );
      if (!ref.mounted || generation != _generation) return;
      state = AsyncValue<HiddenContentLog>.data(
        HiddenContentLog.fromJson(payload),
      );
    } catch (error, stackTrace) {
      if (!ref.mounted || generation != _generation) return;
      state = AsyncValue<HiddenContentLog>.error(error, stackTrace);
    }
  }

  Future<void> unmute(HiddenMutedAuthor row) async {
    assert(row.undoAction == BackendEndpoints.moderationUnmute);
    await ref
        .read(mutesProvider.notifier)
        .unmute(row.pubkey, target: row.pubkey);
    await refresh();
  }

  Future<void> unblock(HiddenBlockedTag row) async {
    assert(row.undoAction == 'unblockTag');
    final bool applied = await ref
        .read(blockedTagsProvider.notifier)
        .unblockTag(row.tag);
    if (!applied) {
      throw StateError('The tag could not be unblocked.');
    }
    await refresh();
  }
}
