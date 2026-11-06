// User-testing ticket 06: the first-run tour. What the ticket asks to pin is a
// continue path and a skip path per page, plus one tour not becoming two, and
// that is what this file is mostly made of. The rest is the two things a
// screenshot cannot catch and a reviewer would only find by reading: that the
// tour does not spend a second page on the key it just showed at the create, and
// that its last page pins through the picker the app already has instead of a
// second picker built for the occasion.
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

/// The only engine reads the tour provokes: the last page opens the standing
/// interest picker, whose options come from the trending read with the held-post
/// census behind it. A quiet network would be a legal fixture too, but then this
/// file could not tell "the picker is empty" from "the picker is broken".
Map<String, Map<String, Object?>> get _pickerOps =>
    <String, Map<String, Object?>>{
      'post.trendingTags': <String, Object?>{
        'tags': <Object?>[
          <String, Object?>{'tag': 'mycology', 'count': 4},
        ],
      },
      'post.tagCounts': <String, Object?>{
        'tags': <Object?>[
          <String, Object?>{'tag': 'fermentation', 'count': 12},
          <String, Object?>{'tag': 'mycology', 'count': 30},
        ],
      },
    };

/// The tour on its own, over the app's real localization wiring. Returns the
/// container so a test can read the flag the tour writes when it ends.
Future<ProviderContainer> pumpTour(
  WidgetTester tester, {
  bool phrasePageShown = false,
}) async {
  await pumpLocalizedApp(
    tester,
    FirstRunTour(phrasePageShown: phrasePageShown),
    responses: _pickerOps,
    appTheme: true,
  );
  return ProviderScope.containerOf(tester.element(find.byType(FirstRunTour)));
}

/// Taps [l10n.firstRunTourNext] once.
Future<void> _next(WidgetTester tester, AppLocalizations l10n) async {
  await tester.tap(find.text(l10n.firstRunTourNext));
  await tester.pump();
}

/// The page marker's spoken form. Read off the widget rather than out of the
/// semantics tree: the label is what a screen reader is handed, and no other
/// `Semantics` in this tree carries it.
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

/// The app, launched with [engine] - the way a reader launches it, so the
/// question "does the tour show?" is answered by the widget that decides it.
Future<void> pumpApp(WidgetTester tester, MockHyfaeEngine engine) async {
  await engine.initialize();
  addTearDown(engine.shutdown);
  await tester.pumpWidget(HyfaeApp(engine: engine));
  // Not pumpAndSettle: once the tour ends the five tabs mount and every module
  // they ask about gets an `ack` with no answer, which is a spinner, which never
  // settles (the doctrine's own known trap).
  await tester.pump();
  await tester.pump();
}

/// An engine an [HyfaeApp] can boot on: identity answers, and the picker's two
/// reads are canned. Everything else the tabs ask for goes unanswered on purpose
/// - see [pumpApp].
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

  testWidgets('the continue path walks the pages and ends on an act', (
    WidgetTester tester,
  ) async {
    await pumpTour(tester);

    // Page one: the key. Its own sentence, and the tour's only page that is not
    // also somebody else's screen.
    expect(find.text(l10n.firstRunTourKeyTitle), findsOneWidget);
    expect(find.text(l10n.firstRunTourKeyBody), findsOneWidget);
    _expectPageLabel(tester, l10n, 1, 5);

    await _next(tester, l10n);
    expect(find.text(l10n.firstRunTourPublicTitle), findsOneWidget);
    expect(find.text(l10n.firstRunTourPublicBody), findsOneWidget);
    // One page at a time, not a stack of headings: the previous page's copy is
    // gone, which is what makes "one idea per page" a fact rather than an
    // intention.
    expect(find.text(l10n.firstRunTourKeyTitle), findsNothing);
    _expectPageLabel(tester, l10n, 2, 5);

    await _next(tester, l10n);
    expect(find.text(l10n.firstRunTourRelayTitle), findsOneWidget);
    _expectPageLabel(tester, l10n, 3, 5);

    await _next(tester, l10n);
    expect(find.text(l10n.firstRunTourFeedTitle), findsOneWidget);
    _expectPageLabel(tester, l10n, 4, 5);

    await _next(tester, l10n);
    expect(find.text(l10n.firstRunTourTagsTitle), findsOneWidget);
    _expectPageLabel(tester, l10n, 5, 5);
    // The last page's primary action is the act, not another "Continue": a tour
    // whose final button says "next" with nothing after it is the dismissal the
    // ticket says to avoid.
    expect(find.text(l10n.firstRunTourTagsAction), findsOneWidget);
    expect(find.text(l10n.firstRunTourNext), findsNothing);
  });

  testWidgets('the page after a create does not repeat the phrase page', (
    WidgetTester tester,
  ) async {
    // Ticket 06's own words: page one is the recovery phrase from ticket 05, and
    // this file must not build a second "save your key" screen. `phrasePageShown`
    // is how app.dart says that page already happened.
    await pumpTour(tester, phrasePageShown: true);

    expect(find.text(l10n.firstRunTourKeyTitle), findsNothing);
    expect(find.text(l10n.firstRunTourPublicTitle), findsOneWidget);
    // And the count says so too: four pages, because the phrase screen was the
    // first of five.
    _expectPageLabel(tester, l10n, 1, 4);
  });

  testWidgets('skip ends the tour where it stands, and for good', (
    WidgetTester tester,
  ) async {
    final ProviderContainer container = await pumpTour(tester);

    await tester.tap(find.text(l10n.firstRunTourSkip));
    await tester.pump();

    // The flag is the promise "we do not show this twice", and a skipped tour
    // that came back tomorrow would break it exactly as well as a finished one.
    expect(container.read(firstRunTourProvider), isTrue);

    // A second container is a second launch reading the same storage.
    final ProviderContainer reboot = ProviderContainer();
    addTearDown(reboot.dispose);
    final FirstRunTourController reloaded = reboot.read(
      firstRunTourProvider.notifier,
    );
    await reloaded.pendingLoad;
    expect(reboot.read(firstRunTourProvider), isTrue);
  });

  testWidgets('the last page is the picker the app already has', (
    WidgetTester tester,
  ) async {
    final ProviderContainer container = await pumpTour(tester);
    for (int i = 0; i < 4; i++) {
      await _next(tester, l10n);
    }
    expect(find.text(l10n.firstRunTourTagsTitle), findsOneWidget);

    await tester.tap(find.text(l10n.firstRunTourTagsAction));
    await tester.pumpAndSettle();

    // The same widget the empty feed and the tag browser open, so pinning here
    // is pinning: one editable subscription list, not a tour-sized copy of it.
    expect(find.byType(InterestPickerSheet), findsOneWidget);
    expect(find.text(l10n.interestPickerTitle), findsOneWidget);

    await tester.tap(find.text('#mycology'));
    await tester.pump();
    await tester.tap(find.text('Follow 1 tag'));
    await tester.pumpAndSettle();

    expect(container.read(pinnedTagsProvider), contains('mycology'));
    expect(container.read(interestPickerDoneProvider), isTrue);
    // Closing the picker closes the tour: the last page has been acted on, and
    // holding a reader on a page they have answered is the nag this ticket
    // rules out. (The flag is the whole of the claim here: which widget the flag
    // swaps OUT is `app.dart`'s decision, and the launch test below is where
    // that half is pinned - this harness's MaterialApp has no watch on the
    // provider, so the tour it mounted stays on screen by design.)
    expect(container.read(firstRunTourProvider), isTrue);
  });

  testWidgets('a picker dismissed without a choice still ends the tour', (
    WidgetTester tester,
  ) async {
    final ProviderContainer container = await pumpTour(tester);
    for (int i = 0; i < 4; i++) {
      await _next(tester, l10n);
    }

    await tester.tap(find.text(l10n.firstRunTourTagsAction));
    await tester.pumpAndSettle();
    // The sheet's own skip, addressed from inside the sheet: both surfaces say
    // the same word ("Skip"), which is right for a reader who meets them one
    // after the other and ambiguous for a finder.
    await tester.tap(
      find.descendant(
        of: find.byType(InterestPickerSheet),
        matching: find.text(l10n.interestPickerSkip),
      ),
    );
    await tester.pumpAndSettle();

    expect(container.read(pinnedTagsProvider), isEmpty);
    expect(container.read(firstRunTourProvider), isTrue);
    // The sheet is gone and the tour has answered its flag; the picker said no
    // twice, which is an answer, and a tour that re-asked would be the nag.
    expect(find.byType(InterestPickerSheet), findsNothing);
  });

  testWidgets('a first launch is met by the tour, and a second launch is not', (
    WidgetTester tester,
  ) async {
    // The claim the ticket states as its own test, run through `HyfaeApp`
    // because that is the widget that decides whether the tour is on screen.
    await pumpApp(tester, _launchableEngine());

    expect(find.text(l10n.firstRunTourKeyTitle), findsOneWidget);
    // Not the feed behind it: the tour replaces the shell rather than opening
    // over it, so there is no half-loaded app pretending to be there.
    expect(find.text(l10n.navTabFeed), findsNothing);

    await tester.tap(find.text(l10n.firstRunTourSkip));
    await tester.pump();
    expect(find.text(l10n.firstRunTourKeyTitle), findsNothing);

    // A NEW engine means a new ProviderScope (app.dart keys the scope by the
    // engine object), which is the closest a test comes to quitting and relaunching.
    await pumpApp(tester, _launchableEngine());
    expect(find.text(l10n.firstRunTourKeyTitle), findsNothing);
    // ...and the reader is in the app, not on a gate: the bottom bar's own
    // destination label, which only the shell draws.
    expect(find.text(l10n.navTabFeed), findsOneWidget);
  });

  testWidgets('settings replays the tour, and the replay keeps its key page', (
    WidgetTester tester,
  ) async {
    // The ticket's "replayable from settings". The row pushes the tour as a route
    // rather than clearing the flag: this screen is a route ABOVE the app's home,
    // so a flag write would render the tour underneath it, to be discovered on
    // the way back.
    await pumpLocalizedApp(
      tester,
      const SettingsScreen(),
      responses: <String, Map<String, Object?>>{
        ..._pickerOps,
        'moderation.getEffects': <String, Object?>{'enabled': true},
        'identity.whoami': <String, Object?>{
          'pubkey': '',
          'nickname': 'tester',
        },
      },
      appTheme: true,
    );
    await tester.pumpAndSettle();

    final Finder row = find.text(l10n.settingsFirstRunTitle);
    // About is the last section of a lazy ListView, so the row is not built until
    // it is dragged to (the account screen's test needed the same).
    await tester.dragUntilVisible(
      row,
      find.byType(ListView),
      const Offset(0, -240),
    );
    await tester.pumpAndSettle();
    await tester.tap(row);
    await tester.pumpAndSettle();

    expect(find.byType(FirstRunTour), findsOneWidget);
    // Five pages here, key page included: whoever comes back for this is usually
    // the reader asking where their key lives.
    expect(find.text(l10n.firstRunTourKeyTitle), findsOneWidget);
    _expectPageLabel(tester, l10n, 1, 5);
  });

  testWidgets('the czech build speaks czech', (WidgetTester tester) async {
    // The ticket's last bullet in one assertion: the tour is localized from the
    // start, so a cs build shows cs copy. A tour that shipped English-only would
    // pass every other test in this file.
    platformLanguageCode = () => 'cs';
    final AppLocalizations cs = await AppLocalizations.delegate.load(
      const Locale('cs'),
    );

    await pumpTour(tester);

    expect(find.text(cs.firstRunTourKeyTitle), findsOneWidget);
    expect(find.text(l10n.firstRunTourKeyTitle), findsNothing);
    expect(find.text(cs.firstRunTourSkip), findsOneWidget);
  });
}
