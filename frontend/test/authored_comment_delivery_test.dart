import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/post_screen.dart';
import 'package:frontend/shared/widgets/compass_grid.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _rootNote() => <String, Object?>{
  'ID': 'root',
  'Content': 'Root post',
  'Kind': 1,
  'Timestamp': '2026-01-01T00:00:00Z',
  'Tags': <Object>[],
  'Author': <String, Object?>{
    'Node': <String, Object?>{'Pubkey': 'author', 'Name': 'Author'},
  },
};

Map<String, Object?> _commentNote() => <String, Object?>{
  'ID': 'signed-comment',
  'Content': 'Visible immediately',
  'Kind': 1111,
  'Timestamp': '2026-12-23T12:00:00Z',
  'Tags': <Object>[],
  'ReplyTo': <String, Object?>{'ID': 'root', 'Root': 'root'},
  'Author': <String, Object?>{
    'Node': <String, Object?>{'Pubkey': 'self'},
  },
};

void main() {
  testWidgets('a reply renders immediately and retries its saved signed note', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const PostScreen(postId: 'root'),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{'pubkey': 'self'},
        'post.get': <String, Object?>{'note': _rootNote()},
        'post.tombstone': <String, Object?>{'found': false},
        'comment.list': <String, Object?>{'comments': <Object>[]},
        'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
        'comment.create': <String, Object?>{
          'comment': _commentNote(),
          'published': false,
        },
        'post.republish': <String, Object?>{'published': true},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    await tester.enterText(find.byType(TextField).first, 'Visible immediately');
    await tester.pumpAndSettle();
    final center = tester.getCenter(find.byType(CompassGrid));
    await tester.tapAt(center + const Offset(30, -30));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Reply'));
    await tester.pump();

    expect(find.text('Visible immediately'), findsWidgets);
    expect(find.text('Not sent · Retry'), findsWidgets);
    await tester.pumpAndSettle();
    expect(find.text('Visible immediately'), findsWidgets);

    await tester.tap(find.text('Not sent · Retry').first);
    await tester.pumpAndSettle();
    expect(find.text('Sent'), findsWidgets);
    final republish = requests.singleWhere(
      (request) => request.operation == 'republish',
    );
    expect(republish.payload['noteId'], 'signed-comment');
    expect(
      requests.where((request) => request.operation == 'create'),
      hasLength(1),
    );
  });
}
