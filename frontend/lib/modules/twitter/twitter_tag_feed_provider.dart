import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_filter_provider.dart';
import 'feed_page_size.dart';
import 'twitter_feed_provider.dart';

final twitterTagFeedProvider = NotifierProvider.autoDispose
    .family<TwitterTagFeedController, TwitterFeedState, String>(
  (String tag) => TwitterTagFeedController(tag),
);

class TwitterTagFeedController extends Notifier<TwitterFeedState> {
  TwitterTagFeedController(this.tag);

  final String tag;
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
    // The feed builder (main-functions ticket 04): the tag feed's
    // default experience is COMPOSED, not recency-stacked — the
    // dials' current positions ride every request as composition
    // params, and a dial move re-requests (live composition cannot
    // be honored by resorting a fixed batch).
    ref.listen(feedFilterProvider, (FeedFilterState? _, FeedFilterState next) {
      unawaited(refresh());
    });
    unawaited(_requestTagFeed());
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

  Future<void> _requestTagFeed() async {
    // The dials re-meant as composition params (ticket 04's answer 4):
    // quality -> the soft floor, agreement -> the split, trust -> the
    // BoD share, recency -> the window. Neutral dials send the
    // backend's defaults by omitting the overrides — the neutral
    // position is the ticket's default composition (floor 0.4,
    // BoD 0.3, even split, window 30), not "unranked".
    final Map<String, Object?> rank =
        ref.read(feedFilterProvider).filter.toRankParams();
    try {
      await ref.read(engineProvider).send(
            EngineRequest(
              requestId: _nextRequestId(),
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.twitterFeedGet,
              type: EngineOperationType.query,
              payload: <String, Object?>{
                'tag': tag,
                // Viewport-computed page (spec Q13): the screen pushes
                // feedPageSizeOf(context) in once it can measure; the
                // backend ceiling clamps the top.
                'limit': _pageSize,
                if (rank.isNotEmpty) 'rank': rank,
              },
            ),
          );
    } catch (_) {}
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'post') return;
    if (event.operation == BackendEndpoints.twitterFeedGet &&
        event.type == 'result') {
      // An in-flight event can be delivered in the same window the
      // autoDispose family disposes this instance (a tag chip un-tap,
      // screen pop) — guard the state write the same way the fetch
      // paths do.
      if (!ref.mounted) return;
      final List<dynamic> rawPosts = event.payload['posts'] as List? ?? [];
      final List<Post> posts = rawPosts
          .map((raw) => PostSerializer.fromJson(raw as Map<String, Object?>))
          .toList();
      state = state.copyWith(posts: posts, loading: false);
    }
  }

  Future<void> refresh() async {
    state = state.copyWith(loading: true);
    await _requestTagFeed();
  }

  int _nextRequestId() => ++_requestCounter;
}
