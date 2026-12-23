// live-app-fixes ticket 08, the composer half: on the browser tier a
// picked image is bytes out of the browser's blob store, and both the
// preview and the upload have to ride those bytes — Image.file asserts
// on web (the live failure: "image.dart:525"), and the engine cannot
// open a blob: URL (the live "file does not exist" from media.put).
// The tier seam stands in for kIsWeb, which a VM test cannot flip;
// doctrine (absence-proves-nothing) has each arm assert the
// CONSTRUCTED Image provider type, never a pixel.
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:image_picker/image_picker.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

/// The 1x1 transparent PNG, spelled in bytes (the fixture
/// post_card_plane_media_test.dart introduced).
final Uint8List _png = Uint8List.fromList(<int>[
  137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82, //
  0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 31, 21, 196, 137, //
  0, 0, 0, 13, 73, 68, 65, 84, 120, 156, 99, 250, 81, 0, 0, 0, //
  8, 0, 1, 232, 100, 152, 97, 0, 0, 0, 0, 73, 69, 78, 68, //
  174, 66, 96, 130, //
]);

/// The web picker's answer, shaped the way the web plugin shapes it:
/// bytes in memory, no filesystem — XFile.fromData's readAsBytes
/// completes as a microtask, so nothing out-races the widget test's
/// clock the way a dart:io File read does.
XFile _pickedPng() =>
    XFile.fromData(_png, name: 'picked.png', mimeType: 'image/png');

class _FakePicker extends ImagePicker {
  _FakePicker(this.files);

  final List<XFile> files;

  @override
  Future<List<XFile>> pickMultiImage({
    double? maxWidth,
    double? maxHeight,
    int? imageQuality,
    int? limit,
    bool requestFullMetadata = true,
  }) async => files;
}

Future<void> _attachFromGallery(
  WidgetTester tester,
  List<EngineRequest> sent,
) async {
  SharedPreferences.setMockInitialValues(<String, Object>{});
  await pumpLocalizedApp(
    tester,
    ComposeScreen(pickerOverride: _FakePicker([_pickedPng()])),
    responses: const <String, Map<String, Object?>>{
      'post.suggestTags': <String, Object?>{'suggestions': <Object>[]},
      'media.put': <String, Object?>{'cid': 'bafyweb', 'sha256': 'aa11'},
    },
    onSend: sent.add,
  );
  await tester.pumpAndSettle();
  await tester.ensureVisible(find.text('Gallery'));
  await tester.tap(find.text('Gallery'));
  await tester.pumpAndSettle();
}

void main() {
  tearDown(() => ComposeScreen.composeOnWeb = kIsWeb);

  testWidgets('the web tier previews from picked bytes, never a file', (
    WidgetTester tester,
  ) async {
    ComposeScreen.composeOnWeb = true;
    final List<EngineRequest> sent = <EngineRequest>[];
    await _attachFromGallery(tester, sent);

    expect(
      find.byWidgetPredicate(
        (Widget w) => w is Image && w.image is MemoryImage,
      ),
      findsOneWidget,
    );
    expect(
      find.byWidgetPredicate((Widget w) => w is Image && w.image is FileImage),
      findsNothing,
    );
  });

  testWidgets('the native tier previews from the picked path', (
    WidgetTester tester,
  ) async {
    ComposeScreen.composeOnWeb = false;
    final List<EngineRequest> sent = <EngineRequest>[];
    await _attachFromGallery(tester, sent);

    expect(
      find.byWidgetPredicate((Widget w) => w is Image && w.image is FileImage),
      findsOneWidget,
    );
    expect(
      find.byWidgetPredicate(
        (Widget w) => w is Image && w.image is MemoryImage,
      ),
      findsNothing,
    );
  });

  testWidgets('the web tier uploads through putBytes on submit', (
    WidgetTester tester,
  ) async {
    ComposeScreen.composeOnWeb = true;
    final List<EngineRequest> sent = <EngineRequest>[];
    await _attachFromGallery(tester, sent);

    await tester.enterText(find.byType(TextField).first, 'web post');
    await tester.pumpAndSettle();
    await composerAddTag(tester, 'web');
    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    await tester.pumpAndSettle();

    final Iterable<EngineRequest> puts = sent.where(
      (EngineRequest r) => '${r.module}.${r.operation}' == 'media.put',
    );
    expect(puts, hasLength(1));
    expect(puts.single.payload['dataBase64'], base64Encode(_png));
    expect(puts.single.payload.containsKey('filePath'), isFalse);
  });

  testWidgets('composer publishes direct-file mirrors on the attachment', (
    WidgetTester tester,
  ) async {
    ComposeScreen.composeOnWeb = true;
    final List<EngineRequest> sent = <EngineRequest>[];
    await _attachFromGallery(tester, sent);
    await tester.enterText(find.byType(TextField).first, 'mirrored post');
    final mirrorField = find.byWidgetPredicate(
      (widget) =>
          widget is TextField &&
          widget.decoration?.labelText ==
              'Direct-file mirrors for media 1 (optional)',
    );
    await tester.ensureVisible(mirrorField);
    await tester.tap(mirrorField);
    await tester.pump();
    await tester.enterText(
      mirrorField,
      'https://one.example/art.png, https://two.example/art.png',
    );
    await tester.pumpAndSettle();
    await composerAddTag(tester, 'art');
    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    await tester.pumpAndSettle();

    final create = sent.singleWhere((r) => r.operation == 'create');
    final media = (create.payload['media'] as List).single as Map;
    expect(media['fallbackUrls'], [
      'https://one.example/art.png',
      'https://two.example/art.png',
    ]);
  });
}
