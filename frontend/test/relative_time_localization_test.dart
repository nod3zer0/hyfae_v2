import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/shared/l10n/locale_resolver.dart';
import 'package:frontend/shared/l10n/relative_time.dart';
import 'package:frontend/shared/widgets/relative_timestamp.dart';

/// Seam: the `timeago` locale.
///
/// `timeago` ships ~50 phrase tables but pre-registers only
/// `en`/`en_short`/`es`/`es_short`, and its `format` defaults to `'en'`. So
/// `timeago.format(when)` in a Czech UI renders English relative timestamps —
/// text that no ARB key covers and no string sweep can see. Ticket 01 item 7
/// asks for this to be pinned so ticket 02 has a precedent.
///
/// Two claims, tested separately because they fail differently:
///   1. `cs` is registered, i.e. formatting under `cs` does not degrade.
///   2. the widget that renders a timestamp actually passes the active
///      language. A locale registered and then not handed over is exactly as
///      broken as never registering it — and that half is what
///      [RelativeTimestamp] exists to make impossible, so it is tested by
///      pumping the widget rather than by reading source.
void main() {
  // Ages are derived from the REAL clock, not a fixed date. An earlier version
  // of this file pinned `DateTime.utc(2026, 3, 14)` and called it a clock — but
  // `formatRelative` compares against `DateTime.now()`, so that fixture was not
  // a clock at all, just a date that drifted: months after it was written,
  // "five minutes ago" started rendering as "7 months ago" and the cs
  // assertions failed on a phrase they never meant to test.
  //
  // The chosen ages sit mid-category (minutes spans 45s..45min, hours
  // 90min..24h, days 36h..30d), so the few milliseconds a test takes to run
  // cannot flip a category. If the suite ever stalls badly enough to cross one
  // of those boundaries, that is a machine problem, not a fixture problem.
  DateTime ago(Duration age) => DateTime.now().subtract(age);
  final DateTime fiveMinutesAgo = ago(const Duration(minutes: 5));

  group('registration', () {
    test('cs does not degrade to the package fallback', () {
      // timeago's fallback for an unregistered locale prints a warning to
      // stdout and returns English. The observable claim is narrower and
      // stronger than "cs is in its map": formatting under cs yields no
      // English words for the categories the app can show.
      //
      // The call itself performs registration, so there is no "did you forget
      // to register" state for the rest of this file to get wrong.
      final String result = formatRelative(fiveMinutesAgo, languageCode: 'cs');
      expect(result, isNot(contains('ago')));
      expect(result, contains('minut'));
    });

    test('minutes, hours and days categories all localize', () {
      for (final Duration age in <Duration>[
        const Duration(minutes: 5),
        const Duration(hours: 3),
        const Duration(days: 2),
      ]) {
        final String cs = formatRelative(ago(age), languageCode: 'cs');
        final String en = formatRelative(ago(age), languageCode: 'en');
        expect(cs, isNot(contains('ago')), reason: '$age rendered in English');
        expect(en, contains('ago'), reason: '$age lost its English form');
      }
    });

    test('an unsupported code resolves to the registered table', () {
      // An unsupported language code must not reach timeago unregistered —
      // that is the path that prints and silently switches language.
      expect(relativeTimeLocale('de'), 'en');
      expect(relativeTimeLocale('cs'), 'cs');
      expect(relativeTimeLocale('en'), 'en');
      // Locale resolution never yields anything but a supported code today;
      // this is the belt-and-braces claim that if that ever stops being true,
      // the formatter still lands somewhere registered. Every code below is
      // deliberately unsupported (the app ships only cs/en, see
      // [supportedAppLanguageCodes]) — a registered locale here would make the
      // assertion meaningless.
      //
      // Compared against the English rendering rather than a literal, so the
      // claim is "fell back to en" and no English-phrasing change in the
      // package can break it.
      final String english = formatRelative(ago(const Duration(days: 1)),
          languageCode: 'en');
      for (final String code in <String>['de', 'sk', 'pl', '']) {
        expect(formatRelative(ago(const Duration(days: 1)), languageCode: code),
            english,
            reason: '"$code" is not a supported app language, so it must '
                'resolve to the registered English table');
      }
    });
  });

  group('RelativeTimestamp renders in the app locale', () {
    // The real seam: pump the widget under a chosen preference and read the
    // text off the tree. The MaterialApp here is driven by
    // effectiveLocaleProvider exactly the way app.dart drives the real one —
    // overriding the preference is what the picker does, so the
    // preference → Locale → formatter chain is exercised end to end rather
    // than a test-side copy of the resolution call.
    Future<String> renderUnder(
      WidgetTester tester, {
      required AppLocalePreference preference,
    }) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            localePreferenceProvider.overrideWith(
              () => _FixedPreference(preference),
            ),
          ],
          child: _LocaleProbeApp(child: RelativeTimestamp(when: fiveMinutesAgo)),
        ),
      );
      await tester.pumpAndSettle();
      // RelativeTimestamp renders exactly one Text, so the descendant lookup
      // is unambiguous. Asserted on content rather than via find.text(phrasing):
      // "did English leak through" is the question, and `contains('ago')`
      // survives timeago rewording its tables.
      return tester
          .widget<Text>(
            find.descendant(
              of: find.byType(RelativeTimestamp),
              matching: find.byType(Text),
            ),
          )
          .data!;
    }

    testWidgets('Czech under the cs preference', (WidgetTester tester) async {
      final String rendered =
          await renderUnder(tester, preference: AppLocalePreference.cs);
      expect(rendered, isNot(contains('ago')));
      expect(rendered, contains('minut'));
    });

    testWidgets('English under the en preference', (WidgetTester tester) async {
      final String rendered =
          await renderUnder(tester, preference: AppLocalePreference.en);
      expect(rendered, contains('ago'));
    });
  });
}

/// A MaterialApp wired the way `app.dart` wires the real one — locale from
/// [effectiveLocaleProvider], delegates and supportedLocales identical — so a
/// test that finds the widget tree wrong finds the *wiring* wrong too, which is
/// the thing ticket 01 is actually claiming.
class _LocaleProbeApp extends ConsumerWidget {
  const _LocaleProbeApp({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return MaterialApp(
      locale: ref.watch(effectiveLocaleProvider),
      supportedLocales: AppLocalizations.supportedLocales,
      localizationsDelegates: const <LocalizationsDelegate<dynamic>>[
        AppLocalizations.delegate,
        ...GlobalMaterialLocalizations.delegates,
      ],
      home: Scaffold(body: child),
    );
  }
}

/// Stands in for the persisted preference so the widget test does not depend on
/// SharedPreferences seeding order — the resolution path under test starts at
/// "the preference is cs", not at "the disk said cs".
class _FixedPreference extends LocalePreferenceController {
  _FixedPreference(this._value);

  final AppLocalePreference _value;

  @override
  AppLocalePreference build() => _value;

  @override
  Future<void> select(AppLocalePreference preference) async {}
}
