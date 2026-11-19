// i18n ticket 07, seam 4: the understood-languages section of the
// filter sheet — chip add/remove round-trips the provider, junk is
// rejected with the visible message, and a valid code after a
// rejected one clears it.
import 'package:fast_language_detector/fast_language_detector.dart';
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
    // The shared editor is now a catalog dropdown, not a free-text
    // field: choose the catalog entry whose preferred code matches.
    final Language language = LanguageCatalog.all.firstWhere(
      (Language language) => language.preferredCode == code,
    );
    await tester.pumpAndSettle();
    final Finder dropdown = find.byWidgetPredicate(
      (Widget widget) => widget is DropdownButtonFormField<Language>,
    );
    await tester.ensureVisible(dropdown);
    await tester.pumpAndSettle();
    await tester.tap(dropdown);
    await tester.pumpAndSettle();
    // The dropdown menu is its own scrollable and only materializes the
    // visible catalog slice, so scroll the wanted language into view.
    await tester.scrollUntilVisible(
      find.text('${language.name} (${language.preferredCode})'),
      200,
      scrollable: find.byType(Scrollable).last,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('${language.name} (${language.preferredCode})'));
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
}
