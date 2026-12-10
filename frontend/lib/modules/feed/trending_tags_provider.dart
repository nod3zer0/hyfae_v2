import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';

/// One row of the trending read (post.trendingTags, feed tailoring): a
/// flat tag and how many held posts carried it inside the recent
/// window. A LOCAL truth over what this node ingests — the surfaces
/// reading it scope their copy to the local view ("in your network"),
/// never a global trending claim, and a count is entry into the idea
/// space, never a moderation statement (the census's own rule).
class TrendingTagView {
  const TrendingTagView({required this.tag, required this.count});

  factory TrendingTagView.fromJson(Map<String, Object?> row) {
    String str(Object? key, Object? fallbackKey) =>
        (row[key] ?? row[fallbackKey])?.toString() ?? '';
    return TrendingTagView(
      tag: str('tag', 'Tag'),
      count: int.tryParse(str('count', 'Count')) ?? 0,
    );
  }

  final String tag;
  final int count;
}

/// The recency-windowed tag census, busiest first. A FutureProvider
/// for the same reason the tag census is one: nothing to write, and
/// every consumer (activity cards, tag browser, interest picker)
/// invalidates or re-reads on its own events. The default window rides
/// the backend's own default (48h) — no surface here has a reason to
/// widen it into a lie about "all time".
final trendingTagsProvider = FutureProvider.autoDispose
    .family<List<TrendingTagView>, int>((ref, limit) async {
  final Map<String, Object?> payload = await ref.watch(engineProvider).query(
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postTrendingTags,
    payload: <String, Object?>{
      if (limit > 0) 'limit': limit,
    },
    // Boot-window congestion: the read re-issues idempotently.
    retries: 2,
  );
  final Object? raw = payload['tags'];
  if (raw is! List) return const <TrendingTagView>[];
  return raw
      .whereType<Map>()
      .map((row) => TrendingTagView.fromJson(row.cast<String, Object?>()))
      .toList(growable: false);
});
