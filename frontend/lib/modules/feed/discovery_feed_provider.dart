import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../shared/providers/session_data_cache.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_page_size.dart';
import 'post_ingested_signal_provider.dart';
import 'hidden_feed_summary.dart';
import 'feed_provider.dart';

/// The Discovery rail slice's feed (implicit-endorsement ticket 05):
/// the bounded cold-start ring — stranger kind:1 posts sampled by the
/// backend's third pump sub, stored flagged and excluded from every
/// ordinary feed (spec Q21: never silently mixed; the Discovery chip is
/// the one place they surface). The wire op is post.discoveryFeed,
/// which returns the same PostWithEngagement shape the ordinary feeds
/// do, so a discovery card carries the compass readout and a stranger
/// is evaluable exactly like a followed author (spec Q22).
final discoveryFeedProvider =
    NotifierProvider.autoDispose<DiscoveryFeedController, FeedState>(
      DiscoveryFeedController.new,
    );

class DiscoveryFeedController extends Notifier<FeedState> {
  /// Viewport-computed page size (spec Q13), pushed in by the feed
  /// screen; defaultFeedPageSize until a widget has measured the
  /// viewport (build runs pre-layout).
  int _pageSize = defaultFeedPageSize;

  /// Offset of the next ring page to fetch: 0 while only the head page
  /// has been loaded, then advancing by each page's length so a scroll
  /// walks the ring toward older posts (the user's report: "when I
  /// scroll down it's not updated with new posts" — the head-only page
  /// meant the scroll could never reach past the first fetch).
  int _offset = 0;

  /// True when the ring has no more pages past what's loaded — set when
  /// a page comes back short of the requested limit (or empty), reset
  /// by every refresh.
  bool _exhausted = false;

  /// The newest head read's generation. Requests and their responses
  /// both ride [EngineHelper]'s awaited query now — no event-listener
  /// bookkeeping to race — so this one int still orders the writes: a
  /// response from a superseded read (a refresh that started mid-scroll,
  /// a page-size grow) must not overwrite the newer page.
  int _generation = 0;
  final FeedIngestRefresh _ingestRefresh = FeedIngestRefresh();

  @override
  FeedState build() {
    ref.listen(postIngestedSignalProvider, (_, _) {
      if (ref.mounted) {
        unawaited(
          _ingestRefresh.run(() => ref.mounted, () => _requestDiscoveryFeed()),
        );
      }
    });
    final FeedState? cached = ref
        .read(sessionDataCacheProvider)
        .read<FeedState>('discovery-feed');
    unawaited(_requestDiscoveryFeed());
    return cached?.copyWith(loading: false) ??
        const FeedState(posts: <Post>[], loading: true);
  }

  /// Records the viewport-computed page size and refreshes when it
  /// grew (a small default page under-fills the viewport).
  void setPageSize(int size) {
    if (size <= _pageSize) {
      _pageSize = size;
      return;
    }
    _pageSize = size;
    unawaited(refresh());
  }

  /// Fetches the next ring page and appends it (the Discovery slice's
  /// scroll-to-bottom trigger). A page that comes back short of the
  /// limit marks the ring exhausted so the trigger stops firing until a
  /// refresh resets it.
  Future<void> loadMore() async {
    if (_exhausted || state.loading) return;
    state = state.copyWith(loading: true);
    await _requestDiscoveryFeed(offset: _offset);
  }

  Future<void> refresh() async {
    _offset = 0;
    _exhausted = false;
    state = state.copyWith(loading: true);
    await _requestDiscoveryFeed();
  }

  Future<void> _requestDiscoveryFeed({int offset = 0}) async {
    final int generation = ++_generation;
    final bool head = offset == 0;
    try {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.postModule,
            operation: BackendEndpoints.postDiscoveryFeed,
            payload: <String, Object?>{
              // Viewport-computed page (spec Q13): the screen pushes
              // feedPageSizeOf(context) in once it can measure; the
              // backend ceiling clamps the top. The ring itself is
              // bounded (~150), so this page is a chunk of a bounded
              // sample, never a full ring dump.
              'limit': _pageSize,
              // The scroll cursor: the page's position in the
              // newest-first ring.
              'offset': offset,
            },
            // The boot-burst discipline every other feed read keeps
            // (the user's live report: an empty Discovery that never
            // resolved). The old shape awaited the shared events
            // stream with NO timeout — a response shed by the
            // browser tier's bounded queue under the boot burst left
            // the spinner up forever and the screen blank. sendQuery
            // re-issues on a bare timeout and throws on a real
            // failure, so the state below always settles.
            retries: 2,
          );
      if (!ref.mounted || generation != _generation) return;

      final List<dynamic> rawPosts = payload['posts'] as List? ?? [];
      final List<Post> page = rawPosts
          .map(
            (raw) =>
                PostSerializer.fromJson((raw as Map).cast<String, Object?>()),
          )
          .toList(growable: false);
      if (head) {
        // The head read (build, refresh, page-size grow): a rewrite.
        state = state.copyWith(
          posts: page,
          loading: false,
          hidden: HiddenFeedSummary.fromJson(payload['hidden']),
        );
        ref.read(sessionDataCacheProvider).write('discovery-feed', state);
        _offset = page.length;
        _exhausted = page.length < _pageSize;
        return;
      }
      // A scroll page: dedupe against what's already shown — the ring
      // keeps sampling in the background, so a later page's window can
      // overlap the head page's (rows shifted by newly ingested newer
      // posts). A post is identified by its note id.
      final Set<String> shown = state.posts.map((p) => p.id).toSet();
      final List<Post> fresh = page
          .where((p) => !shown.contains(p.id))
          .toList(growable: false);
      state = state.copyWith(
        posts: <Post>[...state.posts, ...fresh],
        loading: false,
        hidden: HiddenFeedSummary.fromJson(payload['hidden']),
      );
      ref.read(sessionDataCacheProvider).write('discovery-feed', state);
      if (page.length < _pageSize) {
        _exhausted = true;
      } else {
        // The offset is the ring position CONSUMED, so it advances by the
        // page's raw length: advancing by the deduped count stalled the
        // ring whenever a page came back entirely duplicated — the same
        // window was re-fetched forever and the scroll never moved.
        _offset += page.length;
      }
    } catch (e) {
      // Named rather than silent. A failed read never blanks the feed:
      // the held posts stay (a head failure over held data keeps them; a
      // first-load failure keeps the empty list the build started with),
      // and the spinner goes — the old shape wiped the screen on every
      // failure, including an append failure mid-scroll.
      debugPrint('discovery feed fetch failed: $e');
      if (ref.mounted && generation == _generation) {
        state = state.copyWith(loading: false);
      }
    }
  }
}
