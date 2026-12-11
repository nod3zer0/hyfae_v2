import 'dart:convert';
import 'dart:ffi';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_event_bridge.dart';

late HyfaeBindings _bindings;
late HyfaeEventBridge _bridge;

void _initEngine(String dataDir) {
  // Hermetic (same flag as ffi_roundtrip_test, lvp-finishing ticket
  // 02): without it the engine dials real bootstrap relays, and the
  // standing pump's relay connects plus the discovery sampler's
  // subscription attempt compete with the 5s request timeouts — on a
  // network-restricted test host the whoami result races real
  // connection backoff and loses.
  final config = jsonEncode({
    'dataDir': dataDir,
    'disableBootstrapRelays': true,
    // Account-provisioned boot (user-testing ticket 05's contract, same
    // fix ffi_roundtrip_test.dart needed when ticket 09 replaced the
    // stale libhyfae.so): the sealed-key era refuses a keyless boot, so
    // each fresh tmpDir asks for a new key sealed under a test
    // passphrase. Without it every request here waits out its 5 s
    // timeout behind the engine's "no account on this device yet".
    'createAccount': true,
    'password': 'ffi-test-passphrase',
  });
  _bindings.init(config);
  _bridge.start();
}

Future<EngineEvent> _request({
  required int id,
  required String module,
  required String operation,
  required Map<String, Object?> payload,
  EngineOperationType type = EngineOperationType.command,
}) async {
  _bindings.sendJson(
    jsonEncode(
      EngineRequest(
        requestId: id,
        module: module,
        operation: operation,
        type: type,
        payload: payload,
      ).toJson(),
    ),
  );
  return _bridge.stream
      .firstWhere((event) => event.requestId == id)
      .timeout(const Duration(seconds: 5));
}

void main() {
  late Directory tmpDir;

  setUp(() {
    final dylib = DynamicLibrary.open(
      '${Directory.current.path}/linux/libhyfae.so',
    );
    _bindings = HyfaeBindings(dylib);
    tmpDir = Directory.systemTemp.createTempSync('ffi_test_');
  });

  tearDown(() async {
    await _bridge.close();
    _bindings.shutdown();
    if (tmpDir.existsSync()) {
      tmpDir.deleteSync(recursive: true);
    }
  });

  test('identity.whoami returns a result event', () async {
    _bridge = HyfaeEventBridge(_bindings);
    _initEngine(tmpDir.path);

    const req = EngineRequest(
      requestId: 1,
      module: BackendEndpoints.identityModule,
      operation: BackendEndpoints.identityWhoami,
      type: EngineOperationType.query,
    );
    _bindings.sendJson(jsonEncode(req.toJson()));

    final event = await _bridge.stream
        .firstWhere((e) => e.requestId == 1)
        .timeout(const Duration(seconds: 5));

    expect(event.type, anyOf('result', 'ack'));
    expect(event.module, equals('identity'));
    expect(event.operation, equals('whoami'));
  });

  test('unknown cancellation leaves the next request unaffected', () async {
    _bridge = HyfaeEventBridge(_bindings);
    _initEngine(tmpDir.path);

    _bindings.cancelRequest(41);
    final event = await _request(
      id: 41,
      module: BackendEndpoints.identityModule,
      operation: BackendEndpoints.identityWhoami,
      type: EngineOperationType.query,
      payload: const <String, Object?>{},
    );

    expect(event.type, 'result');
    expect(event.requestId, 41);
  });

  test(
    'comment.create requires a compass and returns agreement means',
    () async {
      _bridge = HyfaeEventBridge(_bindings);
      _initEngine(tmpDir.path);
      final root = await _request(
        id: 31,
        module: BackendEndpoints.postModule,
        operation: 'create',
        payload: <String, Object?>{
          'content': 'discussion',
          'tags': <String>['golang'],
        },
      );
      expect(root.type, 'result');
      final rootNote = root.payload['note'] as Map<String, dynamic>;
      final rootId = rootNote['ID'].toString();

      final rejected = await _request(
        id: 32,
        module: BackendEndpoints.commentModule,
        operation: 'create',
        payload: <String, Object?>{
          'rootId': rootId,
          'content': 'missing a vote',
        },
      );
      expect(rejected.type, 'error');

      final accepted = await _request(
        id: 33,
        module: BackendEndpoints.commentModule,
        operation: 'create',
        payload: <String, Object?>{
          'rootId': rootId,
          'content': 'explicit neutral stance',
          'agreement': 0.0,
          'quality': 0.4,
          'mentionPubkeys': <String>[
            'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
          ],
        },
      );
      expect(accepted.type, 'result');
      final comment = accepted.payload['comment'] as Map<String, dynamic>;
      final commentId = comment['ID'].toString();
      final mentions = comment['Mentions'] as List<dynamic>?;
      expect(
        mentions,
        contains(
          'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
        ),
      );
      final list = await _request(
        id: 34,
        module: BackendEndpoints.commentModule,
        operation: 'list',
        type: EngineOperationType.query,
        payload: <String, Object?>{'rootId': rootId},
      );
      expect(list.type, 'result');
      expect(list.payload['agreements'], <String, Object?>{commentId: 0.0});
      expect(list.payload['agreementMeans'], <String, Object?>{rootId: 0.0});
    },
  );

  test('unknown module returns an error event', () async {
    _bridge = HyfaeEventBridge(_bindings);
    _initEngine(tmpDir.path);

    const req = EngineRequest(
      requestId: 2,
      module: 'nonexistent_module',
      operation: 'do_something',
      type: EngineOperationType.query,
    );
    _bindings.sendJson(jsonEncode(req.toJson()));

    final event = await _bridge.stream
        .firstWhere((e) => e.requestId == 2)
        .timeout(const Duration(seconds: 5));

    expect(event.type, equals('error'));
    expect(event.requestId, equals(2));
  });

  test('multiple requests get distinct responses', () async {
    _bridge = HyfaeEventBridge(_bindings);
    _initEngine(tmpDir.path);

    final receivedIds = <int>{};
    final sub = _bridge.stream.listen((e) {
      if (e.requestId != null) receivedIds.add(e.requestId!);
    });

    for (var i = 10; i < 13; i++) {
      final req = EngineRequest(
        requestId: i,
        module: BackendEndpoints.identityModule,
        operation: BackendEndpoints.identityWhoami,
        type: EngineOperationType.query,
      );
      _bindings.sendJson(jsonEncode(req.toJson()));
    }

    await Future<void>.delayed(const Duration(seconds: 2));
    await sub.cancel();

    expect(receivedIds, containsAll([10, 11, 12]));
  });
}
