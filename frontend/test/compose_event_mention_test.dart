import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('composer publishes a selected calendar event reference', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const ComposeScreen(),
      responses: {
        'calendar.feed': {
          'events': [
            {
              'id': 'event-1',
              'author': 'organizer',
              'd': 'board-night',
              'coordinate': '31923:organizer:board-night',
              'title': 'Board game night',
              'description': 'Games',
              'locations': ['Hall'],
              'start': 2000000000,
              'end': 2000007200,
              'tags': ['prague'],
              'placeTag': 'prague',
              'createdAt': 1,
              'attending': 4,
              'tentative': 0,
            },
          ],
        },
        'post.create': {
          'note': {'ID': 'mention-post'},
        },
      },
      onSend: requests.add,
    );
    await tester.ensureVisible(find.text('Mention event'));
    await tester.tap(find.text('Mention event'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Board game night'));
    await tester.pumpAndSettle();
    expect(find.text('Board game night'), findsOneWidget);
    await tester.enterText(find.byType(TextField).first, 'Who is joining me?');
    await composerAddTag(tester, 'prague');
    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    await tester.pump(const Duration(seconds: 1));
    final create = requests.singleWhere((r) => r.operation == 'create');
    expect(create.module, 'post');
    expect(create.payload['eventId'], 'event-1');
  });
}
