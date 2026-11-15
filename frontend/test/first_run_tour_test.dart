// User-testing ticket 06 / core-flow-onboarding Q543: three topics,
// network -> compass -> tags, with the last page an actual choice.
// Skip/persist/replay and Czech localization remain covered through
// the same widget-level surface as the previous five-page tour.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/app.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/settings/settings_screen.dart';
import 'package:frontend/modules/twitter/interest_profile_provider.dart';
import 'package:frontend/modules/twitter/widgets/interest_picker_sheet.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/shared/providers/first_run_tour_provider.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/src/app/first_run_tour.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

/// Only engine reads the tour provokes: the last page opens the
/// standing interest picker, whose options come from the held-post
/// census behind trendingTags/tagCounts.
Map<String, Map<String, Object?>> get _pickerOps =>
    <String, Map<String, Object?>>{
      'post.trendingTags': <String, Object?>{
        'tags': <Map<String, Object?>>[
          <String, Object?>{'tag': 'mycology', 'count': 4},
        ],
      },
      'post.tagCounts': <String, Object?>{
        'tags': <Map<String, Object?>>[
          <String, Object?>{'tag': 'mycology', 'count': 12},
          <String, Object?>{'tag': 'local', 'count': 8},
          <String, Object?>{'tag': 'photos', 'count': 5},
        ],
      },
    };

/// The tour on its own, over the app's real localization wiring.
Future<ProviderContainer> pumpTour(WidgetTester tester) async {
  await pumpLocalizedApp(
    tester,
    const FirstRunTour(),
    responses: _pickerOps,
    appTheme: true,
  );
  return ProviderScope.containerOf(tester.element(find.byType(FirstRunTour)));
}

Future<void> _next(WidgetTester tester, AppLocalizations l10n) async {
  await tester.tap(find.text(l10n.firstRunTourNext));
  await tester.pump();
}

void _expectPageLabel(
  WidgetTester tester,
  AppLocalizations l10n,
  int current,
  int total,
) {
  expect(
    tester
        .widgetList<Semantics>(find.byType(Semantics))
        .where(
          (Semantics s) =>
              s.properties.label ==
              l10n.firstRunTourPageIndicator(current, total),
        )
        .length,
    1,
    reason: 'the dot row should say "Page $current of $total" out loud',
  );
}

Future<void> pumpTourToTags(WidgetTester tester, AppLocalizations l10n) async {
  await _next(tester, l10n);
  await _next(tester, l10n);
  expect(find.text(l10n.firstRunTourTagsTitle), findsOneWidget);
  expect(find.text(l10n.firstRunTourTagsBody), findsOneWidget);
}

/// The full app, launched with [engine], answering the question "does
/// the tour show" from the widget that decides it.
Future<void> pumpApp(WidgetTester tester, MockHyfaeEngine engine) async {
  await engine.initialize();
  addTearDown(engine.shutdown);
  await tester.pumpWidget(HyfaeApp(engine: engine));
  // Not pumpAndSettle: once the tour ends five tabs mount and their
  // unanswered queries leave a spinner that never settles.
  await tester.pump();
  await tester.pump();
}

MockHyfaeEngine _launchableEngine() => MockHyfaeEngine(
  responses: <String, Map<String, Object?>>{
    ..._pickerOps,
    'identity.whoami': <String, Object?>{
      'pubkey': 'a' * 64,
      'npub': 'npub1diplomateexample',
    },
  },
);

final String? Function() _realPlatformLanguageCode = platformLanguageCode;

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'en';
    l10n = await _en();
  });

  tearDown(() {
    platformLanguageCode = _realPlatformLanguageCode;
  });

  testWidgets(
    'the continue path walks the three owner topics and ends on an act',
    (WidgetTester tester) async {
      await pumpTour(tester);

      expect(find.text(l10n.firstRunTourNetworkTitle), findsOneWidget);
      expect(find.text(l10n.firstRunTourNetworkBody), findsOneWidget);
      _expectPageLabel(tester, l10n, 1, 3);

      await _next(tester, l10n);
      expect(find.text(l10n.firstRunTourCompassTitle), findsOneWidget);
      expect(find.text(l10n.firstRunTourCompassBody), findsOneWidget);
      // One owner topic per page; the old relay/feed headings are gone
      // from sign-up rather than being compressed into three extra cards.
      expect(find.text(l10n.firstRunTourNetworkTitle), findsNothing);
      _expectPageLabel(tester, l10n, 2, 3);

      await _next(tester, l10n);
      expect(find.text(l10n.firstRunTourTagsTitle), findsOneWidget);
      expect(find.text(l10n.firstRunTourTagsBody), findsOneWidget);
      expect(find.text(l10n.firstRunTourCompassTitle), findsNothing);
      _expectPageLabel(tester, l10n, 3, 3);

      // One value per page idea: the last page acts through the picker
      // app already has rather than a second tour-built tag picker.
      expect(find.text(l10n.firstRunTourTagsAction), findsOneWidget);
      expect(find.text(l10n.firstRunTourNext), findsNothing);
    },
  );

  testWidgets("create's phrase page is the only key-custody page", (
    WidgetTester tester,
  ) async {
    await pumpTour(tester);
    // Q543 excludes key-custody detail from the three main-flow topics;
    // the recovery-phrase surface still teaches custody during account
    // creation. The original key page would be a duplicate here.
    expect(find.text(l10n.firstRunTourNetworkTitle), findsOneWidget);
    _expectPageLabel(tester, l10n, 1, 3);
  });

  testWidgets('skip ends tour where stands, and for good', (
    WidgetTester tester,
  ) async {
    final ProviderContainer container = await pumpTour(tester);
    await tester.tap(find.text(l10n.firstRunTourSkip));
    await tester.pump();
    expect(container.read(firstRunTourProvider), isTrue);

    // A second container on a second launch reads the same store.
    final ProviderContainer reboot = ProviderContainer();
    addTearDown(reboot.dispose);
    final FirstRunTourController reloaded = reboot.read(
      firstRunTourProvider.notifier,
    );
    await reloaded.pendingLoad;
    expect(reboot.read(firstRunTourProvider), isTrue);
  });

  testWidgets('the last page picks tags through the existing picker', (
    WidgetTester tester,
  ) async {
    final ProviderContainer container = await pumpTour(tester);
    await pumpTourToTags(tester, l10n);
    await tester.tap(find.text(l10n.firstRunTourTagsAction));
    await tester.pumpAndSettle();

    expect(find.byType(InterestPickerSheet), findsOneWidget);
    expect(find.text(l10n.interestPickerTitle), findsOneWidget);
    await tester.tap(find.text('#mycology'));
    await tester.pump();
    await tester.tap(find.text('Follow 1 tag'));
    await tester.pumpAndSettle();

    expect(container.read(pinnedTagsProvider), <String>{'mycology'});
    expect(container.read(interestPickerDoneProvider), isTrue);
    // The pushed sheet pops back to the tour route in this fixture; the
    // flag has been written (the tutorial route's own pop handling in
    // app.dart is what replaces it in the full app).
    expect(container.read(firstRunTourProvider), isTrue);
  });

  testWidgets('a picker dismissed without a choice still ends the tour', (
    WidgetTester tester,
  ) async {
    final ProviderContainer container = await pumpTour(tester);
    await pumpTourToTags(tester, l10n);
    await tester.tap(find.text(l10n.firstRunTourTagsAction));
    await tester.pumpAndSettle();

    await tester.tap(
      find.descendant(
        of: find.byType(InterestPickerSheet),
        matching: find.text(l10n.interestPickerSkip),
      ),
    );
    await tester.pumpAndSettle();

    expect(container.read(pinnedTagsProvider), isEmpty);
    expect(container.read(firstRunTourProvider), isTrue);
    expect(find.byType(InterestPickerSheet), findsNothing);
  });

  testWidgets('a first launch is met by the tour and the second is not', (
    WidgetTester tester,
  ) async {
    await pumpApp(tester, _launchableEngine());
    expect(find.text(l10n.firstRunTourNetworkTitle), findsOneWidget);
    // Tour replaces the shell; there is no feed behind it pretending to
    // be a half-loaded app.
    expect(find.text(l10n.navTabFeed), findsNothing);

    await tester.tap(find.text(l10n.firstRunTourSkip));
    await tester.pump();
    expect(find.text(l10n.firstRunTourNetworkTitle), findsNothing);

    // A new engine means a new ProviderScope, the closest a widget test
    // comes to quitting and relaunching the app.
    await pumpApp(tester, _launchableEngine());
    expect(find.text(l10n.firstRunTourNetworkTitle), findsNothing);
    expect(find.text(l10n.navTabFeed), findsOneWidget);
  });

  testWidgets('settings replay opens the same three topics without custody', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const SettingsScreen(),
      responses: <String, Map<String, Object?>>{
        ..._pickerOps,
        'moderation.getEffects': <String, Object?>{'enabled': true},
        'identity.whoami': <String, Object?>{'name': 'tester', 'pubkey': ''},
      },
      appTheme: true,
    );
    await tester.pumpAndSettle();
    final Finder row = find.text(l10n.settingsFirstRunTitle);
    await tester.dragUntilVisible(
      row,
      find.byType(ListView),
      const Offset(0, -240),
    );
    await tester.pumpAndSettle();
    await tester.tap(row);
    await tester.pumpAndSettle();

    expect(find.byType(FirstRunTour), findsOneWidget);
    expect(find.text(l10n.firstRunTourNetworkTitle), findsOneWidget);
    _expectPageLabel(tester, l10n, 1, 3);
    await _next(tester, l10n);
    expect(find.text(l10n.firstRunTourCompassTitle), findsOneWidget);
  });

  testWidgets('the czech build speaks czech', (WidgetTester tester) async {
    platformLanguageCode = () => 'cs';
    final AppLocalizations cs = await AppLocalizations.delegate.load(
      const Locale('cs'),
    );
    await pumpTour(tester);
    expect(find.text(cs.firstRunTourNetworkTitle), findsOneWidget);
    expect(find.text(cs.firstRunTourCompassTitle), findsNothing);
    expect(find.text(cs.firstRunTourSkip), findsOneWidget);
  });
}
