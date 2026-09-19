import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/network_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// Mock engine that answers every `network.*` request with the v3 engine's
/// unknown-module error event instead of an ack, simulating a real failure.
class _FailingNetworkEngine implements HyfaeEngine {
  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() async {
    await _controller.close();
  }

  @override
  Future<int> send(EngineRequest request) async {
    if (request.module == 'network') {
      _controller.add(EngineEvent(
        type: 'error',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: const {
          'message': 'unknown module "network"',
        },
      ));
    }
    return 0;
  }
}

void main() {
  group('networkGraphProvider', () {
    test('maps v3 nodes/edges into NetworkGraphData', () async {
      final engine = MockHyfaeEngine(responses: {
        'network.graph.get': {
          'success': true,
          'nodes': [
            {
              'id': 'self',
              'kind': 'self',
              'label': 'you',
              'sub': 'local',
              'trusted': false,
            },
            {
              'id': 'a1',
              'kind': 'follow',
              'label': 'alice',
              'sub': 'follow',
              'trusted': true,
            },
          ],
          'edges': [
            {'a': 'self', 'b': 'a1', 'kind': 'follow'},
          ],
        },
      });

      final container = ProviderContainer(overrides: [
        engineProvider.overrideWithValue(engine),
      ]);
      addTearDown(container.dispose);

      final graph = await container.read(networkGraphProvider.future);

      expect(graph, isA<NetworkGraphData>());
      expect(graph.nodes, hasLength(2));
      expect(graph.nodes.first.id, 'self');
      expect(graph.nodes.last.trusted, isTrue);
      expect(graph.edges, hasLength(1));
      expect(graph.edges.first.kind, 'follow');
    });

    test('surfaces unknown-module engine errors to the provider state',
        () async {
      final engine = _FailingNetworkEngine();

      final container = ProviderContainer(overrides: [
        engineProvider.overrideWithValue(engine),
      ]);
      addTearDown(container.dispose);

      await expectLater(
        container.read(networkGraphProvider.future),
        throwsA(isA<Exception>()),
      );

      final state = container.read(networkGraphProvider);
      expect(state, isA<AsyncError<NetworkGraphData>>(),
          reason: 'provider should not fabricate data on failure');
      expect(state.asError?.error.toString(),
          contains('unknown module'));
    });
  });
}
