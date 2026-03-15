import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/profile.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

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
    return const <String>['nostr', 'flutter', 'privacy', 'hyfae'];
  }

  Future<void> _requestCommunities() async {
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: _nextRequestId(),
              module: 'reddit',
              operation: BackendEndpoints.redditCommunitiesList,
              type: EngineOperationType.query,
            ),
          );
    } catch (_) {
      // keep fallback communities
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'reddit' || event.operation != BackendEndpoints.redditCommunitiesList) {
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
    return _dummyPostsForCommunity(community);
  }

  Future<void> vote({
    required String postId,
    required String direction,
    int? rating,
  }) async {
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: _nextRequestId(),
              module: 'reddit',
              operation: BackendEndpoints.redditPostVote,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'community': community,
                'postId': postId,
                'direction': direction,
                if (rating != null) 'wotRating': rating,
              },
            ),
          );
    } catch (_) {
      // local-first demo mode
    }
  }

  Future<void> _requestFeed() async {
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: _nextRequestId(),
              module: 'reddit',
              operation: BackendEndpoints.redditFeedGet,
              type: EngineOperationType.query,
              payload: <String, Object?>{'community': community, 'limit': 50},
            ),
          );
    } catch (_) {
      // keep fallback feed
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'reddit' || event.operation != BackendEndpoints.redditFeedGet) {
      return;
    }

    final Object? payloadCommunity = event.payload['community'];
    if (payloadCommunity?.toString() != community) {
      return;
    }

    final Object? items = event.payload['items'];
    if (items is! List) {
      return;
    }

    final List<Post> parsed = items
        .whereType<Map>()
        .map((Map item) => _fromPayload(item.cast<String, Object?>()))
        .toList(growable: false);

    state = parsed.isEmpty ? state : parsed;
  }

  List<Post> _dummyPostsForCommunity(String community) {
    final DateTime now = DateTime.now();
    return <Post>[
      Post(
        id: 'dummy-r-$community-1',
        author: const Profile(pubkey: 'hyfae:mod', nickname: 'mod_bot'),
        content:
            'Welcome to r/$community. Share ideas and rate content with WoT.',
        timestamp: now.subtract(const Duration(minutes: 20)),
        wotScore: 4.4,
        replyCount: 12,
      ),
      Post(
        id: 'dummy-r-$community-2',
        author: const Profile(pubkey: 'hyfae:dev', nickname: 'dev_dana'),
        content:
            'Pinned thread: What should we improve in this community this week?',
        timestamp: now.subtract(const Duration(hours: 1, minutes: 15)),
        wotScore: 3.9,
        replyCount: 7,
      ),
      Post(
        id: 'dummy-r-$community-3',
        author: const Profile(pubkey: 'hyfae:user', nickname: 'linux_fox'),
        content: 'Showcase your favorite trust-first UX patterns.',
        timestamp: now.subtract(const Duration(hours: 4)),
        wotScore: 4.1,
        replyCount: 4,
      ),
    ];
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
