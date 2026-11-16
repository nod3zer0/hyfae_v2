import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_page_size.dart';
import 'hidden_feed_summary.dart';
import 'twitter_feed_provider.dart';

/// The Discovery rail slice's feed (implicit-endorsement ticket 05):
/// the bounded cold-start ring — stranger kind:1 posts sampled by the
/// backend's third pump sub, stored flagged and excluded from every
/// ordinary feed (spec Q21: never silently mixed; the Discovery chip is
/// the one place they surface). The wire op is post.discoveryFeed,
/// which returns the same PostWithEngagement shape the ordinary feeds
/// do, so a discovery card carries the compass readout and a stranger
/// is evaluable exactly like a followed author (spec Q22).
final twitterDiscoveryFeedProvider = NotifierProvider.autoDispose<
    TwitterDiscoveryFeedController, TwitterFeedState>(
  TwitterDiscoveryFeedController.new,
);

class TwitterDiscoveryFeedController extends Notifier<TwitterFeedState> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestCounter = 0;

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

  /// The request ids whose results should append rather than replace:
  /// a loadMore's page joins the list, a refresh's head page rewrites
  /// it. Results arrive as engine events matched by requestId, so the
  /// intent has to be remembered per request.
  final Set<int> _appendRequestIds = <int>{};

  @override
  TwitterFeedState build() {

    // Network-pooling ticket 11 (bug 02): the slice keeps its loaded state
    // across navigation — re-entering a tab re-renders instantly from the
    // held page instead of a blank re-fetch.
    ref.keepAlive();    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestDiscoveryFeed());
    return const TwitterFeedState(posts: <Post>[], loading: true);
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
    final int requestId = _nextRequestId();
    if (offset > 0) {
      _appendRequestIds.add(requestId);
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
    } catch (_) {
      // Degrade to an empty ring, never a stuck spinner — matches the
      // other feed slices' failure handling. The guard: this autoDispose
      // tab can close mid-request, and a state write on the disposed
      // ref would throw (see the friends controller's note).
      if (ref.mounted) {
        state = state.copyWith(posts: <Post>[], loading: false);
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
    if (event.operation == BackendEndpoints.postDiscoveryFeed &&
        event.type == 'result') {
      // The subscription is cancelled in onDispose, but an event
      // already delivered to _onEvent races the dispose — the same
      // mounted guard the fetch path needs.
      if (!ref.mounted) return;
      final bool append = _appendRequestIds.remove(event.requestId);
      final List<dynamic> rawPosts = event.payload['posts'] as List? ?? [];
      final List<Post> page = rawPosts
          .map((raw) =>
              PostSerializer.fromJson((raw as Map).cast<String, Object?>()))
          .toList();
      if (!append) {
        // The head page (build, refresh, page-size grow): a rewrite.
        state = state.copyWith(
          posts: page,
          loading: false,
          hidden: HiddenFeedSummary.fromJson(event.payload['hidden']),
        );
        _offset = page.length;
        if (page.length < _pageSize) {
          _exhausted = true;
        }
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
        hidden: HiddenFeedSummary.fromJson(event.payload['hidden']),
      );
      if (fresh.length < _pageSize) {
        _exhausted = true;
      } else {
        _offset += fresh.length;
      }
    }
  }

  Future<void> refresh() async {
    _offset = 0;
    _exhausted = false;
    // A refresh rewrites the list, so any loadMore still in flight must
    // not append its page onto the rewritten state when it lands.
    _appendRequestIds.clear();
    state = state.copyWith(loading: true);
    await _requestDiscoveryFeed();
  }

  int _nextRequestId() => ++_requestCounter;
}
