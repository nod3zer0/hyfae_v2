import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/profile.dart';
import '../../src/core/contracts/backend_contracts.dart';

final redditCommunitiesProvider =
    NotifierProvider.autoDispose<RedditCommunitiesController, List<String>>(
      RedditCommunitiesController.new,
    );

final redditFeedProvider = NotifierProvider.autoDispose
    .family<RedditFeedController, List<Post>, String>(
      (String community) => RedditFeedController(community),
    );

class RedditCommunitiesController extends Notifier<List<String>> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;

  @override
  List<String> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestCommunities());
    return const <String>[];
  }

  Future<void> _requestCommunities() async {
    await ref
        .read(engineProvider)
        .send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'reddit',
            operation: 'communities.list',
            type: EngineOperationType.query,
          ),
        );
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'reddit' || event.operation != 'communities.list') {
      return;
    }
    final Object? communities = event.payload['items'];
    if (communities is! List) {
      return;
    }
    state = communities
        .map<String>((dynamic e) => e.toString())
        .toList(growable: false);
  }

  int _nextRequestId() => ++_requestId;
}

class RedditFeedController extends Notifier<List<Post>> {
  RedditFeedController(this.community);

  final String community;
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;

  @override
  List<Post> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestFeed());
    return const <Post>[];
  }

  Future<void> vote({
    required String postId,
    required String direction,
    int? rating,
  }) async {
    await ref
        .read(engineProvider)
        .send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'reddit',
            operation: 'post.vote',
            type: EngineOperationType.command,
            payload: <String, Object?>{
              'community': community,
              'postId': postId,
              'direction': direction,
              if (rating != null) 'wotRating': rating,
            },
          ),
        );
  }

  Future<void> _requestFeed() async {
    await ref
        .read(engineProvider)
        .send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'reddit',
            operation: 'feed.get',
            type: EngineOperationType.query,
            payload: <String, Object?>{'community': community, 'limit': 50},
          ),
        );
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'reddit') {
      return;
    }

    if (event.operation == 'feed.get') {
      final Object? payloadCommunity = event.payload['community'];
      if (payloadCommunity?.toString() != community) {
        return;
      }
      final Object? items = event.payload['items'];
      if (items is! List) {
        return;
      }
      state = items
          .whereType<Map>()
          .map((Map item) => _fromPayload(item.cast<String, Object?>()))
          .toList(growable: false);
    }
  }

  Post _fromPayload(Map<String, Object?> json) {
    final Map<String, Object?> authorJson =
        (json['author'] as Map?)?.cast<String, Object?>() ??
        <String, Object?>{};
    return Post(
      id: json['id']?.toString() ?? '',
      author: Profile(
        pubkey: authorJson['pubkey']?.toString() ?? '',
        nickname: authorJson['nickname']?.toString() ?? 'anon',
        avatarUrl: authorJson['avatarUrl']?.toString(),
      ),
      content: json['content']?.toString() ?? '',
      timestamp:
          DateTime.tryParse(json['timestamp']?.toString() ?? '') ??
          DateTime.now(),
      wotScore: _asDouble(json['wotScore']),
      replyCount: _asInt(json['commentCount']) ?? 0,
      isBoostedByNetwork: json['boostedByNetwork'] == true,
    );
  }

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

  int _nextRequestId() => ++_requestId;
}
