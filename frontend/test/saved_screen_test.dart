import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/events/event_card.dart';
import 'package:frontend/modules/feed/saved_screen.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('Saved renders posts and calendar events from one pin list', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await pumpLocalizedApp(
      tester,
      const SavedScreen(),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{'pubkey': 'self'},
        'profile.get': <String, Object?>{'name': 'Organizer'},
        'post.pinState': <String, Object?>{'saved': true, 'evidence': false},
        'post.savedList': <String, Object?>{
          'notes': <Object?>[
            <String, Object?>{
              'ID': 'post-1',
              'Kind': 1,
              'Content': 'Held post',
              'Timestamp': '2033-05-18T03:33:20Z',
              'Author': <String, Object?>{
                'Node': <String, Object?>{'Pubkey': 'author', 'Name': 'Author'},
              },
              'Tags': <String>[],
            },
            <String, Object?>{
              'ID': 'event-1',
              'Kind': 31923,
              'Content': 'Games and snacks',
              'Timestamp': '2033-05-18T03:33:20Z',
              'Author': <String, Object?>{
                'Node': <String, Object?>{
                  'Pubkey': 'organizer',
                  'Name': 'Organizer',
                },
              },
              'DTag': 'board-night',
              'Tags': <String>['prague'],
              'ExtraTags': <Object?>[
                <String>['d', 'board-night'],
                <String>['title', 'Board game night'],
                <String>['start', '2000000000'],
                <String>['end', '2000007200'],
                <String>['location', 'Community hall'],
                <String>['g', 'u2fkb'],
                <String>['t', 'prague'],
              ],
            },
          ],
        },
      },
    );
    await tester.pumpAndSettle();

    expect(find.byType(PostCard), findsOneWidget);
    expect(find.byType(EventCard), findsOneWidget);
    expect(find.text('Held post'), findsOneWidget);
    expect(find.text('Board game night'), findsOneWidget);
    expect(find.text('Community hall'), findsOneWidget);
  });
}
