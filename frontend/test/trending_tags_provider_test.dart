import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/feed/trending_tags_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

void main() {
  test('a failed trending read backs off before retrying', () async {
    final engine = _TrendingEngine();
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final sub = container.listen(trendingTagsProvider(20), (_, _) {});
    addTearDown(sub.close);

    await expectLater(
      container.read(trendingTagsProvider(20).future),
      throwsStateError,
    );
    expect(engine.calls, 1);

    for (var i = 0; i < 4; i++) {
      container.invalidate(trendingTagsProvider(20));
      await expectLater(
        container.read(trendingTagsProvider(20).future),
        throwsStateError,
      );
    }
    expect(
      engine.calls,
      1,
      reason: 'the failure backoff must not call the engine again immediately',
    );

    await Future<void>.delayed(const Duration(seconds: 10));
    container.invalidate(trendingTagsProvider(20));
    final rows = await container.read(trendingTagsProvider(20).future);
    expect(engine.calls, 2);
    expect(rows.single.count, 1);
  });
}

class _TrendingEngine implements HyfaeEngine {
  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();
  int calls = 0;

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<int> send(EngineRequest request) async {
    if (request.operation != BackendEndpoints.postTrendingTags) return 0;
    calls++;
    if (calls == 1) throw StateError('relay read failed');
    _controller.add(
      EngineEvent(
        type: 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: <String, Object?>{
          'tags': <Object?>[
            <String, Object?>{'tag': 'art', 'count': 1},
          ],
        },
      ),
    );
    return 0;
  }

  @override
  Future<void> shutdown() async => _controller.close();
}
