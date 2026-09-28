import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_page_size.dart';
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

  @override
  TwitterFeedState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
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

  Future<void> _requestDiscoveryFeed() async {
    try {
      await ref.read(engineProvider).send(
            EngineRequest(
              requestId: _nextRequestId(),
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

  void _onEvent(EngineEvent event) {
    if (event.module != 'post') return;
    if (event.operation == BackendEndpoints.postDiscoveryFeed &&
        event.type == 'result') {
      // The subscription is cancelled in onDispose, but an event
      // already delivered to _onEvent races the dispose — the same
      // mounted guard the fetch path needs.
      if (!ref.mounted) return;
      final List<dynamic> rawPosts = event.payload['posts'] as List? ?? [];
      final List<Post> posts = rawPosts
          .map((raw) =>
              PostSerializer.fromJson((raw as Map).cast<String, Object?>()))
          .toList();
      state = state.copyWith(posts: posts, loading: false);
    }
  }

  Future<void> refresh() async {
    state = state.copyWith(loading: true);
    await _requestDiscoveryFeed();
  }

  int _nextRequestId() => ++_requestCounter;
}
