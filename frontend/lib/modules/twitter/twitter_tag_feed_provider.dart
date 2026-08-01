import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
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

  @override
  TwitterFeedState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestTagFeed());
    return const TwitterFeedState(posts: <Post>[], loading: true);
  }

  Future<void> _requestTagFeed() async {
    try {
      await ref.read(engineProvider).send(
            EngineRequest(
              requestId: _nextRequestId(),
              module: 'twitter',
              operation: BackendEndpoints.twitterFeedByTag,
              type: EngineOperationType.query,
              payload: <String, Object?>{
                'tag': tag,
                'includeChildren': true,
                'limit': 40,
              },
            ),
          );
    } catch (_) {}
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'twitter') return;
    if (event.operation == BackendEndpoints.twitterFeedByTag &&
        event.type == 'result') {
      final List<dynamic> rawItems = event.payload['items'] as List? ?? [];
      final List<Post> posts = rawItems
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
