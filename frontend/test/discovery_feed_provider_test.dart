import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/discovery_feed_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

/// Answers post.discoveryFeed for the discovery provider (implicit-endorsement
/// ticket 05), recording what the query asked for.
class _DiscoveryEngine implements HyfaeEngine {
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
    if (request.module == BackendEndpoints.postModule &&
        request.operation == BackendEndpoints.postDiscoveryFeed) {
      payload = <String, Object?>{
        'posts': <Object>[
          <String, Object?>{
            'note': <String, Object?>{
              'ID': 'ring-1',
              'Content': 'a stranger post from the discovery ring',
              'Author': <String, Object?>{
                'Node': <String, Object?>{'Pubkey': 'stranger-key'},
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

/// An engine whose every send throws — the provider must degrade to an
/// empty, not-stuck state instead of spinning forever.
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

/// An engine answering post.discoveryFeed pages by offset: a ring of 33
/// posts served at the requested limit (the controller's default page
/// size is 15, so the walk is 15 + 15 + a short 3, then exhausted).
class _PagedEngine implements HyfaeEngine {
  final List<EngineRequest> requests = <EngineRequest>[];
  final _controller = StreamController<EngineEvent>.broadcast();

  static const int _ringSize = 33;
  String? _arrivedPost;

  void ingest(String postId) {
    _arrivedPost = postId;
    _controller.add(
      const EngineEvent(
        type: 'notification',
        module: BackendEndpoints.postModule,
        operation: 'post.ingested',
      ),
    );
  }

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
    if (request.module == BackendEndpoints.postModule &&
        request.operation == BackendEndpoints.postDiscoveryFeed) {
      final int limit = request.payload['limit'] as int;
      final int offset = request.payload['offset'] as int? ?? 0;
      final List<Object> posts = <Object>[];
      for (int i = offset; i < offset + limit && i < _ringSize; i++) {
        posts.add(<String, Object?>{
          'note': <String, Object?>{
            'ID': 'ring-$i',
            'Content': 'ring post $i',
            'Author': <String, Object?>{
              'Node': <String, Object?>{'Pubkey': 'stranger-key'},
            },
            'Timestamp': '2026-01-01T00:00:00Z',
          },
          'repostCount': 0,
          'repostedBySelf': false,
          'numRaters': 0,
          'avgQuality': 0,
          'avgAgreement': 0,
        });
      }
      if (offset == 0 && _arrivedPost != null) {
        posts.insert(0, <String, Object?>{
          'note': <String, Object?>{
            'ID': _arrivedPost,
            'Content': 'arrived post $_arrivedPost',
            'Author': <String, Object?>{
              'Node': <String, Object?>{'Pubkey': 'stranger-key'},
            },
            'Timestamp': '2026-01-02T00:00:00Z',
          },
        });
      }
      payload = <String, Object?>{'posts': posts};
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

void main() {
  test(
    'the provider queries post.discoveryFeed and parses ring posts',
    () async {
      final engine = _DiscoveryEngine();
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final listener = container.listen(discoveryFeedProvider, (_, __) {});

      await Future<void>.delayed(Duration.zero);
      await Future<void>.delayed(const Duration(milliseconds: 50));

      final discovery = engine.requests
          .where((r) => r.operation == BackendEndpoints.postDiscoveryFeed)
          .toList();
      expect(discovery, hasLength(1));
      expect(discovery.single.payload['limit'], greaterThan(0));

      final state = listener.read();
      expect(state.loading, isFalse);
      expect(state.posts, hasLength(1));
      expect(state.posts.single.id, 'ring-1');
      expect(state.posts.single.author.pubkey, 'stranger-key');
    },
  );

  test(
    'a failed discovery query degrades to an empty, not-stuck state',
    () async {
      final engine = _FailingEngine();
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final listener = container.listen(discoveryFeedProvider, (_, __) {});

      await Future<void>.delayed(Duration.zero);
      await Future<void>.delayed(const Duration(milliseconds: 50));

      final state = listener.read();
      expect(state.loading, isFalse);
      expect(state.posts, isEmpty);
    },
  );

  test('loadMore pages the ring by offset, appends, then exhausts', () async {
    final engine = _PagedEngine();
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final listener = container.listen(discoveryFeedProvider, (_, __) {});

    await Future<void>.delayed(Duration.zero);
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(
      listener.read().posts,
      hasLength(15),
      reason: 'the head page loads the first fifteen ring posts',
    );

    // The scroll trigger: page two appends, no overlap with page one.
    await container.read(discoveryFeedProvider.notifier).loadMore();
    await Future<void>.delayed(const Duration(milliseconds: 50));
    final List<String> afterTwo = listener
        .read()
        .posts
        .map((p) => p.id)
        .toList();
    expect(afterTwo, hasLength(30));
    expect(afterTwo.toSet().length, 30, reason: 'no post repeats across pages');

    // The ring has three posts past the two full pages; the next
    // loadMore fetches the short page and marks the ring exhausted.
    await container.read(discoveryFeedProvider.notifier).loadMore();
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(listener.read().posts, hasLength(33));
    final int pagedRequests = engine.requests
        .where((r) => r.operation == BackendEndpoints.postDiscoveryFeed)
        .length;
    await container.read(discoveryFeedProvider.notifier).loadMore();
    await Future<void>.delayed(const Duration(milliseconds: 50));
    final int afterExhausted = engine.requests
        .where((r) => r.operation == BackendEndpoints.postDiscoveryFeed)
        .length;
    expect(
      afterExhausted,
      pagedRequests,
      reason: 'an exhausted ring issues no further page requests',
    );

    // The offsets actually asked for: 0, 15, 30.
    final List<int?> offsets = engine.requests
        .where((r) => r.operation == BackendEndpoints.postDiscoveryFeed)
        .map((r) => r.payload['offset'] as int?)
        .toList();
    expect(offsets, <int?>[0, 15, 30]);
  });

  test('refresh rewrites the list instead of appending', () async {
    final engine = _PagedEngine();
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final listener = container.listen(discoveryFeedProvider, (_, __) {});

    await Future<void>.delayed(Duration.zero);
    await Future<void>.delayed(const Duration(milliseconds: 50));
    await container.read(discoveryFeedProvider.notifier).loadMore();
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(listener.read().posts, hasLength(30));

    await container.read(discoveryFeedProvider.notifier).refresh();
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(
      listener.read().posts,
      hasLength(15),
      reason: 'a refresh replaces with the head page, not appends to 30',
    );

    // And the walk resumes from the rewritten state.
    await container.read(discoveryFeedProvider.notifier).loadMore();
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(listener.read().posts, hasLength(30));
  });

  test('rebuild renders the held discovery page immediately', () async {
    final engine = _PagedEngine();
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final listener = container.listen(discoveryFeedProvider, (_, __) {});
    addTearDown(listener.close);

    await Future<void>.delayed(Duration.zero);
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(listener.read().posts, hasLength(15));

    container.invalidate(discoveryFeedProvider);
    final restored = container.read(discoveryFeedProvider);

    expect(restored.loading, isFalse);
    expect(restored.posts, hasLength(15));
    expect(restored.posts.first.id, 'ring-0');
  });

  test('ingest adds new material without clearing the open page', () async {
    final engine = _PagedEngine();
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final listener = container.listen(discoveryFeedProvider, (_, __) {});
    addTearDown(listener.close);
    await Future<void>.delayed(Duration.zero);
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(listener.read().posts.first.id, 'ring-0');

    engine.ingest('ring-new');
    final duringRead = listener.read();
    expect(duringRead.posts.first.id, 'ring-0');
    expect(duringRead.loading, isFalse);
    await Future<void>.delayed(const Duration(milliseconds: 50));

    expect(listener.read().posts.first.id, 'ring-new');
    expect(listener.read().loading, isFalse);
  });
}
