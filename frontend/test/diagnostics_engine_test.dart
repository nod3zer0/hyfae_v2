import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/shared/engine/engine_helper.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// EngineHelper instrumentation (user-testing ticket 07): every way an op
/// can fail must leave an entry in the diagnostics buffer, and the
/// buffer must never carry a request payload — the second half is the
/// privacy claim, exercised with a planted marker string.
DiagnosticsStore get store => DiagnosticsStore.instance;

void main() {
  setUp(() => DiagnosticsStore.instance.reset());

  test(
    'an error event becomes an opError entry with the round-trip time',
    () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        failures: <String, Map<String, Object?>>{
          'post.sync': <String, Object?>{'message': 'relay unreachable'},
        },
      );
      addTearDown(engine.shutdown);

      await expectLater(
        EngineHelper.sendQuery(
          engine: engine,
          module: 'post',
          operation: 'sync',
        ),
        throwsA(isA<Exception>()),
      );

      expect(store.length, 1);
      final DiagnosticsEntry entry = store.entries.single;
      expect(entry.kind, DiagnosticsKind.opError);
      expect(entry.module, 'post');
      expect(entry.operation, 'sync');
      expect(entry.message, contains('relay unreachable'));
      expect(entry.latencyMs, isNotNull);
    },
  );

  test('an unstubbed query becomes an opNoData entry', () async {
    final MockHyfaeEngine engine = MockHyfaeEngine();
    addTearDown(engine.shutdown);

    await expectLater(
      EngineHelper.sendQuery(
        engine: engine,
        module: 'wiki',
        operation: 'getPage',
      ),
      throwsA(isA<Exception>()),
    );

    // One entry: the ack-with-no-data below. (A waiter that never matched
    // would hang; the mock acks immediately, then the helper throws.)
    expect(store.length, 1);
    expect(store.entries.single.kind, DiagnosticsKind.opNoData);
    expect(store.entries.single.operation, 'getPage');
  });

  test('a silent engine becomes an opTimeout entry', () async {
    final _SilentEngine engine = _SilentEngine();
    addTearDown(engine.shutdown);

    await expectLater(
      EngineHelper.sendQuery(
        engine: engine,
        module: 'post',
        operation: 'getFeed',
        timeout: const Duration(milliseconds: 50),
      ),
      throwsA(isA<TimeoutException>()),
    );

    expect(store.length, 1);
    final DiagnosticsEntry entry = store.entries.single;
    expect(entry.kind, DiagnosticsKind.opTimeout);
    expect(entry.latencyMs, isNotNull);
  });

  test('a send refusal becomes an opRefused entry, recorded once', () async {
    final _RefusingEngine engine = _RefusingEngine();
    addTearDown(engine.shutdown);

    await expectLater(
      EngineHelper.sendCommand(engine: engine, module: 'dm', operation: 'send'),
      throwsA(isA<Exception>()),
    );

    // The refused path throws after recording; a leaked double-record is
    // what the recorded flag in sendRequest guards.
    expect(store.length, 1);
    final DiagnosticsEntry entry = store.entries.single;
    expect(entry.kind, DiagnosticsKind.opRefused);
    expect(entry.message, contains('send status: 1'));
  });

  test('a send that throws becomes an opRefused entry', () async {
    final _ThrowingSendEngine engine = _ThrowingSendEngine();
    addTearDown(engine.shutdown);

    await expectLater(
      EngineHelper.sendQuery(
        engine: engine,
        module: 'media',
        operation: 'upload',
      ),
      throwsA(isA<StateError>()),
    );

    expect(store.length, 1);
    expect(store.entries.single.kind, DiagnosticsKind.opRefused);
    expect(
      store.entries.single.message,
      contains('request never reached an answer'),
    );
  });

  test('the buffer never carries request payload text', () async {
    // The ticket's privacy claim, spelled out with a planted marker: if
    // any path echoes a request payload into a diagnostics entry, the
    // export contains the marker and this fails loudly.
    final MockHyfaeEngine engine = MockHyfaeEngine(
      failures: <String, Map<String, Object?>>{
        'post.publish': <String, Object?>{'message': 'validation failed'},
      },
    );
    addTearDown(engine.shutdown);

    await expectLater(
      EngineHelper.sendCommand(
        engine: engine,
        module: 'post',
        operation: 'publish',
        payload: const <String, Object?>{
          'text': 'PRIVATE CONTENT MARKER',
          'tags': <String>['mycology'],
        },
      ),
      throwsA(isA<Exception>()),
    );

    final String bundle = store.exportText();
    expect(bundle, isNot(contains('PRIVATE CONTENT MARKER')));
    expect(bundle, isNot(contains('mycology')));
    expect(store.length, 1);
    expect(store.entries.single.kind, DiagnosticsKind.opError);
  });

  test('the buffer never carries payload text echoed back by an ack', () async {
    // The mock engine's fallback ack RETURNS THE REQUEST PAYLOAD (its
    // "no data would be a lie" hook). If EngineHelper ever recorded the
    // event payload on that path, the marker would land in the buffer.
    final MockHyfaeEngine engine = MockHyfaeEngine();
    addTearDown(engine.shutdown);

    await expectLater(
      EngineHelper.sendQuery(
        engine: engine,
        module: 'post',
        operation: 'getFeed',
        payload: const <String, Object?>{'q': 'PRIVATE CONTENT MARKER'},
      ),
      throwsA(isA<Exception>()),
    );

    expect(store.exportText(), isNot(contains('PRIVATE CONTENT MARKER')));
    expect(store.entries.single.kind, DiagnosticsKind.opNoData);
  });
}

/// Answers sends with 0 but never emits: the timeout path, without having
/// to wait four seconds of fake clock through the scheduler.
class _SilentEngine implements HyfaeEngine {
  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() => _controller.close();

  @override
  Future<int> send(EngineRequest request) async => 0;
}

/// Non-zero send status: the request buffer full / engine torn down path.
class _RefusingEngine implements HyfaeEngine {
  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() => _controller.close();

  @override
  Future<int> send(EngineRequest request) async => 1;
}

/// The send call itself throws (the wasm transport's shape when the worker
/// is gone).
class _ThrowingSendEngine implements HyfaeEngine {
  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() => _controller.close();

  @override
  Future<int> send(EngineRequest request) {
    throw StateError('worker terminated');
  }
}
