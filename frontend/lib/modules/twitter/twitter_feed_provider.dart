import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/profile.dart';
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
    NotifierProvider.autoDispose<TwitterFeedController, TwitterFeedState>(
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
    return TwitterFeedState(posts: _dummyPosts(), loading: false);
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
              },
            ),
          );
    } catch (_) {
      // keep optimistic UI in local/demo mode
    }
  }

  Future<void> createPost({required String content}) async {
    final Post localPost = Post(
      id: 'local-${DateTime.now().microsecondsSinceEpoch}',
      author: const Profile(pubkey: 'hyfae:me', nickname: 'you', wotScore: 4.0),
      content: content,
      timestamp: DateTime.now(),
      wotScore: 4.0,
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
              payload: <String, Object?>{'content': content},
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

    if (event.operation == BackendEndpoints.twitterFeedGet && event.type == 'result') {
      final Object? items = event.payload['items'];
      if (items is List) {
        final List<Post> parsed = items
            .whereType<Map>()
            .map((Map item) => _postFromPayload(item.cast<String, Object?>()))
            .toList(growable: false);
        state = state.copyWith(
          loading: false,
          posts: parsed.isEmpty ? state.posts : parsed,
        );
      }
    }

    if (event.operation == BackendEndpoints.eventNew && event.type == 'event') {
      final Object? raw = event.payload['item'];
      if (raw is Map<String, Object?>) {
        final Post post = _postFromPayload(raw);
        state = state.copyWith(posts: <Post>[post, ...state.posts]);
      }
    }
  }

  List<Post> _dummyPosts() {
    final DateTime now = DateTime.now();
    return <Post>[
      Post(
        id: 'dummy-tw-1',
        author: const Profile(
          pubkey: 'hyfae:alice',
          nickname: 'alice',
          wotScore: 4.8,
        ),
        content:
            'Testing a local Hyfae build. WoT-first social UX is coming together nicely 👀',
        timestamp: now.subtract(const Duration(minutes: 8)),
        wotScore: 4.6,
        replyCount: 3,
        repostCount: 2,
        likeCount: 11,
      ),
      Post(
        id: 'dummy-tw-2',
        author: const Profile(
          pubkey: 'hyfae:bob',
          nickname: 'bob',
          wotScore: 3.9,
        ),
        content:
            'Reminder: every like/repost asks for WoT rating so trust graph stays fresh.',
        timestamp: now.subtract(const Duration(minutes: 42)),
        wotScore: 3.8,
        replyCount: 5,
        repostCount: 1,
        likeCount: 7,
      ),
      Post(
        id: 'dummy-tw-3',
        author: const Profile(
          pubkey: 'hyfae:carol',
          nickname: 'carol',
          wotScore: 4.2,
        ),
        content:
            'Anyone else using Linux desktop target for fast Flutter iteration?',
        timestamp: now.subtract(const Duration(hours: 2)),
        wotScore: 4.1,
        replyCount: 9,
        repostCount: 4,
        likeCount: 24,
        isBoostedByNetwork: true,
      ),
    ];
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

  Post _postFromPayload(Map<String, Object?> json) {
    final Map<String, Object?> authorJson =
        (json['author'] as Map?)?.cast<String, Object?>() ??
        <String, Object?>{};

    return Post(
      id: json['id']?.toString() ?? '',
      author: Profile(
        pubkey: authorJson['pubkey']?.toString() ?? '',
        nickname: authorJson['nickname']?.toString() ?? 'anon',
        avatarUrl: authorJson['avatarUrl']?.toString(),
        wotScore: _asDouble(authorJson['wotScore']),
      ),
      content: json['content']?.toString() ?? '',
      timestamp:
          DateTime.tryParse(json['timestamp']?.toString() ?? '') ??
          DateTime.now(),
      imageUrl: json['imageUrl']?.toString(),
      wotScore: _asDouble(json['wotScore']),
      replyCount: _asInt(json['replyCount']) ?? 0,
      repostCount: _asInt(json['repostCount']) ?? 0,
      likeCount: _asInt(json['likeCount']) ?? 0,
      isBoostedByNetwork: json['boostedByNetwork'] == true,
      tags: _asStringList(json['tags']),
    );
  }

  List<String> _asStringList(Object? value) {
    if (value is List) {
      return value.whereType<String>().toList();
    }
    return const [];
  }

  int _nextRequestId() => ++_requestCounter;

  int? _asInt(Object? value) {
    if (value is int) {
      return value;
    }
    if (value is String) {
      return int.tryParse(value);
    }
    return null;
  }

  double? _asDouble(Object? value) {
    if (value is double) {
      return value;
    }
    if (value is int) {
      return value.toDouble();
    }
    if (value is String) {
      return double.tryParse(value);
    }
    return null;
  }
}
