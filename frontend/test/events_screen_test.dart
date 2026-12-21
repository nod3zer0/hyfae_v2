import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:frontend/modules/events/event_create_screen.dart';
import 'package:frontend/modules/events/location_provider.dart';
import 'package:frontend/shared/widgets/tag_selection_field.dart';
import 'package:latlong2/latlong.dart';
import 'package:frontend/modules/events/events_screen.dart';
import 'package:frontend/modules/notifications/notification_center_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _event({
  String id = 'event-1',
  String title = 'Board game night',
  String author = 'organizer',
  int? start,
  int attending = 2,
  int tentative = 1,
  String? ownStatus,
}) => {
  'id': id,
  'author': author,
  'd': 'board-night',
  'coordinate': '31923:$author:board-night',
  'title': title,
  'summary': 'Games for everyone',
  'description': 'Bring a favorite game or just yourself.',
  'locations': ['Community hall'],
  'start': start ?? 2000000000,
  'end': (start ?? 2000000000) + 7200,
  'tags': ['prague', 'board-games'],
  'createdAt': 1999990000,
  'attending': attending,
  'tentative': tentative,
  if (ownStatus != null) 'ownStatus': ownStatus,
};

void main() {
  testWidgets('events render popularity join and place filtering', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const EventsScreen(),
      responses: {
        'calendar.feed': {
          'events': [_event()],
        },
        'calendar.rsvp': {'event': _event(attending: 3, ownStatus: 'accepted')},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    expect(find.text('Board game night'), findsOneWidget);
    expect(find.text('2 attending · 1 tentative'), findsOneWidget);
    expect(
      requests
          .firstWhere((r) => r.module == 'calendar' && r.operation == 'feed')
          .payload['askNetwork'],
      isTrue,
    );

    await tester.tap(find.text('Join'));
    await tester.pumpAndSettle();
    final join = requests.firstWhere((r) => r.operation == 'rsvp');
    expect(join.module, 'calendar');
    expect(join.payload, {'eventId': 'event-1', 'status': 'accepted'});

    await tester.enterText(
      find.widgetWithText(TextField, 'City or area, e.g. Prague'),
      'Brno',
    );
    await tester.tap(find.byIcon(Icons.arrow_forward));
    await tester.pumpAndSettle();
    final place = requests.lastWhere((r) => r.operation == 'feed');
    expect(place.module, 'calendar');
    expect(place.payload['placeTag'], 'Brno');
  });

  testWidgets('calendar month shows own event with shared author actions', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final now = DateTime.now();
    final own = _event(
      author: 'self',
      start: now.millisecondsSinceEpoch ~/ 1000,
      ownStatus: 'accepted',
    );
    await pumpLocalizedApp(
      tester,
      const EventsScreen(),
      responses: {
        'identity.whoami': {'pubkey': 'self', 'npub': 'npub1self'},
        'calendar.feed': {
          'events': [own],
        },
        'calendar.agenda': {
          'events': [own],
        },
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('Edit event'), findsOneWidget);
    expect(find.text('Delete event'), findsOneWidget);

    await tester.tap(find.text('Calendar'));
    await tester.pumpAndSettle();

    expect(find.byType(GridView), findsOneWidget);
    expect(find.text('Board game night'), findsOneWidget);
    expect(find.text('Edit event'), findsOneWidget);
    expect(find.text('Delete event'), findsOneWidget);

    await tester.tap(find.byTooltip('Next month'));
    await tester.pumpAndSettle();
    expect(find.text('Board game night'), findsNothing);
    await tester.tap(find.text('Today'));
    await tester.pumpAndSettle();
    expect(find.text('Board game night'), findsOneWidget);
  });

  testWidgets('event form publishes title place topics and times', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const EventCreateScreen(),
      responses: {
        'calendar.create': {'event': _event()},
      },
      onSend: requests.add,
      overrides: [
        currentLocationProvider.overrideWithValue(
          () async => const LatLng(50.0755, 14.4378),
        ),
      ],
    );
    await tester.tap(find.text('Use current location'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Geohash:'), findsOneWidget);

    await tester.tap(find.text('Add tags'));
    await tester.pump();
    await tester.enterText(
      find.descendant(
        of: find.byType(TagSelectionField),
        matching: find.byType(TextField),
      ),
      'music',
    );
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    await tester.enterText(
      find.descendant(
        of: find.byType(TagSelectionField),
        matching: find.byType(TextField),
      ),
      'local bands',
    );
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    expect(find.text('#music'), findsOneWidget);
    expect(find.text('#local bands'), findsOneWidget);

    await tester.enterText(
      find.widgetWithText(TextField, 'Title'),
      'Band night',
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'Description'),
      'Three local bands',
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'Venue or meeting link'),
      'Music club',
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'City or area tag'),
      'Prague',
    );
    await tester.tap(find.text('Publish event'));
    await tester.pumpAndSettle();
    final create = requests.singleWhere((r) => r.operation == 'create');
    expect(create.module, 'calendar');
    expect(create.payload['title'], 'Band night');
    expect(create.payload['description'], 'Three local bands');
    expect(create.payload['location'], 'Music club');
    expect(create.payload['placeTag'], 'Prague');
    expect(create.payload['tags'], ['music', 'local bands']);
    expect(create.payload['g'], isA<String>());
    expect((create.payload['g'] as String).length, 5);
    expect(create.payload['start'], isA<int>());
    expect(create.payload['end'], isA<int>());
  });

  testWidgets('map selection publishes a confirmed geohash', (tester) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const EventCreateScreen(),
      responses: {
        'calendar.create': {'event': _event()},
      },
      onSend: requests.add,
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'Title'),
      'Map meetup',
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'City or area tag'),
      'Prague',
    );
    await tester.tap(find.text('Choose on map'));
    await tester.pumpAndSettle();
    expect(find.text('© OpenStreetMap contributors'), findsOneWidget);
    expect(find.textContaining('Geohash:'), findsOneWidget);
    await tester.tap(find.byType(FlutterMap));
    await tester.pump();
    await tester.tap(find.text('Use this location'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Geohash:'), findsOneWidget);
    await tester.tap(find.text('Publish event'));
    await tester.pumpAndSettle();
    final create = requests.singleWhere((r) => r.operation == 'create');
    expect(create.payload['g'], isA<String>());
    expect((create.payload['g'] as String).length, 5);
  });

  testWidgets('organizer RSVP notification opens event details', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: {
        'comment.activeThreads': {'threads': []},
        'notification.list': {
          'items': [
            {
              'id': 'rsvp-notification',
              'module': 'calendar',
              'type': 'calendar.rsvp',
              'payload': {
                'eventId': 'event-1',
                'title': 'Board game night',
                'by': 'bob',
                'status': 'accepted',
              },
              'createdAt': 1,
              'read': false,
            },
          ],
          'unreadCount': 1,
        },
        'calendar.get': {'event': _event(ownStatus: 'accepted')},
        'comment.list': {'comments': []},
        'rating.disputesFor': {'disputes': []},
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('Someone joined your event'), findsOneWidget);
    await tester.tap(find.text('Someone joined your event'));
    await tester.pumpAndSettle();
    expect(find.text('Thread'), findsOneWidget);
    expect(find.text('Board game night'), findsOneWidget);
    expect(find.text('Joined'), findsOneWidget);
  });
}
