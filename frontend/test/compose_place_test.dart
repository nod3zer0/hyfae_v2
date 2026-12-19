import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('map place selection creates a place tag and geohash post', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const ComposeScreen(),
      responses: {
        'post.create': {
          'note': {'ID': 'place-post'},
        },
      },
      onSend: requests.add,
    );
    await tester.ensureVisible(find.text('Add place'));
    await tester.tap(find.text('Add place'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Choose on map'));
    await tester.pumpAndSettle();
    expect(find.text('© OpenStreetMap contributors'), findsOneWidget);
    await tester.tap(find.text('Use this location'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.widgetWithText(TextField, 'City, region, or place'),
      'New York',
    );
    await tester.tap(find.text('Use this location'));
    await tester.pumpAndSettle();
    expect(find.text('#new-york'), findsOneWidget);
    expect(find.textContaining('Geohash:'), findsOneWidget);

    await tester.enterText(find.byType(TextField).first, 'Meet me in New York');
    await tester.pump();
    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    await tester.pump(const Duration(seconds: 1));
    final create = requests.singleWhere((r) => r.operation == 'create');
    expect(create.module, 'post');
    expect(create.payload['g'], isA<String>());
    expect(create.payload['tags'], ['new-york']);
  });
}
