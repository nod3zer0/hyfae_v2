import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/events/event_card.dart';
import 'package:frontend/modules/events/event_create_screen.dart';
import 'package:frontend/shared/models/local_event.dart';
import 'package:frontend/shared/providers/media_provider.dart';
import 'package:frontend/shared/widgets/image_attachments.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'image_attachment_test_utils.dart';
import 'localized_app_harness.dart';

Map<String, Object?> _event({bool withMedia = false}) => {
  'id': 'event-1',
  'author': 'organizer',
  'd': 'board-night',
  'coordinate': '31923:organizer:board-night',
  'title': 'Board game night',
  'description': 'Games',
  'start': 2000000000,
  'tags': ['prague'],
  'createdAt': 1,
  'attending': 0,
  'tentative': 0,
  if (withMedia)
    'media': [
      {'cid': 'bafy-event', 'sha256': 'aa11', 'mimeType': 'image/png'},
    ],
};

void main() {
  testWidgets('event form uploads picked image bytes and publishes media', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final controller = ImageAttachmentsController(
      picker: FakeImagePicker([testPickedPng()]),
      bytesMode: true,
    );
    addTearDown(controller.dispose);
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      EventCreateScreen(imageController: controller),
      responses: {
        'media.put': {'cid': 'bafy-event', 'sha256': 'aa11'},
        'calendar.create': {'event': _event(withMedia: true)},
      },
      onSend: requests.add,
    );
    await tester.tap(find.text('Gallery'));
    await tester.pumpAndSettle();
    expect(
      find.byWidgetPredicate(
        (widget) => widget is Image && widget.image is MemoryImage,
      ),
      findsOneWidget,
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'Title'),
      'Poster night',
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'City or area tag'),
      'Prague',
    );
    await tester.tap(find.text('Publish event'));
    await tester.pumpAndSettle();

    final put = requests.singleWhere(
      (r) => r.module == 'media' && r.operation == 'put',
    );
    expect(put.payload['dataBase64'], base64Encode(testPngBytes));
    expect(put.payload.containsKey('filePath'), isFalse);
    final create = requests.singleWhere(
      (r) => r.module == 'calendar' && r.operation == 'create',
    );
    expect(create.payload['media'], [
      {'cid': 'bafy-event', 'sha256': 'aa11', 'mimeType': 'image/png'},
    ]);
  });

  testWidgets('event card resolves and renders its attached image', (
    tester,
  ) async {
    final previousReader = MediaPlane.readMedia;
    MediaPlane.readMedia = (_) async => testPngBytes;
    addTearDown(() => MediaPlane.readMedia = previousReader);
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: EventCard(event: LocalEvent.fromJson(_event(withMedia: true))),
      ),
      responses: {
        'media.get': {'path': '/engine/event-image'},
      },
    );
    await tester.pumpAndSettle();
    expect(
      find.byWidgetPredicate(
        (widget) => widget is Image && widget.image is MemoryImage,
      ),
      findsOneWidget,
    );
  });
}
