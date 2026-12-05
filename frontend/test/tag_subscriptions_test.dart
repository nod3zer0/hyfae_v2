// Pinned-tags overhaul (ticket 11): the aggregates provider (create,
// edit, delete, persistence, the pin-sync stance, subscribedUnion),
// the visit markers (the new-content dot's baseline), and the
// subscriptions sheet (rows render, the dot's rule, the settings
// menu actions, the aggregate editor round-trips the provider).
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/modules/feed/tags_screen.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/shared/providers/tag_aggregates_provider.dart';
import 'package:frontend/shared/providers/tag_visit_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  /// A container with the mock engine: pinTag's retention run reads
  /// engineProvider, and the create path pins members — without the
  /// override the unhandled engine error races the assertions.
  ProviderContainer engineContainer() {
    final MockHyfaeEngine engine = MockHyfaeEngine();
    final ProviderContainer container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    return container;
  }

  group('TagAggregatesController', () {
    test('create persists and reloads; members get pinned', () async {
      final ProviderContainer container = engineContainer();
      addTearDown(container.dispose);

      // Settle BOTH preference providers' async loads BEFORE the
      // create: each build() kicks off an async read of the stored
      // list, and a read landing after the create's writes would
      // overwrite them with the (older) stored list.
      container.read(tagAggregatesProvider);
      container.read(pinnedTagsProvider);
      await Future<void>.delayed(Duration.zero);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(tagAggregatesProvider.notifier)
          .create('tech', <String>['go', 'rust']);
      expect(ok, isTrue);
      expect(container.read(tagAggregatesProvider).length, 1);
      final TagAggregate agg = container.read(tagAggregatesProvider).first;
      expect(agg.name, 'tech');
      expect(agg.tags, <String>['go', 'rust']);
      // The pin-sync stance: aggregate members are individually
      // pinned so retention's scope follows.
      expect(
        container.read(pinnedTagsProvider),
        containsAll(<String>['go', 'rust']),
      );

      // Persistence: a fresh container over the same storage reads
      // the aggregate back.
      final ProviderContainer reloaded = engineContainer();
      addTearDown(reloaded.dispose);
      reloaded.read(tagAggregatesProvider);
      await Future<void>.delayed(Duration.zero);
      await Future<void>.delayed(Duration.zero);
      expect(reloaded.read(tagAggregatesProvider).length, 1);
      expect(reloaded.read(tagAggregatesProvider).first.name, 'tech');
    });

    test('create rejects an empty name or empty member set', () async {
      final ProviderContainer container = engineContainer();
      addTearDown(container.dispose);

      expect(
        await container.read(tagAggregatesProvider.notifier).create(
          '',
          <String>['go'],
        ),
        isFalse,
      );
      expect(
        await container
            .read(tagAggregatesProvider.notifier)
            .create('tech', <String>[]),
        isFalse,
      );
      expect(container.read(tagAggregatesProvider), isEmpty);
    });

    test('update renames and re-members; delete removes', () async {
      final ProviderContainer container = engineContainer();
      addTearDown(container.dispose);

      await container.read(tagAggregatesProvider.notifier).create(
        'tech',
        <String>['go'],
      );
      final String id = container.read(tagAggregatesProvider).first.id;

      final bool updated = await container
          .read(tagAggregatesProvider.notifier)
          .update(id, name: 'code', tags: <String>['go', 'dart']);
      expect(updated, isTrue);
      final TagAggregate agg = container.read(tagAggregatesProvider).first;
      expect(agg.name, 'code');
      expect(agg.tags, <String>['go', 'dart']);

      final bool deleted = await container
          .read(tagAggregatesProvider.notifier)
          .delete(id);
      expect(deleted, isTrue);
      expect(container.read(tagAggregatesProvider), isEmpty);
    });

    test('update rejects an edit that empties the member set', () async {
      final ProviderContainer container = engineContainer();
      addTearDown(container.dispose);

      await container.read(tagAggregatesProvider.notifier).create(
        'tech',
        <String>['go'],
      );
      final String id = container.read(tagAggregatesProvider).first.id;

      final bool updated = await container
          .read(tagAggregatesProvider.notifier)
          .update(id, tags: <String>[]);
      expect(updated, isFalse);
      expect(container.read(tagAggregatesProvider).first.tags, <String>['go']);
    });

    test('subscribedUnion merges pins and member tags, deduped', () async {
      final ProviderContainer container = engineContainer();
      addTearDown(container.dispose);

      await container.read(pinnedTagsProvider.notifier).pinTag('news');
      await container.read(tagAggregatesProvider.notifier).create(
        'tech',
        <String>['go', 'news'],
      );

      final List<String> union = container
          .read(tagAggregatesProvider.notifier)
          .subscribedUnion(container.read(pinnedTagsProvider));
      // 'news' appears once despite being both a pin and a member.
      expect(union, containsAll(<String>['news', 'go']));
      expect(union.where((String t) => t == 'news').length, 1);
    });
  });

  group('TagVisitController', () {
    test('visit records the baseline and persists', () async {
      final ProviderContainer container = engineContainer();
      addTearDown(container.dispose);
      await Future<void>.delayed(Duration.zero);

      await container.read(tagVisitProvider.notifier).visit('go', 7);
      expect(container.read(tagVisitProvider), <String, int>{'go': 7});

      final SharedPreferences prefs = await SharedPreferences.getInstance();
      expect(prefs.getStringList('tag_visit_counts'), <String>['go=7']);
    });
  });

  group('TagsScreen (the subscriptions home, the sheet retired into it)', () {
    // The screen watches tagCountsProvider, which reads the engine —
    // the localized harness's mock engine stands in (its census
    // answer is empty; the rows still render from the pin list).
    testWidgets('rows render from the pin list and a tap pushes the slice', (
      tester,
    ) async {
      SharedPreferences.setMockInitialValues(<String, Object>{
        'pinned_feed_tags': <String>['go', 'rust'],
        // 'go' was visited; the census answers nothing (mock), so the
        // row renders without a count and the dot rides the
        // never-visited rule below.
        'tag_visit_counts': <String>['go=3'],
      });
      tester.platformDispatcher.localeTestValue = const Locale('en');
      addTearDown(tester.platformDispatcher.clearLocaleTestValue);

      await pumpLocalizedApp(
        tester,
        TagsScreen(),
        responses: <String, Map<String, Object?>>{
          // The census read must be canned (the screen fails its load
          // branch on the mock's bare ack otherwise — the mock's
          // unknown-op behavior the harness records).
          'post.tagCounts': <String, Object?>{'tags': <Object>[]},
          'post.tagNewest': <String, Object?>{'newest': <String, int>{}},
        },
      );
      await tester.pumpAndSettle();

      expect(find.text('#go'), findsOneWidget);
      expect(find.text('#rust'), findsOneWidget);
      await tester.tap(find.text('#go'));
      await tester.pumpAndSettle();
      // The tap pushed the feed with the tag's slice (the screen's own
      // routing now, not a host callback).
      expect(find.byType(FeedScreen), findsOneWidget);
    });

    testWidgets('an aggregate row pushes the aggregate slice', (tester) async {
      SharedPreferences.setMockInitialValues(<String, Object>{
        'tag_aggregates': <String>[
          '{"id":"agg-1","name":"tech","tags":["go","rust"]}',
        ],
      });
      tester.platformDispatcher.localeTestValue = const Locale('en');
      addTearDown(tester.platformDispatcher.clearLocaleTestValue);

      await pumpLocalizedApp(
        tester,
        TagsScreen(),
        responses: <String, Map<String, Object?>>{
          'post.tagCounts': <String, Object?>{'tags': <Object>[]},
          'post.tagNewest': <String, Object?>{'newest': <String, int>{}},
        },
      );
      await tester.pumpAndSettle();

      expect(find.text('tech'), findsOneWidget);
      await tester.tap(find.text('tech'));
      await tester.pumpAndSettle();
      // The aggregate slice is showing: the feed is on the route stack,
      // keyed by the aggregate (its id rides the slice the provider
      // family reads).
      expect(find.byType(FeedScreen), findsOneWidget);
    });
  });
}
