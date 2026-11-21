import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/settings/settings_screen.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Seam: one real screen under both locales.
///
/// Ticket 01 deliberately converts only the Settings surface, and this file
/// is the proof the machinery works on a real screen rather than a probe
/// widget: ARB → generated delegate → widget tree, the picker writing through
/// SharedPreferences, and the tree repainting in the newly chosen language
/// from a tap — the "picking Czech visibly changes the screen and survives a
/// restart" acceptance clause, minus the actual restart (which the
/// persistence test in locale_resolution_test.dart covers at the storage
/// layer).
///
/// The harness is the repo's standard one (profile_follow_button_test.dart):
/// MockHyfaeEngine with canned per-op replies under
/// engineProvider.overrideWithValue — SettingsScreen reads moderation.effects
/// on open, and every other tile is navigation only.
void main() {
  tearDown(() {
    // The seam override is a global; leaving it set would leak a dead
    // dispatcher read (or worse, a stale stub) into the next test file that
    // imports locale_provider.
    platformLanguageCode = _realPlatformLanguageCode;
  });

  final Map<String, Map<String, Object?>> engineResponses =
      <String, Map<String, Object?>>{
        'moderation.getEffects': <String, Object?>{'enabled': true},
        'identity.whoami': <String, Object?>{
          'pubkey': '',
          'nickname': 'tester',
        },
      };

  Future<void> pumpSettings(
    WidgetTester tester, {
    String? systemLanguage,
  }) async {
    final MockHyfaeEngine engine = MockHyfaeEngine(responses: engineResponses);
    await engine.initialize();
    await tester.pumpWidget(
      ProviderScope(
        overrides: [engineProvider.overrideWithValue(engine)],
        // The locale/delegate wiring copied from app.dart by construction:
        // locale comes from effectiveLocaleProvider, so the stubbed platform
        // reader and the persisted preference flow through the real chain.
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

  testWidgets('Settings renders in Czech under a Czech system', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'cs';
    await pumpSettings(tester);
    // The settings screen grew: its ListView builds below-fold sections
    // lazily, so the Appearance section the assertions name has to be
    // scrolled into view before find can see it.
    await tester.scrollUntilVisible(
      find.text('Vzhled'),
      120,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();

    expect(find.text('Nastavení'), findsOneWidget); // app bar title
    expect(find.text('Vzhled'), findsOneWidget); // section header
    expect(find.text('Jazyk aplikace'), findsOneWidget); // picker title
    // The three option names: two are language names written in their own
    // language, which is why "English" also appearing in a Czech UI is
    // correct, not a leak.
    expect(find.text('Podle systému'), findsOneWidget);
    expect(find.text('English'), findsOneWidget);
    expect(find.text('Čeština'), findsOneWidget);
  });

  testWidgets('Settings renders in English under an unsupported system', (
    WidgetTester tester,
  ) async {
    // The fallback path on a real screen: a German device must get the
    // template language, announced — not a half-translated tree.
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'de';
    await pumpSettings(tester);
    // Same lazy-ListView rule as the Czech case: scroll the Appearance
    // section into view before the finds.
    await tester.scrollUntilVisible(
      find.text('Appearance'),
      120,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();

    expect(find.text('Settings'), findsOneWidget);
    expect(find.text('Appearance'), findsOneWidget);
    expect(find.text('App language'), findsOneWidget);
    expect(find.text('Follow system'), findsOneWidget);
  });

  testWidgets('tapping Čeština repaints the screen and persists', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'en';
    await pumpSettings(tester);

    expect(find.text('Settings'), findsOneWidget);

    // The moderation roster tile (settings_screen.dart's first row,
    // moderation-ux ticket 06) shifted the list one tile down; a raw
    // tap on a finder below the fold misses silently, so bring the
    // target into view first — the tap's consequence is still the
    // assertion's proof.
    await tester.scrollUntilVisible(
      find.text('Čeština'),
      120,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Čeština'));
    await tester.pumpAndSettle(const Duration(milliseconds: 100));

    // The whole row re-rendered, including the row that was just tapped:
    // the tap's own consequence is its visible proof.
    expect(find.text('Nastavení'), findsOneWidget);
    expect(find.text('Jazyk aplikace'), findsOneWidget);
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    expect(prefs.getString('app_locale_preference'), 'cs');
  });

  testWidgets('a persisted Czech choice survives a pump-from-scratch', (
    WidgetTester tester,
  ) async {
    // "Survives an app restart" at widget-test resolution: same prefs, fresh
    // tree, English-speaking system — the stored override must win before any
    // tap happens.
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'cs',
    });
    platformLanguageCode = () => 'en';
    await pumpSettings(tester);

    await tester.pumpAndSettle(const Duration(seconds: 1));
    expect(find.text('Nastavení'), findsOneWidget);
  });

  testWidgets('the stored value is what a restart re-reads', (
    WidgetTester tester,
  ) async {
    // The other half of "survives restart": System chosen deliberately stores
    // the sentinel, so a later launch follows the (possibly new) device
    // language instead of freezing on the language that happened to be
    // showing when System was tapped.
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'cs';
    await pumpSettings(tester);
    // Czech follows the system with no stored value at all.
    expect(find.text('Nastavení'), findsOneWidget);

    // Forced English first, then back to follow-system: tapping the already
    // selected row is a no-op (Flutter's radio group does not re-fire
    // onChanged), so the round trip is what actually exercises the write.
    // The picker rows sit in the lazy list's below-fold region, so drag
    // them into view — ensureVisible needs a built element, which is
    // exactly what a lazy list has not made yet.
    await tester.scrollUntilVisible(
      find.text('English'),
      120,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('English'));
    await tester.pumpAndSettle(const Duration(milliseconds: 100));
    expect(find.text('Settings'), findsOneWidget);

    await tester.scrollUntilVisible(
      find.text('Follow system'),
      120,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Follow system'));
    await tester.pumpAndSettle(const Duration(milliseconds: 100));
    // Back to Czech, because the device speaks Czech again.
    expect(find.text('Nastavení'), findsOneWidget);
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    expect(prefs.getString('app_locale_preference'), 'system');
  });
}

/// The binding-backed platform reader, restored in tearDown.
final String? Function() _realPlatformLanguageCode = platformLanguageCode;
