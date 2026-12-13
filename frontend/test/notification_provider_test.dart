import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/notification_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

/// Answers notification.list and notification.markRead with scripted
/// payloads — the same shape dm's suite uses.
class _NotificationEngine implements HyfaeEngine {
  _NotificationEngine({
    Map<String, Object?> Function(String op)? onQuery,
    void Function(EngineRequest request)? onSend,
    Future<void> Function(EngineRequest request)? beforeResponse,
  }) : _onQuery = onQuery,
       _onSend = onSend,
       _beforeResponse = beforeResponse;

  final Map<String, Object?> Function(String op)? _onQuery;
  final void Function(EngineRequest request)? _onSend;
  final Future<void> Function(EngineRequest request)? _beforeResponse;
  final _controller = StreamController<EngineEvent>.broadcast();

  void emitEvent(EngineEvent event) => _controller.add(event);

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() async => _controller.close();

  @override
  Future<int> send(EngineRequest request) async {
    _onSend?.call(request);
    final gate = _beforeResponse;
    if (gate != null) await gate(request);
    if (request.module == BackendEndpoints.notificationModule) {
      final payload =
          _onQuery?.call(request.operation) ??
          <String, Object?>{'items': <Object>[], 'unreadCount': 0};
      _controller.add(
        EngineEvent(
          type: 'result',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: payload,
        ),
      );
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

Future<void> _waitUntilLoaded(ProviderContainer container) async {
  final completer = Completer<void>();
  container.listen<NotificationCenterState>(notificationCenterProvider, (
    prev,
    next,
  ) {
    if (!next.loading && !completer.isCompleted) completer.complete();
  }, fireImmediately: true);
  await completer.future.timeout(const Duration(seconds: 2));
}

void main() {
  test('notificationCenterProvider maps items and the unread count', () async {
    final engine = _NotificationEngine(
      onQuery: (op) {
        if (op == BackendEndpoints.notificationList) {
          return {
            'items': [
              {
                'id': 'n1',
                'module': 'comment',
                'type': 'post.commented',
                'payload': {'author': 'bob', 'excerpt': 'nice post'},
                'createdAt': 300,
                'read': false,
              },
              {
                'id': 'n2',
                'module': 'dm',
                'type': 'dm.message.received',
                'payload': {'from': 'carol', 'content': 'hi'},
                'createdAt': 100,
                'read': true,
              },
            ],
            'unreadCount': 1,
          };
        }
        return {'unreadCount': 0};
      },
    );

    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    await _waitUntilLoaded(container);
    final state = container.read(notificationCenterProvider);
    expect(state.items, hasLength(2));
    expect(state.items.first.type, 'post.commented');
    expect(state.items.first.payload['excerpt'], 'nice post');
    expect(state.items.last.read, isTrue);
    expect(state.unreadCount, 1);
    expect(state.error, isNull);
  });

  test(
    'a legacy wrapped payload row still renders its inner payload',
    () async {
      // Rows written before the stored-payload fix carry the live event's
      // {for, payload} wrapper; the center must read the module's payload
      // out of them so old rows don't render blank.
      final engine = _NotificationEngine(
        onQuery: (op) {
          if (op == BackendEndpoints.notificationList) {
            return {
              'items': <Object>[
                {
                  'id': 'wrapped-row',
                  'module': 'dm',
                  'type': 'dm.message.received',
                  'payload': {
                    'for': 'some-pubkey',
                    'payload': {'from': 'carol', 'content': 'hi'},
                  },
                  'createdAt': 1,
                  'read': false,
                },
              ],
              'unreadCount': 1,
            };
          }
          return {'unreadCount': 0};
        },
      );

      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      await _waitUntilLoaded(container);
      final payload = container
          .read(notificationCenterProvider)
          .items
          .first
          .payload;
      expect(payload['content'], 'hi');
      expect(payload.containsKey('for'), isFalse);
    },
  );

  test('a notification event from any module refreshes the center', () async {
    var listCalls = 0;
    final engine = _NotificationEngine(
      onQuery: (op) {
        if (op == BackendEndpoints.notificationList) {
          listCalls++;
          return {'items': <Object>[], 'unreadCount': listCalls > 1 ? 1 : 0};
        }
        return {'unreadCount': 1};
      },
    );

    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    await _waitUntilLoaded(container);
    expect(container.read(notificationCenterProvider).unreadCount, 0);

    // A post notification (not dm) must still refresh — the center
    // is a parallel consumer of every module's events, not one module's.
    engine.emitEvent(
      const EngineEvent(
        type: 'notification',
        module: 'post',
        operation: 'post.commented',
        payload: <String, Object?>{},
      ),
    );

    final completer = Completer<void>();
    container.listen<NotificationCenterState>(notificationCenterProvider, (
      prev,
      next,
    ) {
      if (next.unreadCount == 1 && !completer.isCompleted) {
        completer.complete();
      }
    });
    await completer.future.timeout(const Duration(seconds: 2));
    expect(listCalls, greaterThanOrEqualTo(2));
  });

  test('markRead forwards the ids and refreshes', () async {
    String? seenOp;
    Map<String, Object?>? seenPayload;
    final engine = _NotificationEngine(
      onQuery: (op) {
        if (op == BackendEndpoints.notificationList) {
          return {'items': <Object>[], 'unreadCount': 2};
        }
        return {'unreadCount': 0};
      },
      onSend: (req) {
        if (req.operation == BackendEndpoints.notificationMarkRead) {
          seenOp = req.operation;
          seenPayload = req.payload;
        }
      },
    );

    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    await _waitUntilLoaded(container);
    await container
        .read(notificationCenterProvider.notifier)
        .markRead(ids: ['n1']);

    expect(seenOp, BackendEndpoints.notificationMarkRead);
    expect(seenPayload?['ids'], ['n1']);
  });

  test('a successful refresh clears the error a failed one left', () async {
    // copyWith's plain `error ?? this.error` could never clear the
    // error: a refresh that failed once (setting state.error) kept the
    // stale string forever, even after later refreshes succeeded.
    int calls = 0;
    final engine = _NotificationEngine(
      onQuery: (op) {
        if (op == BackendEndpoints.notificationList) {
          calls++;
          if (calls == 1) {
            // First refresh fails — the sendQuery contract is a result
            // event, so simulate the engine erroring via an exception
            // thrown from the query handler instead.
            throw Exception('engine: timeout');
          }
          return {'items': <Object>[], 'unreadCount': 0};
        }
        return {'unreadCount': 0};
      },
    );

    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    // Wait for the failed refresh to land its error.
    final errored = Completer<void>();
    container.listen<NotificationCenterState>(notificationCenterProvider, (
      prev,
      next,
    ) {
      if (next.error != null && !errored.isCompleted) errored.complete();
    }, fireImmediately: true);
    container.read(notificationCenterProvider);
    await errored.future.timeout(const Duration(seconds: 2));
    expect(container.read(notificationCenterProvider).error, isNotNull);

    // A second refresh succeeds — the error must be gone, not stuck.
    await container.read(notificationCenterProvider.notifier).markRead(ids: []);
    await Future<void>.delayed(Duration.zero);
    final state = container.read(notificationCenterProvider);
    expect(
      state.error,
      isNull,
      reason: 'a successful refresh clears the stale error',
    );
  });

  test('an event burst coalesces into one refresh', () async {
    // The wasm-tier freeze fix: an ingest burst emits one notification
    // event per ingested note, and a refresh per event queued one
    // notification.list per ingest. The contract is leading+trailing
    // with a 2s floor (23c): the burst's first event refreshes at
    // once, the rest of the burst coalesces into one trailing refresh
    // after the window, and bursts arriving inside the 2s floor get
    // no second leading refresh.
    var listCalls = 0;
    final engine = _NotificationEngine(
      onQuery: (op) {
        if (op == BackendEndpoints.notificationList) {
          listCalls++;
          return {'items': <Object>[], 'unreadCount': 0};
        }
        return {'unreadCount': 0};
      },
    );

    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    await _waitUntilLoaded(container);
    final initialCalls = listCalls;

    for (var i = 0; i < 10; i++) {
      engine.emitEvent(
        const EngineEvent(
          type: 'notification',
          module: 'post',
          operation: 'post.commented',
          payload: <String, Object?>{},
        ),
      );
    }
    // The burst's first event refreshes immediately (leading leg):
    // the badge answers at once, the pile behind it does not.
    await Future<void>.delayed(const Duration(milliseconds: 100));
    expect(
      listCalls,
      initialCalls + 1,
      reason: 'the first event of a burst refreshes at once',
    );

    // After the window, exactly one trailing refresh for the rest of
    // the burst.
    await Future<void>.delayed(const Duration(milliseconds: 600));
    expect(
      listCalls,
      initialCalls + 2,
      reason: 'the rest of a burst coalesces into exactly one refresh',
    );

    // A second burst inside the 2s floor: no leading refresh (the
    // floor holds), one trailing after the window.
    for (var i = 0; i < 10; i++) {
      engine.emitEvent(
        const EngineEvent(
          type: 'notification',
          module: 'post',
          operation: 'post.commented',
          payload: <String, Object?>{},
        ),
      );
    }
    await Future<void>.delayed(const Duration(milliseconds: 100));
    expect(
      listCalls,
      initialCalls + 2,
      reason: 'a burst inside the 2s floor gets no leading refresh',
    );
    await Future<void>.delayed(const Duration(milliseconds: 600));
    expect(
      listCalls,
      initialCalls + 3,
      reason: 'its trailing refresh still lands, once',
    );

    // After the floor passes (the last refresh was the second burst's
    // trailing one), a fresh burst leads again — and its remainder
    // still coalesces into one trailing refresh.
    await Future<void>.delayed(const Duration(milliseconds: 2200));
    for (var i = 0; i < 10; i++) {
      engine.emitEvent(
        const EngineEvent(
          type: 'notification',
          module: 'post',
          operation: 'post.commented',
          payload: <String, Object?>{},
        ),
      );
    }
    await Future<void>.delayed(const Duration(milliseconds: 100));
    expect(
      listCalls,
      initialCalls + 4,
      reason: 'a burst after the 2s floor leads again at once',
    );
    await Future<void>.delayed(const Duration(milliseconds: 600));
    expect(
      listCalls,
      initialCalls + 5,
      reason: 'the fresh burst still coalesces its remainder',
    );
  });

  test(
    'slow refreshes do not overlap and retain one trailing refresh',
    () async {
      final gates = <Completer<void>>[Completer<void>(), Completer<void>()];
      var listCalls = 0;
      final engine = _NotificationEngine(
        beforeResponse: (request) {
          if (request.operation != BackendEndpoints.notificationList) {
            return Future<void>.value();
          }
          listCalls++;
          final int gate = listCalls - 2;
          if (gate >= 0 && gate < gates.length) return gates[gate].future;
          return Future<void>.value();
        },
        onQuery: (op) {
          if (op == BackendEndpoints.notificationList) {
            return <String, Object?>{
              'items': <Object>[],
              'unreadCount': listCalls,
            };
          }
          return <String, Object?>{'unreadCount': 0};
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      await _waitUntilLoaded(container);
      expect(listCalls, 1);

      engine.emitEvent(
        const EngineEvent(
          type: 'notification',
          module: 'post',
          operation: 'post.commented',
          payload: <String, Object?>{},
        ),
      );
      await _untilNotification(() => listCalls == 2);
      for (var i = 0; i < 3; i++) {
        engine.emitEvent(
          const EngineEvent(
            type: 'notification',
            module: 'post',
            operation: 'post.commented',
            payload: <String, Object?>{},
          ),
        );
      }
      await Future<void>.delayed(const Duration(milliseconds: 600));
      expect(
        listCalls,
        2,
        reason: 'events and the trailing timer join the active refresh',
      );

      gates[0].complete();
      await _untilNotification(() => listCalls == 3);
      expect(listCalls, 3);
      gates[1].complete();
      await _untilNotification(
        () => container.read(notificationCenterProvider).unreadCount == 3,
      );
      expect(listCalls, 3);
    },
  );

  test(
    'events landing inside the window still produce the latest state',
    () async {
      final engine = _NotificationEngine(
        onQuery: (op) {
          if (op == BackendEndpoints.notificationList) {
            return {'items': <Object>[], 'unreadCount': 7};
          }
          return {'unreadCount': 0};
        },
      );

      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      await _waitUntilLoaded(container);
      engine.emitEvent(
        const EngineEvent(
          type: 'notification',
          module: 'post',
          operation: 'post.commented',
          payload: <String, Object?>{},
        ),
      );
      // The debounce must actually fire and refresh — the badge reaches
      // the list's answer, not a stuck zero.
      final completer = Completer<void>();
      container.listen<NotificationCenterState>(notificationCenterProvider, (
        prev,
        next,
      ) {
        if (next.unreadCount == 7 && !completer.isCompleted) {
          completer.complete();
        }
      });
      await completer.future.timeout(const Duration(seconds: 2));
      expect(container.read(notificationCenterProvider).unreadCount, 7);
    },
  );
}

Future<void> _untilNotification(bool Function() condition) async {
  for (var i = 0; i < 100; i++) {
    if (condition()) {
      return;
    }
    await Future<void>.delayed(const Duration(milliseconds: 10));
  }
  fail('condition was not met within 1s');
}
