import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/blocked_tags_provider.dart';
import '../../shared/providers/post_labels_provider.dart';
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

class HiddenAppliedVerdict {
  const HiddenAppliedVerdict({
    required this.postId,
    required this.namespace,
    required this.value,
    required this.flagCount,
    required this.tally,
    required this.disagreeCount,
  });

  factory HiddenAppliedVerdict.fromJson(Map<String, Object?> json) =>
      HiddenAppliedVerdict(
        postId: json['postId']?.toString() ?? '',
        namespace: json['namespace']?.toString() ?? '',
        value: json['value']?.toString() ?? '',
        flagCount: (json['flagCount'] as num?)?.toInt() ?? 0,
        tally: (json['tally'] as num?)?.toDouble() ?? 0,
        disagreeCount: (json['disagreeCount'] as num?)?.toInt() ?? 0,
      );

  final String postId;
  final String namespace;
  final String value;
  final int flagCount;
  final double tally;
  final int disagreeCount;
}

class HiddenSuppression {
  const HiddenSuppression({
    required this.postId,
    required this.namespace,
    required this.value,
    required this.suppressedAt,
    required this.undoAction,
  });

  factory HiddenSuppression.fromJson(Map<String, Object?> json) =>
      HiddenSuppression(
        postId: json['postId']?.toString() ?? '',
        namespace: json['namespace']?.toString() ?? '',
        value: json['value']?.toString() ?? '',
        suppressedAt: (json['suppressedAt'] as num?)?.toInt() ?? 0,
        undoAction: json['undoAction']?.toString() ?? '',
      );

  final String postId;
  final String namespace;
  final String value;
  final int suppressedAt;
  final String undoAction;
}

class HiddenContentLog {
  const HiddenContentLog({
    this.mutedAuthors = const <HiddenMutedAuthor>[],
    this.blockedTags = const <HiddenBlockedTag>[],
    this.applied = const <HiddenAppliedVerdict>[],
    this.suppressions = const <HiddenSuppression>[],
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
      applied: rows<HiddenAppliedVerdict>(
        'applied',
        HiddenAppliedVerdict.fromJson,
      ),
      suppressions: rows<HiddenSuppression>(
        'suppressions',
        HiddenSuppression.fromJson,
      ),
    );
  }

  final List<HiddenMutedAuthor> mutedAuthors;
  final List<HiddenBlockedTag> blockedTags;
  final List<HiddenAppliedVerdict> applied;
  final List<HiddenSuppression> suppressions;

  bool get isEmpty =>
      mutedAuthors.isEmpty &&
      blockedTags.isEmpty &&
      applied.isEmpty &&
      suppressions.isEmpty;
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
      final Map<String, Object?> payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationHiddenLog,
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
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

  /// Re-enables one suppressed verdict (moderation ticket 12): the
  /// suppression row's undo is the same setLabelSuppression op with
  /// suppressed=false — no second reversal path.
  Future<void> unsetSuppression(HiddenSuppression row) async {
    assert(row.undoAction == 'unsetLabelSuppression');
    await setModerationLabelSuppression(
      ref.read(engineProvider),
      postId: row.postId,
      namespace: row.namespace,
      value: row.value,
      suppressed: false,
    );
    await refresh();
  }

  /// Applies one suppression from the applied-verdict row's show-anyaway
  /// action — the same op the card's disagree flow uses.
  Future<void> suppress(HiddenAppliedVerdict row) async {
    await setModerationLabelSuppression(
      ref.read(engineProvider),
      postId: row.postId,
      namespace: row.namespace,
      value: row.value,
      suppressed: true,
    );
    await refresh();
  }
}
