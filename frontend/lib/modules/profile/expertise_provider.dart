import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../trust/rating_service.dart';

/// One row of viewer-relative expertise (ui-rework ticket 11): a tag and
/// how the *viewer* has rated this author's posts under it — the
/// average quality this node itself has given, never a derived or
/// global reputation (the ui-ux principle: trust is viewer-relative,
/// and ADR 0009's agreement is never blended).
class ExpertiseView {
  const ExpertiseView({
    required this.tag,
    required this.avgQuality,
    required this.count,
  });

  final String tag;

  /// Mean of this viewer's own quality ratings of the author's posts
  /// carrying [tag], 0..1. Unrated tags are absent, not zero.
  final double avgQuality;

  /// How many of the author's posts this viewer rated under [tag].
  final int count;
}

/// The viewer-relative expertise read (ui-rework ticket 11, Q7):
/// `rating.history` filtered to one ratee, aggregated per tag in Dart —
/// the wire carries per-post rows (agreement, quality, tags), and the
/// aggregation is the viewer's own computation, exactly where it
/// belongs. Empty person means the viewer's whole history (the own
/// profile's "your ratings by tag" section).
final expertiseProvider = FutureProvider.autoDispose
    .family<List<ExpertiseView>, String>((ref, person) async {
  final List<RatingHistoryItem> items = await RatingService.history(
    engine: ref.watch(engineProvider),
    person: person,
  );
  final Map<String, List<double>> byTag = <String, List<double>>{};
  for (final RatingHistoryItem item in items) {
    for (final String tag in item.tags) {
      byTag.putIfAbsent(tag, () => <double>[]).add(item.quality);
    }
  }
  final List<ExpertiseView> out = <ExpertiseView>[
    for (final MapEntry<String, List<double>> e in byTag.entries)
      ExpertiseView(
        tag: e.key,
        avgQuality: e.value.fold<double>(0, (double a, double b) => a + b) /
            e.value.length,
        count: e.value.length,
      ),
  ]..sort((ExpertiseView a, ExpertiseView b) =>
      a.count != b.count ? b.count.compareTo(a.count) : a.tag.compareTo(b.tag));
  return out;
});
