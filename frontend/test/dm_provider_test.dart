import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/dm/dm_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

/// Keeps a provider (NotifierProvider.autoDispose) alive for the rest of
/// the test.
Future<void> _waitUntilConversationsLoaded(ProviderContainer container) async {
  final completer = Completer<void>();
  container.listen<DmConversationsState>(dmConversationsProvider, (prev, next) {
    if (!next.loading && !completer.isCompleted) completer.complete();
  }, fireImmediately: true);
  await completer.future.timeout(const Duration(seconds: 2));
}

/// Answers successive dm.conversations/dm.history calls with a scripted
/// sequence of (delay, payload) pairs.
class _SequencedDmEngine implements HyfaeEngine {
  _SequencedDmEngine(this._responses);

  final List<({Duration delay, Map<String, Object?> payload})> _responses;
  int _callCount = 0;
  final _controller = StreamController<EngineEvent>.broadcast();

  int get callCount => _callCount;

  void emitEvent(EngineEvent event) => _controller.add(event);

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() async => _controller.close();

  @override
  Future<int> send(EngineRequest request) async {
    if (request.module == 'dm' &&
        (request.operation == 'conversations' ||
            request.operation == 'history')) {
      final entry = _responses[_callCount++];
      Timer(entry.delay, () {
        _controller.add(
          EngineEvent(
            type: 'result',
            module: BackendEndpoints.dmModule,
            operation: request.operation,
            requestId: request.requestId,
            payload: entry.payload,
          ),
        );
      });
    } else {
      _controller.add(
        EngineEvent(
          type: 'ack',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
        ),
      );
    }
    return 0;
  }
}

void main() {
  test(
    'dmConversationsProvider maps conversations[] with their latest message',
    () async {
      final engine = _SequencedDmEngine([
        (
          delay: const Duration(milliseconds: 1),
          payload: {
            'conversations': [
              {
                'id': 'm2',
                'author': 'peerA',
                'peer': 'peerA',
                'content': 'latest from them',
                'createdAt': 2,
              },
            ],
          },
        ),
      ]);
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      await _waitUntilConversationsLoaded(container);

      final state = container.read(dmConversationsProvider);
      expect(state.error, isNull);
      expect(state.conversations, hasLength(1));
      expect(state.conversations.first.peer, 'peerA');
      expect(state.conversations.first.lastMessage.content, 'latest from them');
    },
  );

  test('dmThreadProvider sends dm.send with the peer and content', () async {
    final requests = <EngineRequest>[];
    final engine = _SequencedDmEngine([
      (
        delay: const Duration(milliseconds: 1),
        payload: {'messages': <Object?>[]},
      ),
      (
        delay: const Duration(milliseconds: 1),
        payload: {'messages': <Object?>[]},
      ),
    ]);
    // onSend-style capture: wrap send.
    final engineForCapture = _CapturingEngine(engine, requests.add);
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engineForCapture)],
    );
    addTearDown(container.dispose);

    final completer = Completer<void>();
    container.listen<DmThreadState>(dmThreadProvider('peerB'), (prev, next) {
      if (!next.loading && !completer.isCompleted) completer.complete();
    }, fireImmediately: true);
    await completer.future.timeout(const Duration(seconds: 2));

    await container
        .read(dmThreadProvider('peerB').notifier)
        .send('hello there', refs: ['nevent1abc']);

    final req = requests.firstWhere((r) => r.operation == 'send');
    expect(req.module, 'dm');
    expect(req.payload, {
      'peerPubkey': 'peerB',
      'content': 'hello there',
      'refs': ['nevent1abc'],
    });
  });

  test('a dm notification triggers a conversations refresh', () async {
    final engine = _SequencedDmEngine([
      (
        delay: const Duration(milliseconds: 1),
        payload: {'conversations': <Object?>[]},
      ),
      (
        delay: const Duration(milliseconds: 1),
        payload: {
          'conversations': [
            {
              'id': 'm1',
              'author': 'peerA',
              'peer': 'peerA',
              'content': 'you up?',
              'createdAt': 5,
            },
          ],
        },
      ),
    ]);
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    await _waitUntilConversationsLoaded(container);
    expect(container.read(dmConversationsProvider).conversations, isEmpty);

    engine.emitEvent(
      const EngineEvent(
        type: 'notification',
        module: 'dm',
        operation: 'dm.message.received',
        payload: <String, Object?>{
          'for': 'me',
          'payload': <String, Object?>{'from': 'peerA', 'content': 'you up?'},
        },
      ),
    );

    for (var i = 0; i < 50; i++) {
      await Future<void>.delayed(const Duration(milliseconds: 10));
      if (container.read(dmConversationsProvider).conversations.isNotEmpty) {
        break;
      }
    }
    expect(
      container.read(dmConversationsProvider).conversations.first.peer,
      'peerA',
    );
  });

  test('a non-dm notification does not trigger a refresh', () async {
    final engine = _SequencedDmEngine([
      (
        delay: const Duration(milliseconds: 1),
        payload: {'conversations': <Object?>[]},
      ),
    ]);
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    await _waitUntilConversationsLoaded(container);

    engine.emitEvent(
      const EngineEvent(
        type: 'notification',
        module: 'post',
        operation: 'post.commented',
        payload: <String, Object?>{
          'for': 'me',
          'payload': <String, Object?>{'peer': 'x'},
        },
      ),
    );

    await Future<void>.delayed(const Duration(milliseconds: 100));
    expect(engine.callCount, 1);
  });
}

/// Forwards send() to the wrapped engine while recording every request —
/// the capture MockHyfaeEngine's onSend provides, composed over the
/// sequenced engine instead.
class _CapturingEngine implements HyfaeEngine {
  _CapturingEngine(this._inner, this._onSend);

  final HyfaeEngine _inner;
  final void Function(EngineRequest) _onSend;

  @override
  Stream<EngineEvent> get events => _inner.events;

  @override
  Future<void> initialize() => _inner.initialize();

  @override
  Future<void> shutdown() => _inner.shutdown();

  @override
  Future<int> send(EngineRequest request) {
    _onSend(request);
    return _inner.send(request);
  }
}
