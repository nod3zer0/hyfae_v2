import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/settings/sharing_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';
import 'sharing_test_fixtures.dart';

void main() {
  testWidgets(
    'sharing console renders live tabs, saves policy, and simulates',
    (tester) async {
      final requests = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const SharingScreen(),
        responses: sharingResponses(),
        onSend: requests.add,
        appTheme: true,
      );
      await tester.pumpAndSettle();

      expect(find.text('Serving'), findsOneWidget);
      await tester.drag(find.byType(ListView).first, const Offset(0, -400));
      await tester.pumpAndSettle();
      expect(find.text('Archive coverage'), findsOneWidget);
      expect(find.textContaining('12 verified events held'), findsOneWidget);
      expect(
        find.textContaining('5 / 7 referenced objects verified'),
        findsOneWidget,
      );

      await tester.tap(find.widgetWithText(Tab, 'Rules'));
      await tester.pumpAndSettle();
      expect(find.text('Personal archive + family devices'), findsOneWidget);
      await tester.drag(find.byType(ListView).first, const Offset(0, -350));
      await tester.pumpAndSettle();
      expect(find.text('default-welcome'), findsOneWidget);

      await tester.tap(find.text('Save policy'));
      await tester.pumpAndSettle();
      expect(find.text('Sharing policy saved.'), findsOneWidget);
      await tester.pump(const Duration(seconds: 5));
      await tester.pumpAndSettle();
      expect(
        requests.any(
          (request) =>
              request.module == 'sharing' && request.operation == 'policy.set',
        ),
        isTrue,
      );

      await tester.tap(find.text('Policy simulator'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextField, 'Requester pubkey'),
        sharingPeer,
      );
      await tester.tap(find.text('Simulate'));
      await tester.pumpAndSettle();
      expect(find.textContaining('resource event matched all'), findsOneWidget);
      expect(find.textContaining('32 items'), findsOneWidget);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();

      await tester.tap(find.widgetWithText(Tab, 'Content'));
      await tester.pumpAndSettle();
      await tester.drag(find.byType(ListView).first, const Offset(0, -250));
      await tester.pumpAndSettle();
      expect(find.textContaining('seeding'), findsWidgets);
      expect(find.textContaining('served 2.0 KiB'), findsWidgets);

      await tester.tap(find.widgetWithText(Tab, 'Activity'));
      await tester.pumpAndSettle();
      expect(find.text('rule: default-welcome'), findsOneWidget);
      expect(find.textContaining('Serving others'), findsWidgets);

      await tester.tap(find.widgetWithText(Tab, 'Devices'));
      await tester.pumpAndSettle();
      expect(find.text('home-server'), findsOneWidget);
      expect(find.textContaining('Roster version: 3'), findsWidgets);
      expect(find.textContaining('wantlist-v1, webrtc-media'), findsOneWidget);
    },
  );
}
