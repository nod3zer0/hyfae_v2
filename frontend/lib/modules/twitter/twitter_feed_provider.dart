import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/profile.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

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

  Future<void> _requestInitialFeed() async {
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: _nextRequestId(),
              module: 'twitter',
              operation: BackendEndpoints.twitterFeedGet,
              type: EngineOperationType.query,
              payload: const <String, Object?>{'limit': 40},
            ),
          );
    } catch (_) {
      // keep local fallback data
    }
  }

  Future<void> sendAction({
    required String operation,
    required String postId,
    int? rating,
    String? content,
    double? intentX,
    double? intentY,
  }) async {
    _applyOptimisticAction(
      operation: operation,
      postId: postId,
      rating: rating,
    );

    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: _nextRequestId(),
              module: 'twitter',
              operation: operation,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'postId': postId,
                if (rating != null) 'wotRating': rating,
                if (content != null) 'content': content,
                if (intentX != null && intentY != null) 'intentX': intentX,
                if (intentX != null && intentY != null) 'intentY': intentY,
              },
            ),
          );
    } catch (_) {
      // keep optimistic UI in local/demo mode
    }
  }

  Future<void> createPost({
    required String content,
    List<String>? tags,
    double? intentX,
    double? intentY,
    List<MediaAttachment>? media,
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
              module: 'twitter',
              operation: BackendEndpoints.twitterPostCreate,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'content': content,
                if (tags != null && tags.isNotEmpty) 'tags': tags,
                if (intentX != null && intentY != null) 'intentX': intentX,
                if (intentX != null && intentY != null) 'intentY': intentY,
                if (media != null && media.isNotEmpty)
                  'media': media.map((m) => m.toJson()).toList(),
              },
            ),
          );
    } catch (_) {
      // local-first create flow
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'twitter') {
      return;
    }

    if (event.operation == BackendEndpoints.twitterPostCreate && event.type == 'result') {
      // The optimistic local post above was built purely from the upload
      // response, before any server-side media resolution ever ran (see
      // pkg/twitter/twitter.go's resolveMediaURL, only invoked when
      // building feed responses) — post.create's own response doesn't
      // include resolved media either. Re-fetching the feed (like the
      // repost handler below already does) replaces it with the real,
      // backend-resolved post instead of trying to patch fields we don't
      // have here.
      _requestInitialFeed();
    }

    if (event.operation == BackendEndpoints.twitterPostRepost && event.type == 'result') {
      _requestInitialFeed();
    }

    if (event.operation == BackendEndpoints.twitterFeedGet && event.type == 'result') {
      final Object? items = event.payload['items'];
      final List<Post> parsed = (items as List?)?.whereType<Map>()
              .map((Map item) => PostSerializer.fromJson(item.cast<String, Object?>()))
              .toList(growable: false) ??
          <Post>[];
      state = state.copyWith(
        loading: false,
        posts: parsed,
      );
    }

    // Disabled auto-insertion of new posts to avoid disrupting reading
    // TODO: Add a "New posts available" banner with manual refresh instead
    // if (event.operation == BackendEndpoints.eventNew && event.type == 'event') {
    //   final Object? raw = event.payload['item'];
    //   if (raw is Map<String, Object?>) {
    //     final Post post = PostSerializer.fromJson(raw);
    //     state = state.copyWith(posts: <Post>[post, ...state.posts]);
    //   }
    // }
  }

  void _applyOptimisticAction({
    required String operation,
    required String postId,
    int? rating,
  }) {
    final List<Post> updated = state.posts
        .map((Post post) {
          if (post.id != postId) {
            return post;
          }

          if (operation == BackendEndpoints.twitterPostLike) {
            return post.copyWith(
              likeCount: post.likeCount + 1,
              wotScore: _nextWot(post.wotScore, rating),
            );
          }

          if (operation == BackendEndpoints.twitterPostRepost) {
            return post.copyWith(
              repostCount: post.repostCount + 1,
              wotScore: _nextWot(post.wotScore, rating),
              isBoostedByNetwork: true,
            );
          }

          if (operation == BackendEndpoints.twitterPostReply || operation == BackendEndpoints.redditPostComment) {
            return post.copyWith(
              replyCount: post.replyCount + 1,
              wotScore: _nextWot(post.wotScore, rating),
            );
          }

          return post;
        })
        .toList(growable: false);

    state = state.copyWith(posts: updated);
  }

  double _nextWot(double? current, int? rating) {
    if (rating == null) {
      return current ?? 3;
    }
    if (current == null) {
      return rating.toDouble();
    }
    return (current + rating) / 2;
  }

  int _nextRequestId() => ++_requestCounter;
}
