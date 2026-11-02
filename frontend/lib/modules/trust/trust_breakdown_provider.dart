import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import 'rating_service.dart';

/// The family key for the trust-breakdown sheet's per-tag read: the
/// author whose trust is being explained and the tag axis. A record
/// handle so the cache key compares by value - the sheet's chips tap
/// between tags and each tap must land on the same cached answer, not
/// on a fresh provider per list identity.
typedef TrustBreakdownKey = ({String person, String tag});

/// One tag's fan-in rows for the trust-breakdown sheet
/// (rating.trustBreakdown). Null is the honest absent state - neither
/// self nor any admitted peer speaks about this person under this
/// tag - and the widget renders a sentence for it, never a zero badge
/// (the absent-means-absent rule). autoDispose: the number is the
/// live engine's, so a reopened sheet re-reads a live engine rather
/// than answering from whatever the feed happened to cache.
final trustBreakdownProvider = FutureProvider.autoDispose
    .family<TrustBreakdownTag?, TrustBreakdownKey>((ref, key) async {
      final engine = ref.watch(engineProvider);
      final Map<String, TrustBreakdownTag> tags =
          await RatingService.trustBreakdown(
            engine: engine,
            person: key.person,
            tags: <String>[key.tag],
          );
      final TrustBreakdownTag? tag = tags[key.tag];
      if (tag == null || !tag.explained) return null;
      return tag;
    });
