import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/profile.dart';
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
          .map((raw) => _postFromPayload(raw as Map<String, Object?>))
          .toList();
      state = state.copyWith(posts: posts, loading: false);
    }
  }

  int _nextRequestId() => ++_requestCounter;

  Post _postFromPayload(Map<String, Object?> json) {
    final Map<String, Object?> authorJson =
        (json['author'] as Map?)?.cast<String, Object?>() ??
        <String, Object?>{};
    final String pubkey = authorJson['pubkey']?.toString() ?? '';
    final String? nickname = authorJson['nickname']?.toString();

    return Post(
      id: json['id']?.toString() ?? '',
      author: Profile(
        pubkey: pubkey,
        nickname: nickname ?? (pubkey.length > 8 ? pubkey.substring(0, 8) : 'anon'),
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

  double? _asDouble(Object? value) {
    if (value is double) return value;
    if (value is int) return value.toDouble();
    if (value is num) return value.toDouble();
    return null;
  }

  int? _asInt(Object? value) =>
      value is int ? value : (value is num ? value.toInt() : null);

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
