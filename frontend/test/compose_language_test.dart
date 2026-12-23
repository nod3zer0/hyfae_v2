import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

AppLocalizations l10n(WidgetTester tester) =>
    AppLocalizations.of(tester.element(find.byType(Scaffold).first));

/// The composer's language chip (i18n ticket 03): defaults to the UI
/// language, cycles through the shipped languages plus the explicit
/// unspecified state, and the chosen value rides the create request.
void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues({});
  });

  Future<void> pumpComposer(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await pumpLocalizedApp(tester, const ComposeScreen());
    await tester.pumpAndSettle();
  }

  testWidgets('chip is visible in the composer footer', (tester) async {
    await pumpComposer(tester);
    expect(find.byIcon(Icons.translate), findsOneWidget);
  });

  testWidgets('tapping cycles cs -> en -> unspecified -> cs', (tester) async {
    await pumpComposer(tester);

    // Default follows the UI language: the harness's
    // effectiveLocaleProvider resolves to English under `flutter
    // test`, so the chip starts at EN.
    expect(find.text('EN'), findsOneWidget);

    await tester.tap(find.byIcon(Icons.translate));
    await tester.pumpAndSettle();
    expect(find.text(l10n(tester).composerLanguageUnspecified), findsOneWidget);

    await tester.tap(find.byIcon(Icons.translate));
    await tester.pumpAndSettle();
    expect(find.text('CS'), findsOneWidget);

    await tester.tap(find.byIcon(Icons.translate));
    await tester.pumpAndSettle();
    expect(find.text('EN'), findsOneWidget);
  });

  testWidgets('the choice persists across composer opens', (tester) async {
    await pumpComposer(tester);

    // EN -> unspecified -> CS (the cycle the previous test pinned).
    await tester.tap(find.byIcon(Icons.translate));
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.translate));
    await tester.pumpAndSettle();
    expect(find.text('CS'), findsOneWidget);

    // Re-open: the remembered choice is the next default.
    await pumpComposer(tester);
    expect(find.text('CS'), findsOneWidget);
  });
}
