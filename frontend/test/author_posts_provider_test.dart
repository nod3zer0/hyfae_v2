import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/friends_feed_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

/// Answers identity.whoami and post.feed for the author-posts provider
/// (lvp-finishing ticket 04), recording what the feed query asked for.
class _AuthorPostsEngine implements HyfaeEngine {
  _AuthorPostsEngine({required this.selfPubkey});

  final String selfPubkey;
  final List<EngineRequest> requests = <EngineRequest>[];
  final _controller = StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() async => _controller.close();

  @override
  Future<int> send(EngineRequest request) async {
    requests.add(request);
    final Map<String, Object?> payload;
    if (request.module == BackendEndpoints.identityModule) {
      payload = <String, Object?>{'pubkey': selfPubkey, 'npub': 'npub1x'};
    } else if (request.module == BackendEndpoints.postModule) {
      payload = <String, Object?>{
        'posts': <Object>[
          <String, Object?>{
            'note': <String, Object?>{
              'ID': 'post-1',
              'Content': 'a post by the author',
              'Author': <String, Object?>{
                'Node': <String, Object?>{'Pubkey': selfPubkey},
              },
              'Timestamp': '2026-01-01T00:00:00Z',
            },
            'repostCount': 0,
            'repostedBySelf': false,
            'numRaters': 0,
            'avgQuality': 0,
            'avgAgreement': 0,
          },
        ],
      };
    } else {
      payload = const <String, Object?>{};
    }
    _controller.add(
      EngineEvent(
        type: 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: payload,
      ),
    );
    return 0;
  }
}

/// An engine whose every send throws — the provider must degrade to
/// an empty section rather than staying on the spinner.
class _FailingEngine implements HyfaeEngine {
  final _controller = StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() async => _controller.close();

  @override
  Future<int> send(EngineRequest request) async => throw Exception('boom');
}

EngineRequest? _feedRequestIn(_AuthorPostsEngine engine) {
  final matches = engine.requests
      .where((r) => r.operation == BackendEndpoints.postFeedGet)
      .toList();
  return matches.isEmpty ? null : matches.single;
}

void main() {
  test(
    'own profile resolves self via whoami and filters the feed by it',
    () async {
      final engine = _AuthorPostsEngine(selfPubkey: 'self-key');
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      // Watch the own-profile family member (author: null).
      final listener = container.listen(
        authorPostsProvider((author: null, tag: null, mediaOnly: false)),
        (_, __) {},
      );

      await Future<void>.delayed(Duration.zero);
      await Future<void>.delayed(const Duration(milliseconds: 50));

      final feed = _feedRequestIn(engine);
      expect(feed, isNotNull);
      expect(feed!.payload['authors'], <String>['self-key']);
      expect(feed.payload['_priority'], 'interactive');

      final state = listener.read();
      expect(state.loading, isFalse);
      expect(state.posts, hasLength(1));
      expect(state.posts.single.id, 'post-1');
    },
  );

  test(
    'external profile filters by the viewed pubkey without whoami',
    () async {
      final engine = _AuthorPostsEngine(selfPubkey: 'self-key');
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final listener = container.listen(
        authorPostsProvider((author: 'other-key', tag: null, mediaOnly: false)),
        (_, __) {},
      );

      await Future<void>.delayed(Duration.zero);
      await Future<void>.delayed(const Duration(milliseconds: 50));

      final whoami = engine.requests
          .where((r) => r.module == BackendEndpoints.identityModule)
          .toList();
      expect(
        whoami,
        isEmpty,
        reason: 'an explicit pubkey needs no self resolution',
      );

      final feed = _feedRequestIn(engine);
      expect(feed, isNotNull);
      expect(feed!.payload['authors'], <String>['other-key']);
      expect(
        feed.payload.containsKey('tag'),
        isFalse,
        reason: 'an unset tag filter omits the key entirely',
      );

      final state = listener.read();
      expect(state.loading, isFalse);
      expect(state.posts, hasLength(1));
    },
  );

  test('a tag filter rides the family key into the feed query', () async {
    final engine = _AuthorPostsEngine(selfPubkey: 'self-key');
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final listener = container.listen(
      authorPostsProvider((
        author: 'other-key',
        tag: 'mycology',
        mediaOnly: false,
      )),
      (_, __) {},
    );

    await Future<void>.delayed(Duration.zero);
    await Future<void>.delayed(const Duration(milliseconds: 50));

    final feed = _feedRequestIn(engine);
    expect(feed, isNotNull);
    expect(feed!.payload['authors'], <String>['other-key']);
    expect(feed.payload['tag'], 'mycology');

    final state = listener.read();
    expect(state.loading, isFalse);
    expect(state.posts, hasLength(1));
  });

  test('a failed feed query degrades to an empty, not-stuck state', () async {
    final engine = _FailingEngine();
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final listener = container.listen(
      authorPostsProvider((author: 'other-key', tag: null, mediaOnly: false)),
      (_, __) {},
    );

    await Future<void>.delayed(Duration.zero);
    await Future<void>.delayed(const Duration(milliseconds: 50));

    final state = listener.read();
    expect(state.loading, isFalse);
    expect(state.posts, isEmpty);
  });
}
