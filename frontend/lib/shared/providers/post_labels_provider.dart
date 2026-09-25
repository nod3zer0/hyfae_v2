import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One label on one post, as this viewer sees it (moderation.postLabels).
///
/// The backend splits a post's labels by whether the viewer's WoT trusts
/// the labeler (score >= 0.1, the engine's own negligible-edge threshold);
/// untrusted labels exist but never affect what this viewer sees rendered
/// (ADR 0022: a stranger's flag has no effect). This model carries both
/// sides so a surface can choose to show the split — the post card badge
/// reads trusted only.
class PostLabelView {
  const PostLabelView({
    required this.namespace,
    required this.value,
    required this.reason,
    required this.labelerPubkey,
    required this.flaggerTrust,
  });

  factory PostLabelView.fromJson(Map<String, Object?> row) {
    // The wire row embeds repository.PostLabel flattened alongside the
    // flaggerTrust wrapper field.
    String str(Object? key, Object? fallbackKey) =>
        (row[key] ?? row[fallbackKey]) as String? ?? '';
    return PostLabelView(
      namespace: str('Namespace', 'namespace'),
      value: str('Value', 'value'),
      reason: str('Reason', 'reason'),
      labelerPubkey: str('LabelerPubkey', 'labelerPubkey'),
      flaggerTrust: (row['FlaggerTrust'] as num? ?? 0).toDouble(),
    );
  }

  /// One of "ugc" (warning), "annotation" (neutral note), "appreciation"
  /// (positive signal) — the mechanism-level severity, ADR 0022 as amended.
  final String namespace;

  /// Open vocabulary under the namespace: the starter set (spam,
  /// cw-violence, well-sourced, ...) is interoperable, any other string
  /// is valid and renders generically per ADR 0010's accept-and-normalise.
  final String value;
  final String reason;
  final String labelerPubkey;

  /// This node's overall trust in the labeler (0 = stranger/self), only
  /// meaningful on the trusted side of the split.
  final double flaggerTrust;

  bool get isWarning => namespace == 'ugc';
  bool get isPositive => namespace == 'appreciation';
}

/// The trusted labels on one post, read via moderation.postLabels. A
/// FutureProvider (not a Notifier) because there is nothing to write
/// here: the sheet's flag submission invalidates this provider, and the
/// next read picks up the viewer's own label — trusted outright, since
/// handlePostLabels trusts the viewer's own labels at score 1.
final postLabelsProvider = FutureProvider.autoDispose
    .family<List<PostLabelView>, String>((ref, postId) async {
  final engine = ref.watch(engineProvider);
  final payload = await EngineHelper.sendQuery(
    engine: engine,
    module: BackendEndpoints.moderationModule,
    operation: BackendEndpoints.moderationPostLabels,
    payload: <String, Object?>{'postId': postId},
  );
  final Object? trusted = payload['trusted'];
  if (trusted is! List) return const <PostLabelView>[];
  return trusted
      .whereType<Map>()
      .map((row) => PostLabelView.fromJson(row.cast<String, Object?>()))
      .toList(growable: false);
});
