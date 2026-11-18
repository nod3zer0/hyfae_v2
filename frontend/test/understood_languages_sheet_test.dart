// i18n ticket 07, seam 4: the understood-languages section of the
// filter sheet — chip add/remove round-trips the provider, junk is
// rejected with the visible message, and a valid code after a
// rejected one clears it.
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/twitter/understood_languages_provider.dart';
import 'package:frontend/modules/twitter/widgets/feed_filter_sheet.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';

void main() {
  // The same shape feed_filter_apply_test pumps: a container the test
  // owns, so the provider state is assertable directly.
  Future<ProviderContainer> pumpSheet(WidgetTester tester) async {
    final ProviderContainer container = ProviderContainer();
    await tester.pumpWidget(
      UncontrolledProviderScope(
        container: container,
        child: Consumer(
          builder: (BuildContext context, WidgetRef ref, _) => MaterialApp(
            locale: ref.watch(effectiveLocaleProvider),
            supportedLocales: AppLocalizations.supportedLocales,
            localizationsDelegates: const <LocalizationsDelegate<dynamic>>[
              AppLocalizations.delegate,
              ...GlobalMaterialLocalizations.delegates,
            ],
            home: const Scaffold(body: FeedFilterSheet()),
          ),
        ),
      ),
    );
    return container;
  }

  Future<void> submitCode(WidgetTester tester, String code) async {
    // The languages section sits below the dials in the scrollable
    // sheet, so ensure the add button is on screen before tapping (an
    // off-screen tap is a silent no-op).
    // The language field is the sheet's FIRST TextField: the
    // languages section sits above the presets row.
    await tester.enterText(find.byType(TextField).first, code);
    await tester.ensureVisible(find.text('add'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('add'));
    await tester.pumpAndSettle();
  }

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  testWidgets('the sheet adds and removes languages through the provider', (
    tester,
  ) async {
    final ProviderContainer container = await pumpSheet(tester);
    addTearDown(container.dispose);

    await submitCode(tester, 'cs');
    expect(container.read(understoodLanguagesProvider), <String>['cs']);
    expect(find.widgetWithText(InputChip, 'cs'), findsOneWidget);

    // Removing the chip empties the list. The chip renders above the
    // add row, so it may sit above the current scroll position.
    await tester.ensureVisible(find.byType(InputChip));
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.clear));
    await tester.pumpAndSettle();
    expect(container.read(understoodLanguagesProvider), isEmpty);
    expect(find.byType(InputChip), findsNothing);
  });

  testWidgets('a junk code is rejected with the visible message', (
    tester,
  ) async {
    final ProviderContainer container = await pumpSheet(tester);
    addTearDown(container.dispose);

    await submitCode(tester, 'not a lang!');
    expect(find.text('Not a valid language code'), findsOneWidget);
    expect(container.read(understoodLanguagesProvider), isEmpty);
  });

  testWidgets('a valid code after a rejected one clears the message', (
    tester,
  ) async {
    final ProviderContainer container = await pumpSheet(tester);
    addTearDown(container.dispose);

    await submitCode(tester, 'junk!');
    expect(find.text('Not a valid language code'), findsOneWidget);

    await submitCode(tester, 'en');
    expect(find.text('Not a valid language code'), findsNothing);
    expect(container.read(understoodLanguagesProvider), <String>['en']);
  });
}
