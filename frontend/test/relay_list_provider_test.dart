import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/relay_list_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// MockHyfaeEngine answers any op without a canned response with 'ack', so a
/// bare relay.list resolves to an empty list.
HyfaeEngine _engineWithRelays(List<Map<String, Object?>> items) =>
    MockHyfaeEngine(
      responses: {
        'relay.list': {'items': items},
      },
    );

void main() {
  test('build reads relay.list into RelayModels', () async {
    final engine = _engineWithRelays([
      {'url': 'wss://a.example', 'isCustom': false, 'relayType': 'general'},
      {'url': 'wss://b.example', 'isCustom': true, 'relayType': 'inbox'},
    ]);
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final relays = await container.read(relayListProvider.future);

    expect(relays.map((r) => r.url), ['wss://a.example', 'wss://b.example']);
    expect(relays[0].isCustom, isFalse);
    expect(relays[1].relayType, 'inbox');
  });

  test('addRelay sends relay/add and refreshes the list', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: {
        'relay.list': {
          'items': [
            {'url': 'wss://added.example', 'isCustom': true},
          ],
        },
      },
      onSend: requests.add,
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    await container.read(relayListProvider.future);

    await container
        .read(relayListProvider.notifier)
        .addRelay('  wss://added.example  ');

    final add = requests.lastWhere((r) => r.operation == 'add');
    expect(add.module, 'relay');
    expect(add.type, EngineOperationType.command);
    expect(
      add.payload['url'],
      'wss://added.example',
      reason: 'must be trimmed',
    );
    expect(add.payload['isCustom'], isTrue);

    // The refresh must have completed by the time addRelay resolves, so the
    // list can never be observed in a pre-add state.
    expect(
      container.read(relayListProvider).value,
      contains(
        isA<RelayModel>().having((r) => r.url, 'url', 'wss://added.example'),
      ),
    );
  });

  test(
    'addRelay rejects a whitespace-only url without touching the engine',
    () async {
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: {
          'relay.list': {'items': <Map<String, Object?>>[]},
        },
        onSend: requests.add,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      await container.read(relayListProvider.future);
      requests.clear();

      await container.read(relayListProvider.notifier).addRelay('   ');

      expect(requests, isEmpty);
    },
  );

  test(
    'addRelay surfaces an engine error instead of failing silently',
    () async {
      // The bug this pins: the old implementation fired the request without
      // awaiting it, slept 300ms and re-queried — so a backend that doesn't
      // implement relay/add (or rejects the url) produced no error, no log and
      // no list change. The tap simply did nothing.
      final engine = _EngineRefusingAdd();
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      await container.read(relayListProvider.future);

      await expectLater(
        container
            .read(relayListProvider.notifier)
            .addRelay('wss://nope.example'),
        throwsA(
          isA<Exception>().having(
            (e) => '$e',
            'message',
            contains('unknown module'),
          ),
        ),
      );
    },
  );

  test(
    'addRelay refreshes the list even when the engine reports an error',
    () async {
      // The bug this pins (live-app-fixes ticket 01): the backend persists the
      // pin even when the dial fails, but addRelay used to throw before reaching
      // _refresh — so a stored-but-unreachable relay was invisible until the
      // next app start. The error must still propagate to the caller AND the
      // list must still re-query.
      final engine = _EngineRefusingAddButListing();
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      // Before the add the persisted store is empty, so any row that shows up
      // afterwards came through the refresh and not the initial build.
      expect(await container.read(relayListProvider.future), isEmpty);

      await expectLater(
        container
            .read(relayListProvider.notifier)
            .addRelay('wss://added.example'),
        throwsA(isA<Exception>()),
      );

      expect(
        container.read(relayListProvider).value,
        contains(
          isA<RelayModel>().having((r) => r.url, 'url', 'wss://added.example'),
        ),
      );
    },
  );

  test(
    'a failed relay.list leaves the error visible instead of an empty list',
    () async {
      // build() used to swallow TimeoutException into `[]`, so an unreachable or
      // unimplemented module looked identical to "no relays configured".
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(_EngineRefusingList())],
      );
      addTearDown(container.dispose);
      // Kept alive by a listener so the provider actually runs and is not
      // disposed out from under the assertion below.
      final sub = container.listen(relayListProvider, (_, _) {});
      addTearDown(sub.close);

      final settled = await _untilSettled(container);

      expect(settled.hasError, isTrue);
      expect(settled.hasValue, isFalse);
      expect('${settled.error}', contains('unknown module'));
    },
  );
}

/// Polls until the provider has produced a first outcome.
///
/// Waits on `hasError || hasValue` rather than `!isLoading`: Riverpod retries a
/// failed async build with exponential backoff, which pushes the state back to
/// loading between attempts even though the error is already recorded.
Future<AsyncValue<List<RelayModel>>> _untilSettled(
  ProviderContainer container,
) async {
  final deadline = DateTime.now().add(const Duration(seconds: 10));
  while (DateTime.now().isBefore(deadline)) {
    final state = container.read(relayListProvider);
    if (state.hasError || state.hasValue) return state;
    await Future<void>.delayed(const Duration(milliseconds: 50));
  }
  throw StateError('relayListProvider never produced an outcome');
}

/// Acks everything except `relay.add`, which it rejects — standing in for the
/// v3 engine, whose registry has no `relay` module to route the write to.
class _EngineRefusingAdd implements HyfaeEngine {
  final _controller = StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<int> send(EngineRequest request) async {
    _emit(
      request.operation == 'add'
          ? EngineEvent(
              type: 'error',
              module: request.module,
              operation: request.operation,
              requestId: request.requestId,
              payload: const {'message': 'unknown module'},
            )
          : EngineEvent(
              type: 'result',
              module: request.module,
              operation: request.operation,
              requestId: request.requestId,
              payload: const {'items': <Object?>[]},
            ),
    );
    return 0;
  }

  /// Mirrors the real FFI engine, which delivers events from a native callback
  /// on a later turn rather than synchronously inside send().
  void _emit(EngineEvent event) =>
      scheduleMicrotask(() => _controller.add(event));

  @override
  Future<void> shutdown() => _controller.close();
}

/// Stands in for the backend's durable-pin semantics: `relay.add` errors
/// (the dial failed) but the pin is already persisted, so from that point on
/// `relay.list` returns the row. Before any add attempt it lists nothing.
class _EngineRefusingAddButListing extends _EngineRefusingAdd {
  bool _addAttempted = false;

  @override
  Future<int> send(EngineRequest request) async {
    if (request.operation == 'add') {
      _addAttempted = true;
      return super.send(request); // emits the error event
    }
    _emit(
      EngineEvent(
        type: 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: _addAttempted
            ? const {
                'items': [
                  {
                    'url': 'wss://added.example',
                    'isCustom': true,
                    'connected': false,
                  },
                ],
              }
            : const {'items': <Object?>[]},
      ),
    );
    return 0;
  }
}

/// Answers every `relay.list` with an error, and never answers anything else.
class _EngineRefusingList extends _EngineRefusingAdd {
  @override
  Future<int> send(EngineRequest request) async {
    _emit(
      EngineEvent(
        type: 'error',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: const {'message': 'unknown module'},
      ),
    );
    return 0;
  }
}
