import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/post_screen.dart';
import 'package:frontend/shared/widgets/compass_grid.dart';
import 'package:frontend/shared/widgets/image_attachments.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'image_attachment_test_utils.dart';
import 'localized_app_harness.dart';

Map<String, Object?> _rootNote() => {
  'ID': 'root',
  'Content': 'Show us your setup.',
  'Kind': 1,
  'Timestamp': '2026-01-01T00:00:00Z',
  'Tags': <Object>[],
  'Author': {
    'Node': {'Pubkey': 'author', 'Name': 'Author'},
  },
};

void main() {
  testWidgets('image-only reply uploads bytes and creates a media comment', (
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
      PostScreen(postId: 'root', imageController: controller),
      responses: {
        'identity.whoami': {'pubkey': 'self'},
        'post.get': {'note': _rootNote()},
        'post.tombstone': {'found': false},
        'comment.list': {'comments': <Object>[]},
        'rating.disputesFor': {'disputes': <Object>[]},
        'media.put': {'cid': 'bafy-comment', 'sha256': 'bb22'},
        'comment.create': {'published': true},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Gallery'));
    await tester.pumpAndSettle();
    expect(find.byType(CompassGrid), findsOneWidget);
    final center = tester.getCenter(find.byType(CompassGrid));
    await tester.tapAt(center + const Offset(30, -30));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Reply'));
    await tester.pumpAndSettle();

    final put = requests.singleWhere(
      (r) => r.module == 'media' && r.operation == 'put',
    );
    expect(put.payload['dataBase64'], base64Encode(testPngBytes));
    final create = requests.singleWhere(
      (r) => r.module == 'comment' && r.operation == 'create',
    );
    expect(create.payload['rootId'], 'root');
    expect(create.payload['content'], '');
    expect(create.payload['media'], [
      {'cid': 'bafy-comment', 'sha256': 'bb22', 'mimeType': 'image/png'},
    ]);
  });
}
