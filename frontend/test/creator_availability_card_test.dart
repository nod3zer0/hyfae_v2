import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/creator_availability_card.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('creator card separates presence, support, and retrieval', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const CreatorAvailabilityCard(authorPubkey: 'creator'),
      responses: {
        'sharing.creator.get': {
          'pubkey': 'creator',
          'state': 'recently-present',
          'presenceAt': 1000,
          'lastSuccessAt': 900,
          'eventsSupported': true,
          'mediaSupported': true,
          'devices': <Object?>[],
        },
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('Availability node recently present'), findsOneWidget);
    expect(find.text('Event sync advertised'), findsOneWidget);
    expect(find.text('Media seeding advertised'), findsOneWidget);
    expect(find.textContaining('Last successful retrieval:'), findsOneWidget);
    expect(
      find.text('Recent presence is not a delivery guarantee.'),
      findsOneWidget,
    );
  });

  testWidgets('creator card does not invent online state without evidence', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const CreatorAvailabilityCard(authorPubkey: 'creator'),
      responses: {
        'sharing.creator.get': {
          'pubkey': 'creator',
          'state': 'availability-unknown',
          'eventsSupported': false,
          'mediaSupported': false,
          'devices': <Object?>[],
        },
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('Creator availability unknown'), findsOneWidget);
    expect(find.text('Event sync advertised'), findsNothing);
    expect(find.text('Media seeding advertised'), findsNothing);
  });
}
