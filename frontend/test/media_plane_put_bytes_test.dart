// live-app-fixes ticket 08, the plane half on the Dart side: the
// browser tier's media.put carries bytes, never a path. This pins the
// wire shape (`dataBase64` set, `filePath` absent) and the shared tail
// both doors go through (identity parse, mimeType fold), so a
// regression back to the path door fails here instead of live in a
// browser.
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/models/post.dart' show MediaAttachment;
import 'package:frontend/shared/providers/media_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test('putBytes crosses with dataBase64 and never filePath', () async {
    final List<EngineRequest> sent = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: const <String, Map<String, Object?>>{
        'media.put': <String, Object?>{'cid': 'bafyweb', 'sha256': 'aa11'},
      },
      onSend: sent.add,
    );

    final MediaAttachment attachment = await MediaPlane(engine).putBytes(
      Uint8List.fromList('browser-picked bytes'.codeUnits),
      mimeType: 'image/png',
    );

    expect(attachment.cid, 'bafyweb');
    expect(attachment.sha256, 'aa11');
    expect(attachment.mimeType, 'image/png');
    final Map<String, Object?> payload = sent.single.payload;
    expect(
      payload['dataBase64'],
      base64Encode('browser-picked bytes'.codeUnits),
    );
    expect(payload.containsKey('filePath'), isFalse);
  });

  test('put keeps the path door and sends no dataBase64', () async {
    final List<EngineRequest> sent = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: const <String, Map<String, Object?>>{
        'media.put': <String, Object?>{'cid': 'bafypath', 'sha256': 'bb22'},
      },
      onSend: sent.add,
    );

    await MediaPlane(engine).put('/tmp/photo.png');

    final Map<String, Object?> payload = sent.single.payload;
    expect(payload['filePath'], '/tmp/photo.png');
    expect(payload.containsKey('dataBase64'), isFalse);
  });
}
