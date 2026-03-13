import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/profile.dart';
import '../../src/core/contracts/backend_contracts.dart';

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
    return const TwitterFeedState(loading: true);
  }

  Future<void> _requestInitialFeed() async {
    await ref
        .read(engineProvider)
        .send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'twitter',
            operation: 'feed.get',
            type: EngineOperationType.query,
            payload: const <String, Object?>{'limit': 40},
          ),
        );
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
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'twitter') {
      return;
    }

    if (event.operation == 'feed.get' && event.type == 'result') {
      final Object? items = event.payload['items'];
      if (items is List) {
        state = state.copyWith(
          loading: false,
          posts: items
              .whereType<Map>()
              .map((Map item) => _postFromPayload(item.cast<String, Object?>()))
              .toList(growable: false),
        );
      }
    }

    if (event.operation == 'event.new' && event.type == 'event') {
      final Object? raw = event.payload['item'];
      if (raw is Map<String, Object?>) {
        final Post post = _postFromPayload(raw);
        state = state.copyWith(posts: <Post>[post, ...state.posts]);
      }
    }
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

          if (operation == 'post.like') {
            return post.copyWith(
              likeCount: post.likeCount + 1,
              wotScore: _nextWot(post.wotScore, rating),
            );
          }

          if (operation == 'post.repost') {
            return post.copyWith(
              repostCount: post.repostCount + 1,
              wotScore: _nextWot(post.wotScore, rating),
              isBoostedByNetwork: true,
            );
          }

          if (operation == 'post.reply' || operation == 'post.comment') {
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
    );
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
