import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

DiagnosticsStore get store => DiagnosticsStore.instance;

void main() {
  setUp(() => DiagnosticsStore.instance.reset());

  test('the ring keeps only the newest 256 entries', () {
    for (int i = 0; i < 300; i++) {
      store.recordOpError(
        module: 'post',
        operation: 'sync',
        message: 'failure m$i',
      );
    }
    expect(store.length, 256);
    // Oldest survivor is #44 (300 - 256); the tail is the newest.
    expect(store.entries.first.message, 'failure m44');
    expect(store.entries.last.message, 'failure m299');
  });

  test('every text field answers to the 400-rune cap', () {
    final String long = 'x' * 1000;
    store.recordOpError(
      module: 'post',
      operation: 'sync',
      message: long,
    );
    store.recordRenderError(message: long, detail: long);
    expect(store.entries[0].message.length, DiagnosticsStore.textCap);
    expect(store.entries[1].detail!.length, DiagnosticsStore.textCap);
  });

  test('exportText is one JSON document, newest first', () {
    store.recordOpError(
      module: 'post',
      operation: 'sync',
      message: 'first',
      latencyMs: 12,
    );
    store.recordOpTimeout(
      module: 'wiki',
      operation: 'getPage',
      message: 'second',
    );
    final Map<String, Object?> doc =
        (jsonDecode(store.exportText()) as Map).cast<String, Object?>();
    expect(doc['app'], 'hyfae');
    expect(doc.containsKey('generatedAt'), isTrue);
    final List<Object?> entries = doc['entries'] as List<Object?>;
    expect(entries.length, 2);
    final Map<String, Object?> newest = (entries.first as Map).cast();
    expect(newest['kind'], 'opTimeout');
    expect(newest['module'], 'wiki');
    final Map<String, Object?> oldest = (entries.last as Map).cast();
    expect(oldest['kind'], 'opError');
    expect(oldest['latencyMs'], 12);
  });

  test('attachEngine records only log-type events, with level and error attr',
      () async {
    final MockHyfaeEngine engine = MockHyfaeEngine();
    addTearDown(engine.shutdown);
    store.attachEngine(engine);

    engine.emit(
      const EngineEvent(
        type: 'log',
        module: 'relay',
        operation: 'log',
        payload: <String, Object?>{
          'level': 'error',
          'message': 'dial failed',
          'error': 'connection refused',
        },
      ),
    );
    engine.emit(
      const EngineEvent(
        type: 'notification',
        module: 'push',
        operation: 'push',
        payload: <String, Object?>{'message': 'not a log line'},
      ),
    );
    // emit() during listen: the event is delivered on the microtask queue.
    await Future<void>.delayed(Duration.zero);

    expect(store.length, 1);
    final DiagnosticsEntry entry = store.entries.single;
    expect(entry.kind, DiagnosticsKind.engineLog);
    expect(entry.module, 'relay');
    expect(entry.operation, 'log');
    expect(entry.message, 'error: dial failed');
    expect(entry.detail, 'connection refused');
  });

  test('attachEngine swaps the subscription: the old engine goes quiet',
      () async {
    final MockHyfaeEngine first = MockHyfaeEngine();
    final MockHyfaeEngine second = MockHyfaeEngine();
    addTearDown(first.shutdown);
    addTearDown(second.shutdown);
    store.attachEngine(first);
    store.attachEngine(second); // a re-boot hands the app a new engine

    const EngineEvent line = EngineEvent(
      type: 'log',
      module: 'post',
      operation: 'log',
      payload: <String, Object?>{'level': 'warn', 'message': 'ingest slow'},
    );
    first.emit(line);
    second.emit(line);
    await Future<void>.delayed(Duration.zero);

    expect(store.length, 1);
  });
}
