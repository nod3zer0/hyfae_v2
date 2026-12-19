import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/feed/feed_filter_provider.dart';
import 'package:frontend/modules/feed/widgets/feed_filter_sheet.dart';

import 'package:frontend/shared/l10n/locale_provider.dart';

/// Regression for the user's live report "filter window also does
/// nothing": proves the two halves that must hold for the dials to
/// have a visible effect — a dial move writes straight through to
/// the provider state, and the state maps onto the rank params the
/// tag feed provider re-requests with (ticket 04: dials re-meant as
/// composition params; live composition cannot be honored by
/// resorting a fixed batch, so the wire shape is what matters).
void main() {
  testWidgets(
    'dragging a dial live-applies to the provider the screen watches',
    (tester) async {
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);

      // The localized harness builds its own ProviderScope, so this test
      // hands its container over by pumping the same shape it builds.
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

      expect(container.read(feedFilterProvider).filter.isNeutral, isTrue);

      // Drag the Quality dial up: with live-apply the provider updates as
      // the dial moves — no separate Apply tap exists anymore (the user's
      // report: a two-step apply read as "filter window does nothing").
      final Finder slider = find.byType(Slider).first;
      await tester.drag(slider, const Offset(200, 0));
      await tester.pumpAndSettle();

      final FeedFilter applied = container.read(feedFilterProvider).filter;
      expect(
        applied.isNeutral,
        isFalse,
        reason: 'the dial must write straight through to the provider',
      );
      expect(applied.quality, greaterThan(0.5));

      // The re-meant wire shape: the quality dial rides as the soft
      // floor on post.feed's rank block.
      expect(applied.toRankParams()['qualityFloor'], applied.quality);

      // Reset live-applies too.
      await tester.tap(find.text('Reset'));
      await tester.pumpAndSettle();
      expect(
        container.read(feedFilterProvider).filter.isNeutral,
        isTrue,
        reason: 'Reset must also write through, back to neutral',
      );
    },
  );

  test(
    'a neutral filter sends the backend defaults explicitly, not an empty block',
    () {
      // Ticket 04: neutral is the default composition, not "unranked".
      // The empty block once sent here degraded the feed to recency —
      // the backend's `rank == nil` path — the exact bug the user
      // reported ("Rank by trust disabled in most feeds most of the
      // time"). Neutral now sends the defaults it means: floor 0.4,
      // BoD 0.3, even split, window 30.
      expect(
        FeedFilter.neutral.toRankParams(now: DateTime.utc(2026, 12, 19)),
        <String, Object?>{
          'qualityFloor': 0.4,
          'bodShare': 0.3,
          'agreeSplit': 0.5,
          'window': 30,
          'nearShare': 0.6,
          'widerShare': 0.25,
          'exploreShare': 0.15,
          'exploreSeed': '2026-12-19',
        },
      );
    },
  );

  test(
    'dial positions map onto the backend rank params (ticket 04 re-meaning)',
    () {
      // quality -> the soft floor on avgQuality; agreement -> the
      // agree/disagree split; trust -> the BoD share; recency -> the
      // window size (recency 0 -> a tight window of the freshest
      // candidates only, recency 1 -> the widest window).
      const FeedFilter dials = FeedFilter(
        quality: 0.8,
        agreement: 0.25,
        trust: 0.9,
        recency: 1.0,
      );
      expect(
        dials.toRankParams(now: DateTime.utc(2026, 12, 19)),
        <String, Object?>{
          'qualityFloor': 0.8,
          'bodShare': 0.9,
          'agreeSplit': 0.25,
          'window': 60,
          'nearShare': 0.6,
          'widerShare': 0.25,
          'exploreShare': 0.15,
          'exploreSeed': '2026-12-19',
        },
      );

      // The window formula's other end: a quarter-recency dial maps to a
      // quarter of the widest window (recency 0.5 is the neutral default,
      // which sends no override at all — pinned above).
      const FeedFilter tight = FeedFilter(recency: 0.25);
      expect(tight.toRankParams()['window'], 15);
    },
  );
}
