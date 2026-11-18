import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/shared/l10n/locale_resolver.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Seam: locale persistence + resolution.
///
/// Spec decision 8 gives the app locale three states — follow the system, or
/// force Czech, or force English — with the override winning over the device
/// even when the device speaks something we ship. The interesting failures all
/// live in the corners (system locale is `cs`; system locale is a language with
/// no strings; a persisted value that no longer names anything), and every one
/// of them is reachable without a widget tree because resolution is a pure
/// function. That purity is the ticket's point, so it is tested first and
/// directly.
void main() {
  // effectiveLocaleProvider reads the platform locale through
  // WidgetsBinding.instance, which only exists once a binding is up. Under
  // `testWidgets` that happens implicitly; in these plain unit tests it has to
  // be asked for. Production always has a binding, so the provider itself stays
  // free of a null-check for a state it can never be in.
  TestWidgetsFlutterBinding.ensureInitialized();

  group('resolveAppLanguageCode — explicit override', () {
    test('wins over the system locale', () {
      expect(
        resolveAppLanguageCode(
          preference: AppLocalePreference.cs,
          systemLanguage: 'en',
        ),
        'cs',
      );
      expect(
        resolveAppLanguageCode(
          preference: AppLocalePreference.en,
          systemLanguage: 'cs',
        ),
        'en',
      );
    });

    test('wins even when the system speaks an unsupported language', () {
      // The case the fallback rule exists for: forcing a shipped language must
      // not be second-guessed by a device we have no strings for.
      expect(
        resolveAppLanguageCode(
          preference: AppLocalePreference.cs,
          systemLanguage: 'de',
        ),
        'cs',
      );
    });

    test('wins when there is no platform at all', () {
      // Headless/test context: no system locale to consult, and the explicit
      // choice must still land.
      expect(
        resolveAppLanguageCode(
          preference: AppLocalePreference.cs,
          systemLanguage: null,
        ),
        'cs',
      );
    });
  });

  group('resolveAppLanguageCode — follow system', () {
    test('follows the device when we ship strings for it', () {
      expect(
        resolveAppLanguageCode(
          preference: AppLocalePreference.system,
          systemLanguage: 'cs',
        ),
        'cs',
      );
      expect(
        resolveAppLanguageCode(
          preference: AppLocalePreference.system,
          systemLanguage: 'en',
        ),
        'en',
      );
    });

    test('falls back when the device language has no strings', () {
      // The honesty-relevant branch: silently shipping German labels for keys
      // that only exist in English would be a degradation. Falling back to the
      // template language is the announced behaviour, and `fallback` is a
      // parameter so this test holds the claim up instead of a hidden constant.
      expect(
        resolveAppLanguageCode(
          preference: AppLocalePreference.system,
          systemLanguage: 'de',
        ),
        'en',
      );
      // ...and the fallback is genuinely caller-chosen, not decoration:
      expect(
        resolveAppLanguageCode(
          preference: AppLocalePreference.system,
          systemLanguage: 'de',
          fallback: 'cs',
        ),
        'cs',
      );
    });

    test('falls back when there is no platform to ask', () {
      for (final String? absent in <String?>[null, '', '   ']) {
        expect(
          resolveAppLanguageCode(
            preference: AppLocalePreference.system,
            systemLanguage: absent,
          ),
          'en',
          reason: 'no usable system language must not pick a random locale',
        );
      }
    });

    test('ignores the region subtag', () {
      // cs-CZ and cs-SK are the same strings; a region must not demote a
      // supported language to the fallback.
      for (final String raw in <String>['cs-CZ', 'cs-Latn', 'CS', ' cs ']) {
        expect(
          resolveAppLanguageCode(
            preference: AppLocalePreference.system,
            systemLanguage: raw,
          ),
          'cs',
          reason: '"$raw" is Czech as far as strings are concerned',
        );
      }
    });
  });

  group('normalizeLanguageCode', () {
    test('reduces a full locale to a bare language subtag', () {
      expect(normalizeLanguageCode('cs-CZ'), 'cs');
      expect(normalizeLanguageCode('en_US'), 'en');
      expect(normalizeLanguageCode('de-DE@collation=phonebook'), 'de');
      expect(normalizeLanguageCode('SK'), 'sk');
    });

    test('yields null for anything that names no language', () {
      for (final String? raw in <String?>[null, '', '  ', '-', '_']) {
        expect(
          normalizeLanguageCode(raw),
          isNull,
          reason: '"$raw" must not select a locale',
        );
      }
    });
  });

  group('AppLocalePreference storage round trip', () {
    test('every preference survives its persisted form', () {
      for (final AppLocalePreference preference in AppLocalePreference.values) {
        expect(
          AppLocalePreference.fromStorage(preference.storageKey),
          preference,
        );
      }
    });

    test('an unknown or absent stored value means follow-system', () {
      // Null is "never chose"; a stale value written by a future build must
      // degrade to the pre-picker behaviour, not to some other language.
      expect(AppLocalePreference.fromStorage(null), AppLocalePreference.system);
      expect(AppLocalePreference.fromStorage('de'), AppLocalePreference.system);
      expect(AppLocalePreference.fromStorage(''), AppLocalePreference.system);
    });

    test('storage keys are strings, not ordinals', () {
      // Persisting an index would make a stored choice mean a different thing
      // after anyone reorders the enum. This test exists so the reordering
      // stays safe rather than so the strings stay pretty.
      for (final AppLocalePreference preference in AppLocalePreference.values) {
        expect(
          int.tryParse(preference.storageKey),
          isNull,
          reason: '${preference.storageKey} looks like an index',
        );
      }
    });
  });

  group('LocalePreferenceController', () {
    // Every test here awaits `pendingLoad` rather than yielding a fixed number
    // of microtasks: the read is a SharedPreferences round trip whose length the
    // test has no business guessing, and a drain that is too short fails the
    // assertion for reasons that have nothing to do with the code under test.
    Future<LocalePreferenceController> boot(ProviderContainer container) async {
      final LocalePreferenceController controller = container.read(
        localePreferenceProvider.notifier,
      );
      await controller.pendingLoad;
      return controller;
    }

    test('defaults to follow-system before the read lands', () {
      // SharedPreferences unconfigured is also the honest first-run state, and
      // the value read *synchronously* is what the first frame renders — the
      // app must not blank out waiting for storage.
      SharedPreferences.setMockInitialValues(<String, Object>{});
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);
      expect(
        container.read(localePreferenceProvider),
        AppLocalePreference.system,
      );
    });

    test('a persisted choice wins over the platform locale', () async {
      SharedPreferences.setMockInitialValues(<String, Object>{
        'app_locale_preference': AppLocalePreference.cs.storageKey,
      });
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);
      await boot(container);
      expect(container.read(localePreferenceProvider), AppLocalePreference.cs);
      // And the effective locale follows it, ignoring whatever the fake
      // platform dispatcher reports (en_US under flutter test).
      expect(container.read(effectiveLocaleProvider).languageCode, 'cs');
    });

    test('a stored value nothing maps to degrades to follow-system', () async {
      // e.g. written by a future build that shipped a third language.
      SharedPreferences.setMockInitialValues(<String, Object>{
        'app_locale_preference': 'de',
      });
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);
      await boot(container);
      expect(
        container.read(localePreferenceProvider),
        AppLocalePreference.system,
      );
    });

    test(
      'selecting follow-system stores the sentinel, not a resolved locale',
      () async {
        // The claim that matters for "picking System follows the device" after a
        // restart: if selecting System wrote 'cs' (the then-current resolution),
        // the app would freeze on Czech forever.
        SharedPreferences.setMockInitialValues(<String, Object>{
          'app_locale_preference': AppLocalePreference.cs.storageKey,
        });
        final ProviderContainer container = ProviderContainer();
        addTearDown(container.dispose);
        final LocalePreferenceController controller = await boot(container);
        await controller.select(AppLocalePreference.system);

        final SharedPreferences prefs = await SharedPreferences.getInstance();
        expect(prefs.getString('app_locale_preference'), 'system');
        // Round-trips back to the same state, i.e. still device-driven.
        expect(
          AppLocalePreference.fromStorage(
            prefs.getString('app_locale_preference'),
          ),
          AppLocalePreference.system,
        );
      },
    );

    test('select writes through to storage for the next launch', () async {
      SharedPreferences.setMockInitialValues(<String, Object>{});
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);
      final LocalePreferenceController controller = await boot(container);
      await controller.select(AppLocalePreference.cs);

      final SharedPreferences prefs = await SharedPreferences.getInstance();
      expect(prefs.getString('app_locale_preference'), 'cs');
    });

    test('a tap that beats the initial read is not silently reverted', () async {
      // The race the controller guards against: build() starts a read, the user
      // opens settings and taps Czech before it lands, and a load that assigns
      // state unconditionally would then overwrite their tap with the stale
      // stored value. Observable as "I picked Czech and it stayed English",
      // which is exactly the kind of degradation this project rules out.
      SharedPreferences.setMockInitialValues(<String, Object>{
        'app_locale_preference': AppLocalePreference.system.storageKey,
      });
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);
      final LocalePreferenceController controller = container.read(
        localePreferenceProvider.notifier,
      );
      // Deliberately NOT awaiting pendingLoad: the tap has to race the read.
      await controller.select(AppLocalePreference.cs);
      await controller.pendingLoad;

      expect(
        container.read(localePreferenceProvider),
        AppLocalePreference.cs,
        reason: 'the pending read overwrote a selection that beat it',
      );
      // And the write, not the read, is what disk ends up holding.
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      expect(prefs.getString('app_locale_preference'), 'cs');
    });
  });
}
