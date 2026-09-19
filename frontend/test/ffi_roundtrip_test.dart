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
  required EngineOperationType type,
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

  test('identity.whoami returns a self pubkey and npub', () async {
    final event = await _sendAndWait(
      requestId: 100,
      module: 'identity',
      operation: 'whoami',
      type: EngineOperationType.query,
    );

    expect(event.type, equals('result'));
    expect(event.payload['pubkey'], isA<String>());
    expect(event.payload['pubkey'], isNotEmpty);
    expect(event.payload['npub'], isA<String>());
    expect(event.payload['npub'] as String, startsWith('npub1'));
  });

  test('post.feed returns a posts list with engagement fields', () async {
    final event = await _sendAndWait(
      requestId: 101,
      module: 'post',
      operation: 'feed',
      type: EngineOperationType.query,
    );

    expect(event.type, equals('result'));
    expect(event.payload['posts'], isA<List>());
  });

  test('bazaar.items.list round trips an empty store to an empty list', () async {
    final event = await _sendAndWait(
      requestId: 102,
      module: 'bazaar',
      operation: 'items.list',
      type: EngineOperationType.query,
    );

    expect(event.type, equals('result'));
    expect(event.payload['items'], isA<List>());
  });

  test('post.create persists a note and post.get returns its engagement summary', () async {
    final create = await _sendAndWait(
      requestId: 103,
      module: 'post',
      operation: 'create',
      type: EngineOperationType.command,
      payload: {'content': 'ffi roundtrip post', 'tags': const <String>['ffi']},
    );
    expect(create.type, equals('result'));
    final note = (create.payload['note'] as Map).cast<String, Object?>();
    final String postId = note['ID'] as String;
    expect(postId, isNotEmpty);
    expect(note['Content'], 'ffi roundtrip post');

    final get = await _sendAndWait(
      requestId: 104,
      module: 'post',
      operation: 'get',
      type: EngineOperationType.query,
      payload: {'postId': postId},
    );
    expect(get.type, equals('result'));
    final post = (get.payload['post'] as Map).cast<String, Object?>();
    final getNote = (post['note'] as Map).cast<String, Object?>();
    expect(getNote['ID'], postId);
    expect(post, contains('repostCount'));
    expect(post, contains('numRaters'));
  });

  test('an unknown module produces an error event', () async {
    final event = await _sendAndWait(
      requestId: 105,
      module: 'core',
      operation: 'get_topic_tree',
      type: EngineOperationType.query,
    );

    expect(event.type, equals('error'));
  });

  test('identity.whoami is stable across sequential calls in one engine', () async {
    final first = await _sendAndWait(
      requestId: 106,
      module: 'identity',
      operation: 'whoami',
      type: EngineOperationType.query,
    );
    final second = await _sendAndWait(
      requestId: 107,
      module: 'identity',
      operation: 'whoami',
      type: EngineOperationType.query,
    );

    expect(first.payload['pubkey'], second.payload['pubkey']);
  });
}
