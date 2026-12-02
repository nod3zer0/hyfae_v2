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
    required this.trust,
  });

  final String tag;

  /// Mean of this viewer's own quality ratings of the author's posts
  /// carrying [tag], 0..1. Unrated tags are absent, not zero.
  final double avgQuality;

  /// How many of the author's posts this viewer rated under [tag].
  final int count;

  /// The viewer's materialised trust in the author under [tag]
  /// (wot.GetScore, 0..1, trust-surfacing ticket 01) — the radar
  /// spoke. Null when the viewer never established trust under the
  /// tag (distinct from a computed 0 the way avgQuality's absence is).
  final double? trust;
}

/// The viewer-relative expertise read (ui-rework ticket 11, Q7):
/// `rating.history` filtered to one ratee, aggregated per tag in Dart —
/// the wire carries per-post rows (agreement, quality, tags), and the
/// aggregation is the viewer's own computation, exactly where it
/// belongs. Empty person means the viewer's whole history (the own
/// profile's "your ratings by tag" section).
///
/// Trust scores (trust-surfacing ticket 01) come from the same
/// history's tags through `rating.trustForPerson`, batched — and the
/// radar's axis set is the union of the two, so an author trusted
/// under a tag via setTrust (no rated post yet) still gets its spoke.
final expertiseProvider = FutureProvider.autoDispose
    .family<List<ExpertiseView>, String>((ref, person) async {
      final engine = ref.watch(engineProvider);
      final List<RatingHistoryItem> items = await RatingService.history(
        engine: engine,
        person: person,
      );
      final Map<String, List<double>> byTag = <String, List<double>>{};
      for (final RatingHistoryItem item in items) {
        for (final String tag in item.tags) {
          byTag.putIfAbsent(tag, () => <double>[]).add(item.quality);
        }
      }

      // Viewer trust per tag: asked for the union of history tags and the
      // author's post tags seen in history, so a setTrust-only tag still
      // appears. The backend returns only found tags. Trust is an
      // enrichment of the cloud, not its backbone — a failed fetch
      // degrades to "no radar" rather than failing the whole section.
      final List<String> tagSet = byTag.keys.toList()..sort();
      Map<String, double> trust = const <String, double>{};
      if (person.isNotEmpty) {
        try {
          trust = await RatingService.trustForPerson(
            engine: engine,
            person: person,
            tags: tagSet,
          );
        } catch (_) {
          trust = const <String, double>{};
        }
      }

      final List<ExpertiseView> out =
          <ExpertiseView>[
            for (final String tag in tagSet)
              ExpertiseView(
                tag: tag,
                avgQuality:
                    (byTag[tag]!.fold<double>(
                      0,
                      (double a, double b) => a + b,
                    ) /
                    byTag[tag]!.length),
                count: byTag[tag]!.length,
                trust: trust[tag],
              ),
          ]..sort(
            (ExpertiseView a, ExpertiseView b) => a.count != b.count
                ? b.count.compareTo(a.count)
                : a.tag.compareTo(b.tag),
          );
      return out;
    });

/// One axis of the own profile's radar (trust-surfacing ticket 01): a
/// tag and how public peers whose trust shares this node admitted
/// report trusting the viewer. The type keeps its legacy name for the
/// retained wire compatibility surface.
class FriendTrustView {
  const FriendTrustView({
    required this.tag,
    required this.score,
    required this.peers,
  });

  final String tag;
  final double score;
  final int peers;
}

/// The own-profile radar's data (rating.followedTrustOf): how followed
/// public peers trust *self* per tag. Empty means no peer has shared
/// admitted trust containing self (the honest empty state).
final friendTrustProvider = FutureProvider.autoDispose<List<FriendTrustView>>((
  ref,
) async {
  final rows = await RatingService.followedTrustOf(
    engine: ref.watch(engineProvider),
  );
  return <FriendTrustView>[
    for (final r in rows)
      FriendTrustView(tag: r.tag, score: r.score, peers: r.peers),
  ];
});
