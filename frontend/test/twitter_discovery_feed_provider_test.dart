import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/twitter_discovery_feed_provider.dart';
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
    _controller.add(EngineEvent(
      type: 'result',
      module: request.module,
      operation: request.operation,
      requestId: request.requestId,
      payload: payload,
    ));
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

void main() {
  test('the provider queries post.discoveryFeed and parses ring posts',
      () async {
    final engine = _DiscoveryEngine();
    final container =
        ProviderContainer(overrides: [engineProvider.overrideWithValue(engine)]);
    addTearDown(container.dispose);

    final listener = container.listen(
      twitterDiscoveryFeedProvider,
      (_, __) {},
    );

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
  });

  test('a failed discovery query degrades to an empty, not-stuck state',
      () async {
    final engine = _FailingEngine();
    final container =
        ProviderContainer(overrides: [engineProvider.overrideWithValue(engine)]);
    addTearDown(container.dispose);

    final listener = container.listen(
      twitterDiscoveryFeedProvider,
      (_, __) {},
    );

    await Future<void>.delayed(Duration.zero);
    await Future<void>.delayed(const Duration(milliseconds: 50));

    final state = listener.read();
    expect(state.loading, isFalse);
    expect(state.posts, isEmpty);
  });
}
