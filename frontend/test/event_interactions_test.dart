import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/events/event_details_screen.dart';
import 'package:frontend/modules/feed/widgets/quoted_post_block.dart';
import 'package:frontend/shared/widgets/compass_grid.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _event() => {
  'id': 'event-1',
  'author': 'organizer',
  'd': 'board-night',
  'coordinate': '31923:organizer:board-night',
  'title': 'Board game night',
  'description': 'Bring a favorite game.',
  'locations': ['Community hall'],
  'start': 2000000000,
  'end': 2000007200,
  'tags': ['prague', 'board-games'],
  'createdAt': 1999990000,
  'attending': 2,
  'tentative': 1,
  'numRaters': 2,
  'repostCount': 3,
};

Future<void> _pumpEvent(WidgetTester tester, List<EngineRequest> requests) {
  return pumpLocalizedApp(
    tester,
    const EventDetailsScreen(eventId: 'event-1'),
    responses: {
      'identity.whoami': {'pubkey': 'self'},
      'calendar.get': {'event': _event()},
      'calendar.attendees': {'attendees': <Object>[]},
      'comment.list': {'comments': <Object>[]},
      'rating.disputesFor': {'disputes': <Object>[]},
      'rating.get': {'rated': false},
      'rating.rate': {'updatedTrust': <String, Object?>{}},
      'post.create': {'published': true},
      'post.repost': {'published': true},
    },
    onSend: requests.add,
  );
}

Future<void> _placeQuoteCompass(WidgetTester tester) async {
  final center = tester.getCenter(find.byType(CompassGrid));
  await tester.tapAt(center + const Offset(30, -30));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('event quote creates a post and rates the event', (tester) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await _pumpEvent(tester, requests);
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.repeat));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).last, 'I will bring a game');
    await _placeQuoteCompass(tester);
    await tester.tap(find.text('Quote'));
    await tester.pumpAndSettle();

    final create = requests.singleWhere(
      (r) => r.module == 'post' && r.operation == 'create',
    );
    expect(create.payload, {
      'content': 'I will bring a game',
      'quoteId': 'event-1',
      'tags': ['prague', 'board-games'],
    });
    final rated = requests.singleWhere(
      (r) => r.module == 'rating' && r.operation == 'rate',
    );
    expect(rated.payload['postId'], 'event-1');
  });

  testWidgets('event boost uses post repost and rates the event', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await _pumpEvent(tester, requests);
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.repeat));
    await tester.pumpAndSettle();
    await _placeQuoteCompass(tester);
    await tester.tap(find.text('Boost'));
    await tester.pumpAndSettle();

    final boost = requests.singleWhere(
      (r) => r.module == 'post' && r.operation == 'repost',
    );
    expect(boost.payload['postId'], 'event-1');
    final rated = requests.singleWhere(
      (r) => r.module == 'rating' && r.operation == 'rate',
    );
    expect(rated.payload['postId'], 'event-1');
  });

  testWidgets('event compass submits a rating for the event', (tester) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await _pumpEvent(tester, requests);
    await tester.pumpAndSettle();
    expect(find.text('Rate (2 raters)'), findsOneWidget);
    expect(find.text('3'), findsOneWidget);
    await tester.tap(find.text('Rate (2 raters)'));
    await tester.pumpAndSettle();
    await tester.drag(find.byType(CompassGrid), const Offset(40, 0));
    await tester.pumpAndSettle();

    final rated = requests.singleWhere(
      (r) => r.module == 'rating' && r.operation == 'rate',
    );
    expect(rated.payload['postId'], 'event-1');
    expect(rated.payload['quality'], isA<num>());
    expect(rated.payload['agreement'], isA<num>());
  });

  testWidgets('calendar q address renders an event preview without post get', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: QuotedPostBlock(quoteId: '31923:organizer:board-night'),
      ),
      responses: {
        'calendar.get': {'event': _event()},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    expect(find.text('Board game night'), findsOneWidget);
    expect(
      requests.where((r) => r.module == 'post' && r.operation == 'get'),
      isEmpty,
    );
    expect(
      requests.singleWhere((r) => r.module == 'calendar').payload['askNetwork'],
      isTrue,
    );
  });

  testWidgets('quoted calendar preview retries when its event arrives', (
    tester,
  ) async {
    final failures = <String, Map<String, Object?>>{
      'calendar.get': {'message': 'calendar: event not found'},
    };
    final engine = await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: QuotedPostBlock(quoteId: '31923:organizer:board-night'),
      ),
      responses: {
        'calendar.get': {'event': _event()},
      },
      failures: failures,
    );
    await tester.pumpAndSettle();
    expect(find.text('Board game night'), findsNothing);

    failures.remove('calendar.get');
    engine.emit(
      const EngineEvent(
        type: 'notification',
        module: 'calendar',
        operation: 'event.ingested',
        payload: {
          'type': 'event.ingested',
          'payload': {
            'eventId': 'event-1',
            'coordinate': '31923:organizer:board-night',
          },
        },
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Board game night'), findsOneWidget);
  });
}
