import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/events/proximity_alerts_screen.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/events_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

void main() {
  test('event discovery and alert mutations carry proximity payload', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: {
        'calendar.feed': {
          'events': [
            {
              'id': 'event-1',
              'coordinate': '31923:author:meetup',
              'author': 'author',
              'title': 'Nearby meetup',
              'g': 'u2fkb',
              'start': 2000000000,
              'createdAt': 1,
              'attending': 0,
              'tentative': 0,
              'tags': <Object>[],
              'locations': <Object>[],
              'distanceMeters': 1200,
            },
          ],
        },
        'calendar.setProximityAlert': {
          'alert': {
            'id': 'alert-1',
            'name': 'Prague',
            'geohash': 'u2fkb',
            'radiusMeters': 5000,
            'createdAt': 1,
          },
        },
      },
      onSend: requests.add,
    );
    await engine.initialize();
    addTearDown(engine.shutdown);
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    const query = EventFeedQuery(
      placeTag: 'prague',
      nearGeohash: 'u2fkb',
      radiusMeters: 5000,
    );
    final sub = container.listen(eventsProvider(query), (_, __) {});
    addTearDown(sub.close);
    final events = await container.read(eventsProvider(query).notifier).load();
    expect(events.single.distanceMeters, 1200);
    final feed = requests.firstWhere(
      (r) => r.module == 'calendar' && r.operation == 'feed',
    );
    expect(feed.payload['nearGeohash'], 'u2fkb');
    expect(feed.payload['radiusMeters'], 5000);
    expect(feed.payload['placeTag'], 'prague');

    final alert = await EventService.setProximityAlert(
      engine,
      name: 'Prague',
      geohash: 'u2fkb',
      radiusMeters: 5000,
    );
    expect(alert.id, 'alert-1');
    final set = requests.firstWhere(
      (r) => r.module == 'calendar' && r.operation == 'setProximityAlert',
    );
    expect(set.payload['geohash'], 'u2fkb');
    expect(set.payload['radiusMeters'], 5000);
  });

  testWidgets('proximity editor saves the chosen location and radius', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const ProximityAlertEditScreen(
        initialGeohash: 'u2fkb',
        initialRadiusMeters: 5000,
      ),
      responses: {
        'calendar.setProximityAlert': {
          'alert': {
            'id': 'alert-1',
            'name': 'Prague',
            'geohash': 'u2fkb',
            'radiusMeters': 5000,
            'createdAt': 1,
          },
        },
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
    await tester.enterText(find.byType(TextField), 'Prague');
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.eventsCreateProximityAlert),
    );
    await tester.pumpAndSettle();
    final set = requests.singleWhere(
      (r) => r.module == 'calendar' && r.operation == 'setProximityAlert',
    );
    expect(set.payload['name'], 'Prague');
    expect(set.payload['geohash'], 'u2fkb');
    expect(set.payload['radiusMeters'], 5000);
  });
}
