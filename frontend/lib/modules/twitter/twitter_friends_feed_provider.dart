import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import 'twitter_feed_provider.dart';

final twitterFriendsFeedProvider =
    NotifierProvider.autoDispose<TwitterFriendsFeedController, TwitterFeedState>(
      TwitterFriendsFeedController.new,
    );

class TwitterFriendsFeedController extends Notifier<TwitterFeedState> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestCounter = 0;

  @override
  TwitterFeedState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestInitialFeed());
    return const TwitterFeedState(posts: <Post>[], loading: true);
  }

  Future<void> _requestInitialFeed() async {
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: _nextRequestId(),
              module: 'twitter',
              operation: 'feed.friends',
              type: EngineOperationType.query,
              payload: const <String, Object?>{'limit': 40},
            ),
          );
    } catch (_) {
      // keep local fallback data
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'twitter') return;
    if (event.operation == 'feed.friends' && event.type == 'result') {
      final List<dynamic> rawItems = event.payload['items'] as List? ?? [];
      final List<Post> posts = rawItems
          .map((raw) => PostSerializer.fromJson(raw as Map<String, Object?>))
          .toList();
      state = state.copyWith(posts: posts, loading: false);
    }
  }

  int _nextRequestId() => ++_requestCounter;

  // Action handler for post interactions
  Future<void> sendAction({
    required String operation,
    required String postId,
    String? content,
    double? rating,
  }) async {
    final Map<String, Object?> payload = <String, Object?>{
      'postId': postId,
      if (content != null) 'content': content,
      if (rating != null) 'rating': rating,
    };

    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: _nextRequestId(),
        module: 'twitter',
        operation: operation,
        type: EngineOperationType.command,
        payload: payload,
      ),
    );
  }
}
