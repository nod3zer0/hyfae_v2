import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import 'post_labels_provider.dart';

/// One label on one attachment hash, as this viewer's WoT reads it.
class MediaLabelView {
  const MediaLabelView({
    required this.sha256,
    required this.namespace,
    required this.value,
    required this.reason,
    required this.labelerPubkey,
    required this.flaggerTrust,
  });

  factory MediaLabelView.fromJson(Map<String, Object?> row) {
    String str(String lower, String upper) =>
        (row[lower] ?? row[upper]) as String? ?? '';
    return MediaLabelView(
      sha256: str('sha256', 'SHA256'),
      namespace: str('namespace', 'Namespace'),
      value: str('value', 'Value'),
      reason: str('reason', 'Reason'),
      labelerPubkey: str('labelerPubkey', 'LabelerPubkey'),
      flaggerTrust: ((row['flaggerTrust'] ?? row['FlaggerTrust']) as num? ?? 0)
          .toDouble(),
    );
  }

  final String sha256;
  final String namespace;
  final String value;
  final String reason;
  final String labelerPubkey;
  final double flaggerTrust;

  bool get isContentWarning =>
      moderationEffectFor(value) == ModerationEffect.blur;
}

class MediaFlagsView {
  const MediaFlagsView({
    required this.trusted,
    required this.untrusted,
    this.cwBlur = const <String>{},
  });

  factory MediaFlagsView.fromJson(Map<String, Object?> payload) {
    List<MediaLabelView> rows(String key) =>
        (payload[key] as List<Object?>? ?? const <Object?>[])
            .whereType<Map>()
            .map((row) => MediaLabelView.fromJson(row.cast<String, Object?>()))
            .toList(growable: false);
    return MediaFlagsView(
      trusted: rows('trusted'),
      untrusted: rows('untrusted'),
      // The categories whose warnings blur (the engine's verdict, the
      // same flipped default the post paths answer).
      cwBlur: <String>{
        for (final Object? row in payload['cwBlur'] as List? ?? const [])
          if (row != null) row.toString(),
      },
    );
  }

  static const empty = MediaFlagsView(
    trusted: <MediaLabelView>[],
    untrusted: <MediaLabelView>[],
  );

  final List<MediaLabelView> trusted;
  final List<MediaLabelView> untrusted;

  /// The cw categories whose warnings blur for this viewer (the
  /// engine's verdict — explicit demotions only; see [blurs]).
  final Set<String> cwBlur;

  MediaLabelView? get contentWarning {
    for (final label in trusted) {
      if (label.isContentWarning) return label;
    }
    return null;
  }

  /// Whether the content warning actually blurs for this viewer: a
  /// cw-* label blurs only when the viewer's settings demoted its
  /// category (the flipped default — an unlisted category shows); a
  /// non-cw blur value (nsfw) acts as before.
  bool blurs(MediaLabelView label) {
    if (label.value.startsWith('cw-')) {
      return cwBlur.contains(
        label.value.substring('cw-'.length).toLowerCase(),
      );
    }
    return label.isContentWarning;
  }
}

/// One applied-tier community proposal derived from attachment labels. It is a
/// candidate for the viewer's own repair claim, never an author-tag mutation.
class MediaTagSuggestionView {
  const MediaTagSuggestionView({
    required this.tag,
    required this.tally,
    required this.flagCount,
  });

  factory MediaTagSuggestionView.fromJson(Map<String, Object?> row) {
    return MediaTagSuggestionView(
      tag: row['tag'] as String? ?? '',
      tally: (row['tally'] as num? ?? 0).toDouble(),
      flagCount: (row['flagCount'] as num? ?? 0).toInt(),
    );
  }

  final String tag;
  final double tally;
  final int flagCount;
}

final mediaTagSuggestionsProvider = FutureProvider.autoDispose
    .family<List<MediaTagSuggestionView>, String>((ref, postId) async {
      final payload = await ref.watch(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationMediaTagSuggestions,
        payload: <String, Object?>{'postId': postId},
        retries: 2,
      );
      return (payload['suggestions'] as List<Object?>? ?? const <Object?>[])
          .whereType<Map>()
          .map(
            (row) =>
                MediaTagSuggestionView.fromJson(row.cast<String, Object?>()),
          )
          .where((suggestion) => suggestion.tag.isNotEmpty)
          .toList(growable: false);
    });

/// Per-hash reads keep an untrusted label from affecting one attachment and
/// prevent one image's warning from leaking onto its siblings in the same post.
final mediaFlagsProvider = FutureProvider.autoDispose
    .family<MediaFlagsView, String>((ref, sha256) async {
      final payload = await ref.watch(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationMediaFlags,
        payload: <String, Object?>{'sha256': sha256},
        retries: 2,
      );
      return MediaFlagsView.fromJson(payload);
    });
