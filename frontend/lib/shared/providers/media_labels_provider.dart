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
  const MediaFlagsView({required this.trusted, required this.untrusted});

  factory MediaFlagsView.fromJson(Map<String, Object?> payload) {
    List<MediaLabelView> rows(String key) =>
        (payload[key] as List<Object?>? ?? const <Object?>[])
            .whereType<Map>()
            .map((row) => MediaLabelView.fromJson(row.cast<String, Object?>()))
            .toList(growable: false);
    return MediaFlagsView(
      trusted: rows('trusted'),
      untrusted: rows('untrusted'),
    );
  }

  static const empty = MediaFlagsView(
    trusted: <MediaLabelView>[],
    untrusted: <MediaLabelView>[],
  );

  final List<MediaLabelView> trusted;
  final List<MediaLabelView> untrusted;

  MediaLabelView? get contentWarning {
    for (final label in trusted) {
      if (label.isContentWarning) return label;
    }
    return null;
  }
}

/// Per-hash reads keep an untrusted label from affecting one attachment and
/// prevent one image's warning from leaking onto its siblings in the same post.
final mediaFlagsProvider = FutureProvider.autoDispose
    .family<MediaFlagsView, String>((ref, sha256) async {
      final payload = await EngineHelper.sendQuery(
        engine: ref.watch(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationMediaFlags,
        payload: <String, Object?>{'sha256': sha256},
        retries: 2,
      );
      return MediaFlagsView.fromJson(payload);
    });
