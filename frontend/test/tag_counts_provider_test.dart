import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/tag_counts_provider.dart';
import 'package:frontend/shared/providers/topic_candidates_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test('tag census maps rows, most-used first', () async {
    final engine = MockHyfaeEngine(
      responses: {
        'post.tagCounts': {
          'tags': <Object?>[
            <String, Object?>{
              'tag': 'golang',
              'count': 2,
              'members': <String>['go', 'golang', 'go-news'],
              'displayTag': 'golang',
            },
            <String, Object?>{'tag': 'nostr', 'count': 1},
          ],
        },
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    // autoDispose: hold the subscription for the duration of the await.
    final sub = container.listen(tagCountsProvider(''), (_, _) {});
    addTearDown(sub.close);

    final List<TagCountView> rows = await container.read(
      tagCountsProvider('').future,
    );
    expect(rows, hasLength(2));
    expect(rows.first.tag, 'golang');
    expect(rows.first.count, 2);
    expect(rows.first.exactMembers, <String>['go', 'golang', 'go-news']);
    expect(rows.first.displayTag, 'golang');
    expect(rows.first.merged, isTrue);
    expect(rows.last.tag, 'nostr');
    expect(rows.last.exactMembers, <String>['nostr']);
    expect(rows.last.count, 1);
  });

  test('tag census maps an empty census to an empty list', () async {
    final engine = MockHyfaeEngine(
      responses: {
        'post.tagCounts': {'tags': <Object?>[]},
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    // autoDispose: hold the subscription for the duration of the await.
    final sub = container.listen(tagCountsProvider(''), (_, _) {});
    addTearDown(sub.close);

    final List<TagCountView> rows = await container.read(
      tagCountsProvider('').future,
    );
    expect(rows, isEmpty);
  });

  test('ingest during a census produces one sequential catch-up read', () async {
    final engine = _TagCountsEngine(<Completer<void>>[
      Completer<void>(),
      Completer<void>(),
    ]);
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final sub = container.listen(tagCountsProvider('single-flight'), (_, _) {});
    addTearDown(sub.close);

    final rowsFuture = container.read(
      tagCountsProvider('single-flight').future,
    );
    await _untilTagCounts(() => engine.calls == 1);
    engine.emitIngested();
    await pumpEventQueue();
    expect(
      engine.calls,
      1,
      reason: 'provider invalidation joins the active engine read',
    );

    engine.gates[0].complete();
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(
      engine.calls,
      1,
      reason:
          'a pending census leaves an idle gap instead of restarting immediately',
    );
    await _untilTagCounts(() => engine.calls == 2);
    expect(
      engine.calls,
      2,
      reason: 'the changed ingest tick produces one trailing read',
    );
    engine.gates[1].complete();

    final rows = await rowsFuture;
    expect(rows.single.count, 2);
    expect(engine.calls, 2);
  });

  test('census reads never join another engine session', () async {
    final firstEngine = _TagCountsEngine(<Completer<void>>[Completer<void>()]);
    final secondEngine = _TagCountsEngine(<Completer<void>>[]);
    final firstContainer = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(firstEngine)],
    );
    final secondContainer = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(secondEngine)],
    );
    addTearDown(firstContainer.dispose);
    addTearDown(secondContainer.dispose);
    final firstSub = firstContainer.listen(
      tagCountsProvider('engine-isolation'),
      (_, _) {},
    );
    final secondSub = secondContainer.listen(
      tagCountsProvider('engine-isolation'),
      (_, _) {},
    );
    addTearDown(firstSub.close);
    addTearDown(secondSub.close);

    final firstRows = firstContainer.read(
      tagCountsProvider('engine-isolation').future,
    );
    await _untilTagCounts(() => firstEngine.calls == 1);
    final secondRows = await secondContainer.read(
      tagCountsProvider('engine-isolation').future,
    );

    expect(secondEngine.calls, 1);
    expect(secondRows.single.count, 1);
    firstEngine.gates.single.complete();
    await firstRows;
  });

  test('topic candidates map weight and signaler count', () async {
    final engine = MockHyfaeEngine(
      responses: {
        'topic.candidates': {
          'tag': 'golang',
          'candidates': <Object?>[
            <String, Object?>{
              'relay': 'wss://relay.example',
              'weight': 0.75,
              'signalers': <String>['a', 'b'],
            },
          ],
        },
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    // autoDispose: hold the subscription for the duration of the await.
    final sub = container.listen(topicCandidatesProvider('golang'), (_, _) {});
    addTearDown(sub.close);

    final List<TopicCandidateView> rows = await container.read(
      topicCandidatesProvider('golang').future,
    );
    expect(rows, hasLength(1));
    expect(rows.single.relay, 'wss://relay.example');
    expect(rows.single.weight, 0.75);
    expect(rows.single.signalerCount, 2);
  });
}

Future<void> _untilTagCounts(bool Function() condition) async {
  for (var i = 0; i < 1200; i++) {
    if (condition()) return;
    await Future<void>.delayed(const Duration(milliseconds: 10));
  }
  fail('condition was not met within 12s');
}

class _TagCountsEngine implements HyfaeEngine {
  _TagCountsEngine(this.gates);

  final List<Completer<void>> gates;
  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();
  int calls = 0;

  @override
  Stream<EngineEvent> get events => _controller.stream;

  void emitIngested() => _controller.add(
    const EngineEvent(
      type: 'notification',
      module: BackendEndpoints.postModule,
      operation: 'post.ingested',
      payload: <String, Object?>{},
    ),
  );

  @override
  Future<void> initialize() async {}

  @override
  Future<int> send(EngineRequest request) async {
    if (request.operation != BackendEndpoints.postTagCounts) return 0;
    final int call = ++calls;
    if (call <= gates.length) await gates[call - 1].future;
    _controller.add(
      EngineEvent(
        type: 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: <String, Object?>{
          'tags': <Object?>[
            <String, Object?>{'tag': 'round', 'count': call},
          ],
        },
      ),
    );
    return 0;
  }

  @override
  Future<void> shutdown() async => _controller.close();
}
