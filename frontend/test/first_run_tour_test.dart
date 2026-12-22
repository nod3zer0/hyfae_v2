import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/app.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/feed/interest_profile_provider.dart';
import 'package:frontend/modules/feed/widgets/interest_picker_sheet.dart';
import 'package:frontend/modules/settings/settings_screen.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/shared/providers/first_run_tour_provider.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/src/app/first_run_tour.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

/// Reads used by the standing picker opened from the inline card or guide.
Map<String, Map<String, Object?>> get _pickerOps =>
    <String, Map<String, Object?>>{
      'post.trendingTags': <String, Object?>{
        'tags': <Object?>[
          <String, Object?>{'tag': 'books', 'count': 4},
        ],
      },
      'post.tagCounts': <String, Object?>{
        'tags': <Object?>[
          <String, Object?>{'tag': 'science', 'count': 12},
          <String, Object?>{'tag': 'books', 'count': 30},
        ],
      },
    };

Future<ProviderContainer> pumpGuide(WidgetTester tester) async {
  await pumpLocalizedApp(tester, const FirstRunTour(), responses: _pickerOps);
  await tester.pumpAndSettle();
  return ProviderScope.containerOf(tester.element(find.byType(FirstRunTour)));
}

/// The full app, answering whether first-run help blocks the real shell.
Future<void> pumpApp(WidgetTester tester, MockHyfaeEngine engine) async {
  await engine.initialize();
  addTearDown(engine.shutdown);
  await tester.pumpWidget(HyfaeApp(engine: engine));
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
    'follow.list': <String, Object?>{'pubkeys': <Object>[]},
    'post.feed': <String, Object?>{'posts': <Object>[], 'hasMore': false},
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

  testWidgets('the practical guide covers tasks and sharing boundaries', (
    WidgetTester tester,
  ) async {
    await pumpGuide(tester);

    expect(find.text(l10n.guideTitle), findsOneWidget);
    expect(find.text(l10n.guideReadBody), findsOneWidget);
    expect(find.text(l10n.guideDiscussBody), findsOneWidget);
    expect(find.byType(PageView), findsNothing);

    final Finder resources = find.text(l10n.guideSharingResourcesTitle);
    await tester.dragUntilVisible(
      resources,
      find.byType(ListView),
      const Offset(0, -300),
    );
    expect(resources, findsOneWidget);
    expect(find.text(l10n.guideSharingResourcesBody), findsOneWidget);
    expect(find.text(l10n.guideSharingLimitedBody), findsOneWidget);
  });

  testWidgets('guide topic action uses the standing picker', (
    WidgetTester tester,
  ) async {
    final ProviderContainer container = await pumpGuide(tester);
    await tester.tap(find.text(l10n.firstRunGuidePickTopics));
    await tester.pumpAndSettle();

    expect(find.byType(InterestPickerSheet), findsOneWidget);
    await tester.ensureVisible(find.text('#books'));
    await tester.tap(find.text('#books'));
    await tester.pump();
    await tester.tap(find.text('Follow 1 tag'));
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(container.read(pinnedTagsProvider), <String>{'books'});
    expect(container.read(interestPickerDoneProvider), isTrue);
    expect(container.read(firstRunTourProvider), isTrue);
  });

  testWidgets('first launch opens the shell and dismissal persists', (
    WidgetTester tester,
  ) async {
    await pumpApp(tester, _launchableEngine());
    expect(find.text(l10n.navTabFeed), findsOneWidget);
    expect(find.byType(FirstRunGuideCard), findsOneWidget);
    expect(find.byType(FirstRunTour), findsNothing);

    await tester.tap(find.text(l10n.firstRunGuideDismiss));
    await tester.pump();
    expect(find.byType(FirstRunGuideCard), findsNothing);
    expect(find.text(l10n.navTabFeed), findsOneWidget);

    // A new engine and ProviderScope approximate quitting and relaunching.
    await pumpApp(tester, _launchableEngine());
    expect(find.byType(FirstRunGuideCard), findsNothing);
    expect(find.text(l10n.navTabFeed), findsOneWidget);
  });

  testWidgets('first-run topic selection pins and removes the card', (
    WidgetTester tester,
  ) async {
    await pumpApp(tester, _launchableEngine());
    await tester.tap(find.text(l10n.firstRunGuidePickTopics));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
    await tester.pump();
    expect(find.byType(InterestPickerSheet), findsOneWidget);

    final ProviderContainer container = ProviderScope.containerOf(
      tester.element(find.byType(InterestPickerSheet)),
    );
    await tester.ensureVisible(find.text('#science'));
    await tester.tap(find.text('#science'));
    await tester.pump();
    await tester.tap(find.text('Follow 1 tag'));
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(container.read(pinnedTagsProvider), <String>{'science'});
    expect(container.read(firstRunTourProvider), isTrue);
    expect(find.byType(FirstRunGuideCard), findsNothing);
  });

  testWidgets('first-run sharing action opens the practical guide', (
    WidgetTester tester,
  ) async {
    await pumpApp(tester, _launchableEngine());
    await tester.tap(find.text(l10n.firstRunGuideSharingAction));
    await tester.pumpAndSettle();

    expect(find.byType(FirstRunTour), findsOneWidget);
    expect(find.text(l10n.guideIntro), findsOneWidget);
    expect(find.text(l10n.navTabFeed), findsNothing);
  });

  testWidgets('settings opens the same practical guide', (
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
    expect(find.text(l10n.guideReadTitle), findsOneWidget);
    expect(find.text(l10n.settingsFirstRunTitle), findsNothing);
  });

  testWidgets('the Czech first-run card and guide speak Czech', (
    WidgetTester tester,
  ) async {
    platformLanguageCode = () => 'cs';
    final AppLocalizations cs = await AppLocalizations.delegate.load(
      const Locale('cs'),
    );
    await pumpApp(tester, _launchableEngine());
    expect(find.text(cs.firstRunGuideTitle), findsOneWidget);
    expect(find.text(cs.firstRunGuideDismiss), findsOneWidget);

    await tester.tap(find.text(cs.firstRunGuideSharingAction));
    await tester.pumpAndSettle();
    expect(find.text(cs.guideTitle), findsOneWidget);
    expect(find.text(cs.guideIntro), findsOneWidget);
  });
}
