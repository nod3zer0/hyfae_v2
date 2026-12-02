import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_page_size.dart';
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
final discoveryFeedProvider = NotifierProvider.autoDispose<
    DiscoveryFeedController, FeedState>(
  DiscoveryFeedController.new,
);

class DiscoveryFeedController extends Notifier<FeedState> {
  StreamSubscription<EngineEvent>? _subscription;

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

  /// The newest head request (build, refresh, page-size grow). Request
  /// ids are one app-wide monotonic counter now, so this single int is
  /// the whole bookkeeping: an event with this id rewrites the list, an
  /// event with a LARGER id is an append (issued after this head), and
  /// anything SMALLER is stale — an old head, or an append issued
  /// before the latest refresh — and is dropped. The old shape kept a
  /// set of append ids that refresh() cleared, which turned an in-flight
  /// append into a destructive rewrite of the freshly refreshed list,
  /// and gave stale head results no guard at all (out-of-order arrivals
  /// won).
  int _headRequestId = 0;

  @override
  FeedState build() {
    // Network-pooling ticket 11 (bug 02): the slice keeps its loaded state
    // across navigation — re-entering a tab re-renders instantly from the
    // held page instead of a blank re-fetch.
    ref.keepAlive();
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestDiscoveryFeed());
    return const FeedState(posts: <Post>[], loading: true);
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

  Future<void> _requestDiscoveryFeed({int offset = 0}) async {
    final int requestId = EngineHelper.nextRequestId();
    if (offset == 0) {
      _headRequestId = requestId;
    }
    try {
      await ref.read(engineProvider).send(
            EngineRequest(
              requestId: requestId,
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.postDiscoveryFeed,
              type: EngineOperationType.query,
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
            ),
          );
    } catch (e) {
      // Named rather than silent. A failed read never blanks the feed:
      // the held posts stay (a head failure over held data keeps them; a
      // first-load failure keeps the empty list the build started with),
      // and the spinner goes — the old shape wiped the screen on every
      // failure, including an append failure mid-scroll.
      debugPrint('discovery feed fetch failed: $e');
      if (ref.mounted) {
        state = state.copyWith(loading: false);
      }
    }
  }

  /// Fetches the next ring page and appends it (the Discovery slice's
  /// scroll-to-bottom trigger, the user's live report: scrolling the
  /// discovery feed showed no new posts because nothing re-queried past
  /// the head page). A page that comes back short of the limit marks
  /// the ring exhausted so the trigger stops firing until a refresh
  /// resets it.
  Future<void> loadMore() async {
    if (_exhausted || state.loading) return;
    state = state.copyWith(loading: true);
    await _requestDiscoveryFeed(offset: _offset);
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'post') return;
    if (event.operation != BackendEndpoints.postDiscoveryFeed) return;
    if (event.type != 'result' && event.type != 'error') return;
    // The subscription is cancelled in onDispose, but an event
    // already delivered to _onEvent races the dispose — the same
    // mounted guard the fetch path needs.
    if (!ref.mounted) return;
    final int requestId = event.requestId ?? 0;
    if (event.type == 'error') {
      // An error result must clear the spinner the same way a result
      // does — the send succeeded, so no catch runs — and only the
      // live head's error qualifies: stale ids drop below.
      if (requestId == _headRequestId) {
        state = state.copyWith(loading: false);
      }
      return;
    }
    if (requestId == _headRequestId) {
      // The head page (build, refresh, page-size grow): a rewrite.
      final List<dynamic> rawPosts = event.payload['posts'] as List? ?? [];
      final List<Post> page = rawPosts
          .map((raw) =>
              PostSerializer.fromJson((raw as Map).cast<String, Object?>()))
          .toList(growable: false);
      state = state.copyWith(
        posts: page,
        loading: false,
        hidden: HiddenFeedSummary.fromJson(event.payload['hidden']),
      );
      _offset = page.length;
      _exhausted = page.length < _pageSize;
      return;
    }
    if (requestId < _headRequestId) {
      // Stale: an old head, or an append issued before the latest
      // refresh (its window described the pre-refresh ring — appending
      // it would duplicate rows the refresh already replaced). Dropped.
      return;
    }
    // A scroll page: dedupe against what's already shown — the ring
    // keeps sampling in the background, so a later page's window can
    // overlap the head page's (rows shifted by newly ingested newer
    // posts). A post is identified by its note id.
    final List<dynamic> rawPosts = event.payload['posts'] as List? ?? [];
    final List<Post> page = rawPosts
        .map((raw) =>
            PostSerializer.fromJson((raw as Map).cast<String, Object?>()))
        .toList(growable: false);
    final Set<String> shown = state.posts.map((p) => p.id).toSet();
    final List<Post> fresh =
        page.where((p) => !shown.contains(p.id)).toList(growable: false);
    state = state.copyWith(
      posts: <Post>[...state.posts, ...fresh],
      loading: false,
      hidden: HiddenFeedSummary.fromJson(event.payload['hidden']),
    );
    if (page.length < _pageSize) {
      _exhausted = true;
    } else {
      // The offset is the ring position CONSUMED, so it advances by the
      // page's raw length: advancing by the deduped count stalled the
      // ring whenever a page came back entirely duplicated — the same
      // window was re-fetched forever and the scroll never moved.
      _offset += page.length;
    }
  }

  Future<void> refresh() async {
    _offset = 0;
    _exhausted = false;
    state = state.copyWith(loading: true);
    await _requestDiscoveryFeed();
  }
}
