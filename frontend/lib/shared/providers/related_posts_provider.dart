import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/related_post.dart';
import '../models/serializers/post_serializer.dart';

/// The related-posts rail's read query — one provider instance per request
/// key so the composer and every post screen hold their own rail with its
/// own tag set. The backend's `post.related` op does all the selecting:
/// candidates are already-local posts matching any of a request tag's
/// literal-or-alias spelling ranked by max per-tag trust in the requester's
/// vocabulary; the only thing the UI-side has to know is to regroup on every
/// rating write, the same way the rail's own provider cache does.
///
/// [tags] — the post's tags (or the composer's). Side-effects on the backend
/// filter the requester's own posts, and [postId], when given, excludes the
/// viewed-post itself — the rail under a post never shows the post it sits
/// under; the composer's version with no [postId] is not so constrained
/// because its own post hasn't been posted yet.
final relatedPostsProvider = FutureProvider.autoDispose
    .family<List<RelatedPost>, RelatedPostsKey>((ref, key) async {
  final engine = ref.watch(engineProvider);
  // The update we want to listen to is a ratings write touching a tag
  // this rail's candidates cluster under. Rather than pre-subscribing to the
  // rating write event (which would need matching tag sets and would churn
  // every rate a user makes), we simply invalidate ourselves whenever ANY
  // rating `rate` result event lands — a tick-heavy but always-correct gate,
  // and one that matches the rail's update frequency (a rating-rate on a tag
  // that's not in this rail's tag set just refreshes to the same list).
  final sub = engine.events
      .where((e) =>
          e.module == BackendEndpoints.ratingModule &&
          e.operation == BackendEndpoints.ratingRate &&
          e.type == 'result')
      .listen((_) {
    ref.invalidateSelf();
  });
  ref.onDispose(sub.cancel);

  final payload = await EngineHelper.sendQuery(
    engine: engine,
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postRelated,
    payload: <String, Object?>{
      'tags': key.tags,
      if (key.postId != null) 'postId': key.postId,
    },
  );
  final Object? rows = payload['posts'];
  if (rows is! List) return const <RelatedPost>[];
  return rows
      .whereType<Map>()
      .map((row) {
        final rowMap = row.cast<String, Object?>();
        final Object? postObj = rowMap['post'];
        final double score = (rowMap['score'] as num?)?.toDouble() ?? 0.0;
        if (postObj is! Map) return null;
        return RelatedPost(
          post: PostSerializer.fromJson(postObj.cast<String, Object?>()),
          score: score,
        );
      })
      .whereType<RelatedPost>()
      .toList(growable: false);
});

/// Identifies one related rail: its tag set, and optionally the post the
/// rail hangs under (excluded server-side). Composer passes [tags] and no
/// post; a post page passes both.
class RelatedPostsKey {
  const RelatedPostsKey({required this.tags, this.postId});

  final List<String> tags;
  final String? postId;

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    if (other is! RelatedPostsKey) return false;
    if (postId != other.postId) return false;
    if (tags.length != other.tags.length) return false;
    for (int i = 0; i < tags.length; i++) {
      if (tags[i] != other.tags[i]) return false;
    }
    return true;
  }

  @override
  int get hashCode => Object.hash(postId, Object.hashAll(tags));
}
