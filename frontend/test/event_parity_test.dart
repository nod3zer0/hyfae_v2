import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/events/event_card.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/shared/models/local_event.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _event() => <String, Object?>{
  'id': 'event-1',
  'author': 'organizer',
  'd': 'board-night',
  'coordinate': '31923:organizer:board-night',
  'title': 'Board game night',
  'description': 'Bring a favorite game.',
  'locations': <String>['Community hall'],
  'g': 'u2fkb',
  'start': 2000000000,
  'end': 2000007200,
  'tags': <String>['prague', 'board-games'],
  'placeTag': 'prague',
  'createdAt': 1999990000,
  'attending': 2,
  'tentative': 1,
};

void main() {
  testWidgets('event card reuses author save report tag and map actions', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    final event = LocalEvent.fromJson(_event());
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(children: <Widget>[EventCard(event: event)]),
      ),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{'pubkey': 'self'},
        'profile.get': <String, Object?>{'name': 'Organizer'},
        'post.pinState': <String, Object?>{'saved': false, 'evidence': false},
        'post.pinNote': <String, Object?>{},
        'post.fetchById': <String, Object?>{'found': true},
        'post.savedList': <String, Object?>{'notes': <Object?>[]},
        'moderation.tagPost': <String, Object?>{},
        'moderation.flag': <String, Object?>{},
        'calendar.feed': <String, Object?>{
          'events': <Object?>[_event()],
        },
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    await tester.tap(find.text('Save post'));
    await tester.pumpAndSettle();
    final pin = requests.singleWhere(
      (request) => request.module == 'post' && request.operation == 'pinNote',
    );
    expect(pin.payload, <String, Object?>{
      'noteId': 'event-1',
      'scope': 'save',
    });

    await tester.tap(find.text('Suggest tag'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).last, 'local');
    await tester.pump();
    await tester.tap(find.text('Suggest tag').last);
    await tester.pumpAndSettle();
    final tag = requests.singleWhere(
      (request) =>
          request.module == 'moderation' && request.operation == 'tagPost',
    );
    expect(tag.payload, <String, Object?>{'postId': 'event-1', 'tag': 'local'});

    await tester.tap(find.text('Report'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Spam'));
    await tester.pump();
    await tester.ensureVisible(find.text('Submit report'));
    await tester.tap(find.text('Submit report'));
    await tester.pumpAndSettle();
    final report = requests.singleWhere(
      (request) =>
          request.module == 'moderation' && request.operation == 'flag',
    );
    expect(report.payload['postId'], 'event-1');
    expect(report.payload['value'], 'spam');

    await tester.tap(find.text('Community hall'));
    await tester.pumpAndSettle();
    expect(find.byType(FlutterMap), findsOneWidget);
    await tester.pageBack();
    await tester.pumpAndSettle();

    await tester.tap(find.text('Organizer'));
    await tester.pumpAndSettle();
    expect(find.byType(ProfileScreen), findsOneWidget);
  });
}
