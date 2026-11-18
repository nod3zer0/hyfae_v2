import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/utils/model_artifact.dart';

/// Desktop artifact delivery (tag-suggestion ticket 02): the app-bundle
/// asset lands in DataDir so the Go suggestHost's disk path finds it.
void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late Directory tmp;

  setUp(() {
    tmp = Directory.systemTemp.createTempSync('hyfae_model_artifact');
  });

  tearDown(() {
    tmp.deleteSync(recursive: true);
  });

  test('copies the asset into the data dir when absent', () async {
    final List<int> modelBytes = List<int>.generate(64, (i) => i);
    // Serve the asset through a stub bundle: rootBundle's load is
    // what the real app drives, so the seam under test is the copy
    // logic around it.
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMessageHandler('flutter/assets', (message) async {
          final ByteData reply = ByteData.view(
            Uint8List.fromList(modelBytes).buffer,
          );
          return reply;
        });
    addTearDown(() {
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMessageHandler('flutter/assets', null);
    });

    await ensureModelArtifact(tmp.path);

    final File landed = File(
      '${tmp.path}${Platform.pathSeparator}$kModelArtifactName',
    );
    expect(
      landed.existsSync(),
      isTrue,
      reason: 'the artifact must land in the data dir',
    );
    expect(landed.readAsBytesSync(), modelBytes);
  });

  test('leaves an existing artifact untouched', () async {
    final File landed = File(
      '${tmp.path}${Platform.pathSeparator}$kModelArtifactName',
    );
    landed.writeAsBytesSync([1, 2, 3]);
    // No mock handler: if the copy path ran, rootBundle.load would be
    // hit and (with no asset present) throw — swallowed, but the
    // existing file must not be rewritten either way. A write would
    // show up as truncated or different bytes.
    await ensureModelArtifact(tmp.path);
    expect(landed.readAsBytesSync(), [1, 2, 3]);
  });

  test('a missing asset is silence, not an error', () async {
    // The fresh-clone state: no asset in the bundle. Served explicitly
    // as an empty reply, because once the derived artifact has been
    // copied into assets/ (make model-frontend), rootBundle finds the
    // REAL file on disk and this test would silently stop testing
    // absence. A null reply here is what rootBundle.load surfaces as
    // a missing-asset Error, the case the bare catch exists for.
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMessageHandler('flutter/assets', (message) async => null);
    addTearDown(() {
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMessageHandler('flutter/assets', null);
    });

    await ensureModelArtifact(tmp.path);
    final File landed = File(
      '${tmp.path}${Platform.pathSeparator}$kModelArtifactName',
    );
    expect(
      landed.existsSync(),
      isFalse,
      reason: 'no asset, no artifact: the feature stays off',
    );
  });
}
