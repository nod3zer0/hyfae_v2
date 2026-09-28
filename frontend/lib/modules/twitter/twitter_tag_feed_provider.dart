import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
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
