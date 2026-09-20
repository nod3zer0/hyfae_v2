import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/friendship/friendship_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// Keeps friendshipProvider (a NotifierProvider.autoDispose) alive for the
/// rest of the test: closing the subscription used to await the initial
/// load would let it dispose itself between calls, tearing down the very
/// Ref that sendRequest/acceptRequest/rejectRequest's own unawaited
/// _refresh() still needs once their engine.send() resolves.
Future<FriendshipState> _waitUntilLoaded(ProviderContainer container) async {
  final completer = Completer<void>();
  container.listen<FriendshipState>(
    friendshipProvider,
    (prev, next) {
      if (!next.loading && !completer.isCompleted) completer.complete();
    },
    fireImmediately: true,
  );
  await completer.future.timeout(const Duration(seconds: 2));
  return container.read(friendshipProvider);
}

void main() {
  test('friendshipProvider splits friendship.list into pendingIncoming and friends', () async {
    final engine = MockHyfaeEngine(responses: {
      'friendship.list': {
        'friendships': [
          {'peerPubkey': 'alice', 'direction': 'incoming', 'status': 'pending', 'updatedAt': 1},
          {'peerPubkey': 'bob', 'direction': 'outgoing', 'status': 'accepted', 'updatedAt': 2},
          {'peerPubkey': 'carol', 'direction': 'outgoing', 'status': 'pending', 'updatedAt': 3},
        ],
      },
    });
    final container = ProviderContainer(overrides: [engineProvider.overrideWithValue(engine)]);
    addTearDown(container.dispose);

    final state = await _waitUntilLoaded(container);

    expect(state.pendingIncoming.map((r) => r.counterpartPub), ['alice']);
    expect(state.pendingSent.map((r) => r.counterpartPub), ['carol']);
    expect(state.friends, ['bob']);
  });

  test('sendRequest sends friendship.request with peerPubkey', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: {
        'friendship.list': {'friendships': <Object?>[]},
      },
      onSend: requests.add,
    );
    final container = ProviderContainer(overrides: [engineProvider.overrideWithValue(engine)]);
    addTearDown(container.dispose);
    await _waitUntilLoaded(container);

    await container.read(friendshipProvider.notifier).sendRequest('dave');

    final req = requests.firstWhere((r) => r.operation == 'request');
    expect(req.module, 'friendship');
    expect(req.payload, {'peerPubkey': 'dave'});
  });

  test('acceptRequest sends friendship.respond with accept=true', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: {
        'friendship.list': {'friendships': <Object?>[]},
      },
      onSend: requests.add,
    );
    final container = ProviderContainer(overrides: [engineProvider.overrideWithValue(engine)]);
    addTearDown(container.dispose);
    await _waitUntilLoaded(container);

    await container.read(friendshipProvider.notifier).acceptRequest('erin');

    final respond = requests.firstWhere((r) => r.operation == 'respond');
    expect(respond.module, 'friendship');
    expect(respond.payload, {'peerPubkey': 'erin', 'accept': true});
  });

  test('rejectRequest sends friendship.respond with accept=false', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: {
        'friendship.list': {'friendships': <Object?>[]},
      },
      onSend: requests.add,
    );
    final container = ProviderContainer(overrides: [engineProvider.overrideWithValue(engine)]);
    addTearDown(container.dispose);
    await _waitUntilLoaded(container);

    await container.read(friendshipProvider.notifier).rejectRequest('erin');

    final respond = requests.firstWhere((r) => r.operation == 'respond');
    expect(respond.module, 'friendship');
    expect(respond.payload, {'peerPubkey': 'erin', 'accept': false});
  });

  test('a failed refresh surfaces state.error instead of failing silently', () async {
    final engine = _ErroringListEngine();
    final container = ProviderContainer(overrides: [engineProvider.overrideWithValue(engine)]);
    addTearDown(container.dispose);

    final state = await _waitUntilLoaded(container);

    expect(state.error, isNotNull);
    expect(state.loading, isFalse);
  });

  test('a slower stale friendship.list response does not overwrite a fresher one', () async {
    final engine = _SequencedListEngine([
      // 1: build()'s own initial load.
      (delay: const Duration(milliseconds: 1), payload: {'friendships': <Object?>[]}),
      // 2: triggered by the first sendRequest below — deliberately slow.
      (
        delay: const Duration(milliseconds: 100),
        payload: {
          'friendships': [
            {'peerPubkey': 'stale', 'direction': 'outgoing', 'status': 'accepted', 'updatedAt': 1},
          ],
        },
      ),
      // 3: triggered by the second sendRequest below — resolves first
      // despite being requested second, simulating out-of-order delivery.
      (
        delay: const Duration(milliseconds: 10),
        payload: {
          'friendships': [
            {'peerPubkey': 'fresh', 'direction': 'outgoing', 'status': 'accepted', 'updatedAt': 2},
          ],
        },
      ),
    ]);
    final container = ProviderContainer(overrides: [engineProvider.overrideWithValue(engine)]);
    addTearDown(container.dispose);
    await _waitUntilLoaded(container);

    final notifier = container.read(friendshipProvider.notifier);
    final f1 = notifier.sendRequest('x');
    final f2 = notifier.sendRequest('y');
    await Future.wait([f1, f2]);
    await Future<void>.delayed(const Duration(milliseconds: 150));

    final state = container.read(friendshipProvider);
    expect(state.friends, ['fresh']);
  });

  test('a friendship notification triggers a refresh of the list', () async {
    // Push delivery (ticket 32): the FFI forwards module notifications
    // as 'notification' events; the provider must re-query when one for
    // the friendship module arrives. The response sequence serves the
    // initial load first, then the notification-triggered refresh.
    final engine = _SequencedListEngine([
      (delay: const Duration(milliseconds: 1), payload: {'friendships': <Object?>[]}),
      (
        delay: const Duration(milliseconds: 1),
        payload: {
          'friendships': [
            {'peerPubkey': 'alice', 'direction': 'incoming', 'status': 'pending', 'updatedAt': 5},
          ],
        },
      ),
    ]);
    final container = ProviderContainer(overrides: [engineProvider.overrideWithValue(engine)]);
    addTearDown(container.dispose);
    await _waitUntilLoaded(container);
    expect(container.read(friendshipProvider).pendingIncoming, isEmpty);

    engine.emitEvent(const EngineEvent(
      type: 'notification',
      module: 'friendship',
      operation: 'friendship.request.received',
      payload: <String, Object?>{
        'for': 'me',
        'payload': <String, Object?>{'peer': 'alice'},
      },
    ));

    // The triggered refresh resolves on its own timer; poll until the
    // state reflects it (bounded, so a regression fails instead of hanging).
    for (var i = 0; i < 50; i++) {
      await Future<void>.delayed(const Duration(milliseconds: 10));
      if (container.read(friendshipProvider).pendingIncoming.isNotEmpty) break;
    }
    expect(
      container.read(friendshipProvider).pendingIncoming.map((r) => r.counterpartPub),
      ['alice'],
    );
  });

  test('a non-friendship notification does not trigger a refresh', () async {
    // Wiki notifications share the same stream; they must not cause
    // friendship.list calls. The scripted engine would throw (index out
    // of range) if a second list call were made.
    final engine = _SequencedListEngine([
      (delay: const Duration(milliseconds: 1), payload: {'friendships': <Object?>[]}),
    ]);
    final container = ProviderContainer(overrides: [engineProvider.overrideWithValue(engine)]);
    addTearDown(container.dispose);
    await _waitUntilLoaded(container);

    engine.emitEvent(const EngineEvent(
      type: 'notification',
      module: 'wiki',
      operation: 'merge.request.received',
      payload: <String, Object?>{
        'for': 'me',
        'payload': <String, Object?>{'mergeRequestId': 'x'},
      },
    ));

    await Future<void>.delayed(const Duration(milliseconds: 100));
    // Still exactly one friendship.list call (the initial load).
    expect(engine.callCount, 1);
    expect(container.read(friendshipProvider).requests, isEmpty);
  });
}

/// Emits a genuine 'error' event for friendship.list — MockHyfaeEngine has
/// no way to register anything but a 'result' response or a generic 'ack'
/// fallback, neither of which exercises _refresh()'s error path.
class _ErroringListEngine implements HyfaeEngine {
  final _controller = StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() async => _controller.close();

  @override
  Future<int> send(EngineRequest request) async {
    _controller.add(EngineEvent(
      type: 'error',
      module: request.module,
      operation: request.operation,
      requestId: request.requestId,
      payload: const {'message': 'boom'},
    ));
    return 0;
  }
}

/// Answers successive friendship.list calls with a pre-scripted sequence
/// of (delay, payload) pairs, each delivered on its own timer — lets a
/// test control the relative arrival order of overlapping requests.
class _SequencedListEngine implements HyfaeEngine {
  _SequencedListEngine(this._responses);

  final List<({Duration delay, Map<String, Object?> payload})> _responses;
  int _callCount = 0;
  final _controller = StreamController<EngineEvent>.broadcast();

  /// How many friendship.list calls have been made so far.
  int get callCount => _callCount;

  /// Injects an engine-initiated event, as the FFI push path would.
  void emitEvent(EngineEvent event) => _controller.add(event);

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() async => _controller.close();

  @override
  Future<int> send(EngineRequest request) async {
    if (request.module == 'friendship' && request.operation == 'list') {
      final entry = _responses[_callCount++];
      Timer(entry.delay, () {
        _controller.add(EngineEvent(
          type: 'result',
          module: BackendEndpoints.friendshipModule,
          operation: BackendEndpoints.friendshipList,
          requestId: request.requestId,
          payload: entry.payload,
        ));
      });
    } else {
      _controller.add(EngineEvent(
        type: 'ack',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
      ));
    }
    return 0;
  }
}
