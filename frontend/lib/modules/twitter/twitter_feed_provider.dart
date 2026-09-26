import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/profile.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'feed_page_size.dart';

class TwitterFeedState {
  const TwitterFeedState({this.posts = const <Post>[], this.loading = false});

  final List<Post> posts;
  final bool loading;

  TwitterFeedState copyWith({List<Post>? posts, bool? loading}) {
    return TwitterFeedState(
      posts: posts ?? this.posts,
      loading: loading ?? this.loading,
    );
  }
}

final twitterFeedProvider =
    NotifierProvider<TwitterFeedController, TwitterFeedState>(
      TwitterFeedController.new,
    );

class TwitterFeedController extends Notifier<TwitterFeedState> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestCounter = 0;

  @override
  TwitterFeedState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestInitialFeed());
    return const TwitterFeedState(posts: <Post>[], loading: true);
  }

  /// Re-runs the feed query — called after an action changes a post's
  /// on-screen aggregate (e.g. rating it through the compass), so the
  /// badges re-render from fresh data instead of the stale copy.
  Future<void> refreshFeed() => _requestInitialFeed();

  Future<void> _requestInitialFeed() async {
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: _nextRequestId(),
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.twitterFeedGet,
              type: EngineOperationType.query,
              payload: const <String, Object?>{
                // Viewport-computed page (spec Q13), not a fixed 40:
                // the shared default (no BuildContext to measure from
                // here); the backend ceiling clamps the top.
                'limit': defaultFeedPageSize,
              },
            ),
          );
    } catch (_) {
      // keep local fallback data
    }
  }


  Future<void> createPost({
    required String content,
    List<String>? tags,
    List<MediaAttachment>? media,
    String? mentionsPostId,
  }) async {
    final Post localPost = Post(
      id: 'local-${DateTime.now().microsecondsSinceEpoch}',
      author: const Profile(pubkey: 'hyfae:me', nickname: 'you', wotScore: 4.0),
      content: content,
      timestamp: DateTime.now(),
      wotScore: 4.0,
      tags: tags ?? const [],
      media: media ?? const [],
    );
    state = state.copyWith(posts: <Post>[localPost, ...state.posts]);

    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: _nextRequestId(),
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.twitterPostCreate,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'content': content,
                if (tags != null && tags.isNotEmpty) 'tags': tags,
                if (media != null && media.isNotEmpty)
                  'media': media.map((m) => m.toJson()).toList(),
                if (mentionsPostId != null && mentionsPostId.isNotEmpty)
                  'mentionsPostId': mentionsPostId,
              },
            ),
          );
    } catch (_) {
      // local-first create flow
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'post') {
      return;
    }

    if (event.operation == BackendEndpoints.twitterPostCreate && event.type == 'result') {
      // The optimistic local post above was built from the create response,
      // which reflects only what we uploaded. Re-fetching the feed (like the
      // repost handler below) replaces it with the stored, engagement-complete
      // post instead of trying to patch fields we don't have here.
      _requestInitialFeed();
    }

    if (event.operation == BackendEndpoints.twitterPostRepost && event.type == 'result') {
      _requestInitialFeed();
    }

    if (event.operation == BackendEndpoints.twitterFeedGet && event.type == 'result') {
      final Object? posts = event.payload['posts'];
      final List<Post> parsed = (posts as List?)?.whereType<Map>()
              .map((Map item) => PostSerializer.fromJson(item.cast<String, Object?>()))
              .toList(growable: false) ??
          <Post>[];
      state = state.copyWith(
        loading: false,
        posts: parsed,
      );
    }
  }


  int _nextRequestId() => ++_requestCounter;
}
