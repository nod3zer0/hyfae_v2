// i18n ticket 09: the understood-languages entry point in settings —
// the discoverable home ticket 07's buried filter sheet section never
// had. The tile opens the shared LanguagePickerSection (the same
// widget the feed filter sheet hosts), chips round-trip the provider,
// and the tile's subtitle answers the current selection.
import 'package:fast_language_detector/fast_language_detector.dart';
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/settings/settings_screen.dart';
import 'package:frontend/modules/twitter/widgets/language_picker_section.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  // The settings-screen harness shape (settings_screen_locale_test):
  // MockHyfaeEngine with canned per-op replies under
  // engineProvider.overrideWithValue — SettingsScreen reads
  // moderation.effects on open.
  final Map<String, Map<String, Object?>> engineResponses =
      <String, Map<String, Object?>>{
        'moderation.getEffects': <String, Object?>{'enabled': true},
        'identity.whoami': <String, Object?>{
          'pubkey': '',
          'nickname': 'tester',
        },
      };

  Future<void> pumpSettings(WidgetTester tester) async {
    final MockHyfaeEngine engine = MockHyfaeEngine(responses: engineResponses);
    await engine.initialize();
    await tester.pumpWidget(
      ProviderScope(
        overrides: [engineProvider.overrideWithValue(engine)],
        child: Consumer(
          builder: (BuildContext context, WidgetRef ref, _) => MaterialApp(
            locale: ref.watch(effectiveLocaleProvider),
            supportedLocales: AppLocalizations.supportedLocales,
            localizationsDelegates: const <LocalizationsDelegate<dynamic>>[
              AppLocalizations.delegate,
              ...GlobalMaterialLocalizations.delegates,
            ],
            home: const SettingsScreen(),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle(const Duration(milliseconds: 100));
  }

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'en';
  });

  tearDown(() {
    platformLanguageCode = _realPlatformLanguageCode;
  });

  testWidgets('the tile is present and states the empty-means-all rule', (
    tester,
  ) async {
    await pumpSettings(tester);
    // The tile starts below the lazy list's fold (the sibling round-trip
    // test's scroll rule): drag it into view before the finds.
    await tester.scrollUntilVisible(
      find.text('Languages you understand'),
      120,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();

    expect(find.text('Languages you understand'), findsOneWidget);
    // The subtitle explains the semantics: empty is a real state (the
    // filter passes everything), not an unset one, and the tile says
    // so — a hard filter that silently hides content must declare
    // what it does.
    expect(
      find.text(
        'The feed hides posts in languages you cannot read. '
        'Empty means every language is shown.',
      ),
      findsOneWidget,
    );
  });

  testWidgets('opening the tile and adding a language round-trips the '
      'provider and the tile answers the selection', (tester) async {
    await pumpSettings(tester);

    // The moderation roster tile (settings_screen.dart's first row,
    // moderation-ux ticket 06) shifted the list one tile down; the
    // language tile can start below the fold, and a raw tap on an
    // off-screen finder misses silently. Bring it into view first.
    await tester.scrollUntilVisible(
      find.text('Languages you understand'),
      120,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Languages you understand'));
    await tester.pumpAndSettle();

    // The sheet hosts the same shared section the filter sheet does.
    expect(find.byType(LanguagePickerSection), findsOneWidget);

    // The picker is a dropdown over language names, not a raw-code
    // text field. Choose the first visible item; the exact language
    // does not matter, the round-trip does.
    await tester.tap(find.byType(DropdownButton<Language>));
    await tester.pumpAndSettle();
    final Language selected = tester
        .widget<DropdownMenuItem<Language>>(
          find.byType(DropdownMenuItem<Language>).first,
        )
        .value!;
    await tester.tap(find.byType(DropdownMenuItem<Language>).first);
    await tester.pumpAndSettle();

    // The provider holds the language (asserted through its persisted
    // form — the provider's own tests cover the in-memory shape); the
    // sheet shows it as a chip.
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    expect(
      prefs.getString('understood_languages'),
      '["${selected.preferredCode}"]',
    );
    expect(find.text(selected.preferredCode), findsWidgets);

    // Close the sheet (the modal barrier; this sheet has no Done
    // button — the settings sheet edits live like the filter sheet);
    // the tile's subtitle now answers the selection instead of the
    // empty-means-all rule.
    await tester.tapAt(const Offset(10, 10));
    await tester.pumpAndSettle();
    expect(find.text(selected.preferredCode), findsOneWidget);
  });
}

/// The binding-backed platform reader, restored in tearDown.
final String? Function() _realPlatformLanguageCode = platformLanguageCode;
