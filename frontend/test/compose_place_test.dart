import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/compose_screen.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('add place creates a normalized ordinary topic tag', (
    tester,
  ) async {
    await pumpLocalizedApp(tester, const ComposeScreen());
    await tester.ensureVisible(find.text('Add place'));
    await tester.tap(find.text('Add place'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.widgetWithText(TextField, 'City, region, or place'),
      'New York',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Add place'));
    await tester.pumpAndSettle();
    expect(find.text('#new-york'), findsOneWidget);
  });
}
