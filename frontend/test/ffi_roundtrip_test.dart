import 'dart:convert';
import 'dart:ffi';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_event_bridge.dart';

late HyfaeBindings _bindings;
late HyfaeEventBridge _bridge;

Future<EngineEvent> _sendAndWait({
  required int requestId,
  required String module,
  required String operation,
  EngineOperationType type = EngineOperationType.query,
  Map<String, Object?> payload = const {},
  Duration timeout = const Duration(seconds: 5),
}) async {
  final req = EngineRequest(
    requestId: requestId,
    module: module,
    operation: operation,
    type: type,
    payload: payload,
  );
  _bindings.sendJson(jsonEncode(req.toJson()));
  return _bridge.stream
      .firstWhere((e) => e.requestId == requestId)
      .timeout(timeout);
}

void main() {
  late Directory tmpDir;

  setUp(() {
    final dylib =
        DynamicLibrary.open('${Directory.current.path}/linux/libhyfae.so');
    _bindings = HyfaeBindings(dylib);
    _bridge = HyfaeEventBridge(_bindings);
    tmpDir = Directory.systemTemp.createTempSync('ffi_roundtrip_');
    _bindings.init(jsonEncode({'dataDir': tmpDir.path}));
    _bridge.start();
  });

  tearDown(() async {
    await _bridge.close();
    _bindings.shutdown();
    if (tmpDir.existsSync()) {
      tmpDir.deleteSync(recursive: true);
    }
  });

  test('identity.generate returns pubkey and mnemonic', () async {
    final event = await _sendAndWait(
      requestId: 100,
      module: 'identity',
      operation: 'generate',
      type: EngineOperationType.command,
    );

    expect(event.type, equals('result'));
    expect(event.payload, contains('nostrNpub'));
    expect(event.payload['nostrNpub'], isA<String>());
    expect((event.payload['nostrNpub'] as String), startsWith('npub1'));
    expect(event.payload, contains('mnemonic'));
  });

  test('core.get_topic_tree returns topics list', () async {
    final event = await _sendAndWait(
      requestId: 101,
      module: 'core',
      operation: 'get_topic_tree',
    );

    expect(event.type, equals('result'));
    expect(event.payload, contains('topics'));
    expect(event.payload['topics'], isA<List>());
  });

  test('network.graph.get returns nodes and edges', () async {
    final event = await _sendAndWait(
      requestId: 102,
      module: 'network',
      operation: 'graph.get',
    );

    expect(event.type, equals('result'));
    expect(event.payload, contains('nodes'));
    expect(event.payload, contains('edges'));
  });

  test('twitter.feed.get returns posts structure', () async {
    final event = await _sendAndWait(
      requestId: 103,
      module: 'twitter',
      operation: 'feed.get',
    );

    expect(event.type, equals('result'));
    expect(event.payload, contains('items'));
  });

  test('sequential identity generate + network graph roundtrip', () async {
    final genEvent = await _sendAndWait(
      requestId: 200,
      module: 'identity',
      operation: 'generate',
      type: EngineOperationType.command,
    );
    expect(genEvent.type, equals('result'));

    final graphEvent = await _sendAndWait(
      requestId: 201,
      module: 'network',
      operation: 'graph.get',
    );
    expect(graphEvent.type, equals('result'));
    final nodes = graphEvent.payload['nodes'] as List?;
    expect(nodes, isNotNull);
    expect(
      nodes!.any((n) => (n as Map)['kind'] == 'self'),
      isTrue,
      reason: 'after identity generate, graph should contain a self node',
    );
  });
}
