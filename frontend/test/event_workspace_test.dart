import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/events/events_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _event({bool ownStatus = false}) => {
  'id': 'event-1',
  'author': ownStatus ? 'self' : 'other',
  'd': 'board-night',
  'coordinate': '31923:self:board-night',
  'title': 'Board game night',
  'description': 'Games',
  'locations': ['Hall'],
  'g': 'u2fkb',
  'start': 2000000000,
  'end': 2000007200,
  'tags': ['prague', 'board-games'],
  'placeTag': 'prague',
  'createdAt': 1,
  'attending': 4,
  'tentative': 0,
  if (ownStatus) 'ownStatus': 'accepted',
};

void main() {
  testWidgets('agenda edits own event map opens details and discussion posts', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    final own = _event(ownStatus: true);
    await pumpLocalizedApp(
      tester,
      const EventsScreen(),
      responses: {
        'identity.whoami': {'pubkey': 'self', 'npub': 'npub1self'},
        'calendar.agenda': {
          'events': [own, _event(ownStatus: true)],
        },
        'calendar.feed': {
          'events': [own],
        },
        'calendar.create': {'event': own},
        'calendar.get': {'event': own},
        'comment.list': {'comments': []},
        'rating.disputesFor': {'disputes': []},
        'calendar.attendees': {
          'attendees': [
            {'pubkey': 'alice', 'status': 'accepted', 'createdAt': 1},
            {'pubkey': 'carol', 'status': 'tentative', 'createdAt': 2},
          ],
        },
        'profile.get': {'name': 'Alice'},
        'calendar.delete': {'deleted': true},
      },
      onSend: requests.add,
    );
    expect(find.text('Create event'), findsOneWidget);
    await tester.tap(find.text('Agenda'));
    await tester.pumpAndSettle();
    expect(find.text('Organizing'), findsWidgets);
    expect(find.text('Joined'), findsWidgets);
    await tester.tap(find.text('Edit event').first);
    await tester.pumpAndSettle();
    expect(find.text('Edit event'), findsWidgets);
    await tester.tap(find.text('Save event'));
    await tester.pumpAndSettle();
    final edit = requests.singleWhere((r) => r.operation == 'create');
    expect(edit.payload['d'], 'board-night');

    await tester.tap(find.text('Map'));
    await tester.pumpAndSettle();
    expect(find.text('© OpenStreetMap contributors'), findsOneWidget);
    await tester.tap(find.byIcon(Icons.event));
    await tester.pumpAndSettle();
    expect(find.text('Thread'), findsOneWidget);
    expect(find.text('Board game night'), findsWidgets);

    await tester.enterText(
      find.widgetWithText(TextField, 'Post your reply'),
      'I can bring a game',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Reply'));
    await tester.pumpAndSettle();
    final comment = requests.singleWhere(
      (r) => r.operation == 'create' && r.module == 'comment',
    );
    expect(comment.payload['rootId'], 'event-1');
    expect(comment.payload['content'], 'I can bring a game');

    expect(find.text('Attendees'), findsOneWidget);
    expect(find.text('Alice'), findsWidgets);
    expect(find.text('Edit event'), findsOneWidget);
    await tester.tap(find.text('Delete event'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Delete event'));
    await tester.pumpAndSettle();
    final delete = requests.singleWhere(
      (r) => r.module == 'calendar' && r.operation == 'delete',
    );
    expect(delete.payload['eventId'], 'event-1');
  });

  testWidgets('deleting from discover removes the card without re-login', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final own = _event(ownStatus: true);
    final responses = <String, Map<String, Object?>>{
      'identity.whoami': {'pubkey': 'self', 'npub': 'npub1self'},
      'calendar.feed': {
        'events': [own],
      },
      'calendar.agenda': {
        'events': [own],
      },
      'calendar.delete': {'deleted': true},
    };
    await pumpLocalizedApp(
      tester,
      const EventsScreen(),
      responses: responses,
      onSend: (request) {
        if (request.module == 'calendar' && request.operation == 'delete') {
          responses['calendar.feed'] = {'events': <Object?>[]};
          responses['calendar.agenda'] = {'events': <Object?>[]};
        }
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('Board game night'), findsOneWidget);

    await tester.tap(find.text('Delete event'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Delete event'));
    await tester.pumpAndSettle();

    expect(find.text('Board game night'), findsNothing);
    expect(find.text('No upcoming events held here yet.'), findsOneWidget);
  });
}
