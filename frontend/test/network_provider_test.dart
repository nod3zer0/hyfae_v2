import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/network_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// Mock engine that answers every `follow.*` request with the v3 engine's
/// unknown-module error event instead of an ack, simulating a real failure.
class _FailingFollowEngine implements HyfaeEngine {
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
    if (request.module == 'follow') {
      _controller.add(
        EngineEvent(
          type: 'error',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: const {'message': 'unknown module "follow"'},
        ),
      );
    }
    return 0;
  }
}

/// The FollowsController refreshes its state asynchronously from build()
/// (loading state returned immediately, list set when follow.list answers),
/// so tests poll for the terminal state instead of an awaiting a future.
Future<AsyncValue<List<String>>> _waitForTerminal(ProviderContainer container) {
  final completer = Completer<AsyncValue<List<String>>>();
  late final ProviderSubscription sub;
  sub = container.listen(followsProvider, (Object? _, Object? nextRaw) {
    final AsyncValue<List<String>> next = nextRaw as AsyncValue<List<String>>;
    if (next.hasValue || next.hasError) {
      completer.complete(next);
      sub.close();
    }
  }, fireImmediately: true);
  return completer.future;
}

void main() {
  group('followsProvider', () {
    test('maps the follow.list payload into a pubkey list', () async {
      final engine = MockHyfaeEngine(
        responses: {
          'follow.list': {
            'success': true,
            'pubkeys': [
              'aaaa',
              'bbbb',
              // Empty entries are dropped rather than rendering as blank rows.
              '',
            ],
          },
        },
      );

      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final follows = (await _waitForTerminal(container)).value;

      expect(follows, ['aaaa', 'bbbb']);
    });

    test(
      'surfaces unknown-module engine errors to the provider state',
      () async {
        final engine = _FailingFollowEngine();

        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(engine)],
        );
        addTearDown(container.dispose);

        final state = await _waitForTerminal(container);
        expect(
          state,
          isA<AsyncError<List<String>>>(),
          reason: 'provider should not fabricate data on failure',
        );
        expect(state.asError?.error.toString(), contains('unknown module'));
      },
    );
  });
}
