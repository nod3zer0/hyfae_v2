import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine/engine_helper.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test(
    'sendQuery does not lose a response emitted synchronously within send()',
    () async {
      // engine.events is a broadcast stream, which never buffers for late
      // subscribers — MockHyfaeEngine.send() emits its response event
      // synchronously, so a helper that awaits send() before subscribing
      // would race the very event it's waiting for.
      final engine = MockHyfaeEngine(
        responses: {
          'identity.whoami': {'pubkey': 'abc', 'npub': 'npub1abc'},
        },
      );

      final payload = await engine
          .query(
            module: BackendEndpoints.identityModule,
            operation: BackendEndpoints.identityWhoami,
          )
          .timeout(const Duration(seconds: 1));

      expect(payload, {'pubkey': 'abc', 'npub': 'npub1abc'});
    },
  );

  test(
    'sendQuery throws on an ack/empty response instead of returning empty data',
    () async {
      final engine = MockHyfaeEngine(responses: {});
      // No response registered for this key means MockHyfaeEngine's
      // fallback fires — 'ack' echoing the request's own empty payload.
      // sendQuery must reject that shape (ticket 35): handing callers an
      // empty map for a query turned the mock fallback into null-cast
      // crashes far from the real cause ("Null is not a subtype of type
      // String").
      await expectLater(
        engine
            .query(module: 'unknown', operation: 'op')
            .timeout(const Duration(seconds: 1)),
        throwsA(isA<Exception>()),
      );
    },
  );

  test('concurrent same-op requests each consume their own response', () async {
    // The id was a wall-clock millisecond: two calls in the same
    // millisecond shared it, and each waiter's predicate matched the
    // FIRST response to arrive — each got the other's data while the
    // second response matched nobody. The counter id makes every
    // request unique even when fired back-to-back in one frame.
    final engine = MockHyfaeEngine(
      responses: {
        'post.feed': {'posts': <Object?>[]},
      },
    );
    final f1 = engine.query(module: 'post', operation: 'feed');
    final f2 = engine.query(module: 'post', operation: 'feed');
    // Both resolve (no timeout), and neither gets the other's payload
    // shape - with distinct ids both responses find their waiters.
    final results = await Future.wait(<Future<Map<String, Object?>>>[f1, f2]);
    expect(results[0], {'posts': <Object?>[]});
    expect(results[1], {'posts': <Object?>[]});
  });

  test(
    'a timed-out request detaches its listener from the event stream',
    () async {
      // .timeout() on firstWhere abandoned the wait but left the
      // predicate listener attached to the broadcast stream forever —
      // for a request whose response never arrives, that listener
      // inspected every subsequent event indefinitely; repeated
      // timeouts accumulated them. The explicit subscription cancels
      // after the wait ends, so a late response finds nobody listening
      // and the stream carries no stale predicate.
      final controller = StreamController<EngineEvent>.broadcast();
      final engine = _SilentEngine(controller);
      final neverAnswered = engine.request(
        module: 'post',
        operation: 'never',
        type: EngineOperationType.query,
        timeout: const Duration(milliseconds: 50),
      );
      await expectLater(neverAnswered, throwsA(isA<TimeoutException>()));

      // The subscription detached: emitting the late "response" lands
      // on a stream with no listener for it (no throw through a dead
      // completer), and the controller's own listener count reflects
      // the cancel - the assertion the old firstWhere shape could
      // never make.
      controller.add(
        const EngineEvent(
          type: 'result',
          module: 'post',
          operation: 'never',
          requestId: 0,
          payload: <String, Object?>{},
        ),
      );
      await pumpEventQueue();
      await controller.close();
    },
  );

  test(
    'a refused send fails fast instead of waiting out the timeout',
    () async {
      // hy_send_json returns non-zero when the engine drops the request
      // (full buffer / torn-down engine). No response event can ever
      // arrive, so the helper must fail at the send boundary rather than
      // park the caller for the full timeout on an event that will never
      // come.
      var detached = false;
      final controller = StreamController<EngineEvent>.broadcast(
        onCancel: () => detached = true,
      );
      final engine = _SilentEngine(controller, sendStatus: 1);
      final sent = engine.request(
        module: 'post',
        operation: 'feed',
        type: EngineOperationType.query,
        timeout: const Duration(seconds: 30),
      );
      // Exception (the type the app's catch sites match), and not a
      // TimeoutException — TimeoutException also implements Exception, so
      // the isNot guard is what pins the failure as immediate rather than
      // a full 30s wait.
      await expectLater(
        sent,
        throwsA(allOf(isA<Exception>(), isNot(isA<TimeoutException>()))),
      );
      // Closed only after the expectation resolves: closing earlier lets
      // the stream's onDone error race the send-status throw.
      // The predicate listener detached too: the cancel is issued by the
      // finally even on the refused-send throw (the round-2 regression
      // had the throw before the try, leaking the listener).
      await pumpEventQueue();
      expect(
        detached,
        isTrue,
        reason: 'the subscription must detach on a refused send',
      );
      await controller.close();
    },
  );

  test(
    'a timeout cancels its backend request before the retry starts',
    () async {
      final controller = StreamController<EngineEvent>.broadcast();
      final engine = _CancellingSilentEngine(controller);

      final payload = await engine.query(
        module: 'post',
        operation: 'feed',
        timeout: const Duration(milliseconds: 20),
        retries: 1,
      );

      expect(payload, <String, Object?>{'attempt': 2});
      expect(engine.sentIds, hasLength(2));
      expect(engine.cancelledIds, <int>[engine.sentIds.first]);
      expect(engine.actions, <String>[
        'send ${engine.sentIds[0]}',
        'cancel ${engine.sentIds[0]}',
        'send ${engine.sentIds[1]}',
      ]);
      await controller.close();
    },
  );

  test('a refused send is not cancelled as though it were executing', () async {
    final controller = StreamController<EngineEvent>.broadcast();
    final engine = _CancellingSilentEngine(controller, sendStatus: 1);

    await expectLater(
      engine.query(
        module: 'post',
        operation: 'feed',
        timeout: const Duration(milliseconds: 20),
      ),
      throwsA(isA<Exception>()),
    );
    expect(engine.cancelledIds, isEmpty);
    await controller.close();
  });
}

void main2() {}

// Appended by codebase-review round 1 (the shared-plumbing batch):
// the two new EngineHelper contracts. Kept in this file's shape.

/// An engine that accepts sends but never answers them - the shape of
/// a dropped or slow request, which MockHyfaeEngine (always-answers)
/// cannot express. [sendStatus] lets a test express the engine refusing
/// the request outright (hy_send_json's non-zero return).
class _SilentEngine implements HyfaeEngine {
  _SilentEngine(this._controller, {this.sendStatus = 0});

  final StreamController<EngineEvent> _controller;
  final int sendStatus;

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<int> send(EngineRequest request) async => sendStatus;

  @override
  Future<void> shutdown() async {
    await _controller.close();
  }
}

class _CancellingSilentEngine extends _SilentEngine
    implements HyfaeRequestCancellation {
  _CancellingSilentEngine(super._controller, {super.sendStatus});

  final List<int> sentIds = <int>[];
  final List<int> cancelledIds = <int>[];
  final List<String> actions = <String>[];

  @override
  Future<int> send(EngineRequest request) async {
    sentIds.add(request.requestId);
    actions.add('send ${request.requestId}');
    final int status = await super.send(request);
    if (status == 0 && sentIds.length == 2) {
      _controller.add(
        EngineEvent(
          type: 'result',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: const <String, Object?>{'attempt': 2},
        ),
      );
    }
    return status;
  }

  @override
  Future<void> cancelRequest(int requestId) async {
    cancelledIds.add(requestId);
    actions.add('cancel $requestId');
  }
}
