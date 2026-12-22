import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'post_ingested_signal_provider.dart';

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
      // The census is a 60-second cache, not a per-frame read: the tailoring
      // consumer watches it on every feed build, and an autoDispose family
      // with retries re-fired the read per build during the idle storm
      // (15 timeouts/30s in the 17:0x live run). The cache key is the
      // limit, matching the family parameter; the clock is the engine's
      // own signal — every post.ingested tick ages the cache past its
      // window and the next watch re-reads.
      final tick = ref.watch(postIngestedSignalProvider);
      final cached = _trendingCache[limit];
      if (cached != null &&
          tick - cached.tick < _trendingCacheTicks &&
          DateTime.now().difference(cached.at) < _trendingCacheWindow) {
        return cached.rows;
      }
      final DateTime? retryAfter = _trendingRetryAfter[limit];
      if (retryAfter != null && DateTime.now().isBefore(retryAfter)) {
        if (cached != null) return cached.rows;
        final Object? error = _trendingErrors[limit];
        if (error != null) throw error;
      }
      try {
        final Map<String, Object?> payload = await ref
            .watch(engineProvider)
            .query(
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.postTrendingTags,
              payload: <String, Object?>{if (limit > 0) 'limit': limit},
              // Boot-window congestion: the read re-issues idempotently.
              retries: 2,
            );
        final Object? raw = payload['tags'];
        if (raw is! List) return const <TrendingTagView>[];
        final rows = raw
            .whereType<Map>()
            .map((row) => TrendingTagView.fromJson(row.cast<String, Object?>()))
            .toList(growable: false);
        _trendingCache[limit] = _TrendingCacheEntry(
          tick: tick,
          at: DateTime.now(),
          rows: rows,
        );
        _trendingRetryAfter.remove(limit);
        _trendingErrors.remove(limit);
        return rows;
      } catch (error) {
        // A slow/failing read must not become a per-ingest retry loop. Keep the
        // previous rows when available and preserve the last error otherwise.
        _trendingRetryAfter[limit] = DateTime.now().add(
          _trendingFailureBackoff,
        );
        _trendingErrors[limit] = error;
        rethrow;
      }
    });

class _TrendingCacheEntry {
  const _TrendingCacheEntry({
    required this.tick,
    required this.at,
    required this.rows,
  });
  final int tick;
  final DateTime at;
  final List<TrendingTagView> rows;
}

final _trendingCache = <int, _TrendingCacheEntry>{};
final _trendingRetryAfter = <int, DateTime>{};
final _trendingErrors = <int, Object>{};
const _trendingCacheTicks = 20; // ingest signals between refreshes
const _trendingCacheWindow = Duration(seconds: 60);
const _trendingFailureBackoff = Duration(seconds: 10);
