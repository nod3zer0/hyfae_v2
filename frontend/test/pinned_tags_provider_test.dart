import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/shared/providers/topic_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

Map<String, Object?> _notice(String kind, String value) =>
    <String, Object?>{'kind': kind, 'value': value};

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  group('PinnedTagsController', () {
    late MockHyfaeEngine engine;
    setUp(() {
      engine = MockHyfaeEngine();
      addTearDown(engine.shutdown);
    });
    ProviderContainer newContainer() => ProviderContainer(
      overrides: <Override>[engineProvider.overrideWithValue(engine)],
    );

    test('pin/unpin persist across restart on the same backend', () async {
      final ProviderContainer first = newContainer();
      addTearDown(first.dispose);
      await first.read(pinnedTagsProvider.notifier).pinTag('mycology');
      await first.read(pinnedTagsProvider.notifier).pinTag('fermentation');
      await first.read(pinnedTagsProvider.notifier).unpinTag('mycology');
      expect(first.read(pinnedTagsProvider), <String>['fermentation']);

      final ProviderContainer second = newContainer();
      addTearDown(second.dispose);
      final Completer<void> loaded = Completer<void>();
      second.listen<List<String>>(pinnedTagsProvider, (previous, next) {
        if (next.isNotEmpty && !loaded.isCompleted) loaded.complete();
      }, fireImmediately: false);
      await loaded.future.timeout(const Duration(seconds: 2));
      expect(second.read(pinnedTagsProvider), <String>['fermentation']);
      expect(engine.activeInterests, <String>['fermentation']);
      expect(
        (await SharedPreferences.getInstance()).getStringList(
          'pinned_feed_tags',
        ),
        isNull,
      );
    });

    test('pinning same tag twice is no-op', () async {
      final ProviderContainer container = newContainer();
      addTearDown(container.dispose);
      await container.read(pinnedTagsProvider.notifier).pinTag('mycology');
      await container.read(pinnedTagsProvider.notifier).pinTag('mycology');
      expect(container.read(pinnedTagsProvider), <String>['mycology']);
    });

    test('a pin that landed while its ladder burned stays pinned', () async {
      // The timeout-kill shape the user's vanished subscriptions came
      // from: the backend took the idempotent whole-list set, the
      // answer never arrived, and the old revert-to-snapshot undid a
      // pin the backend kept. The resync keeps it; the plan leg
      // completes the subscribe (pin + plan, the union view's two
      // halves).
      engine = MockHyfaeEngine(
        failures: <String, Map<String, Object?>>{
          'retention.interest.set': <String, Object?>{'message': 'burned'},
        },
        landThenFail: <String>{'retention.interest.set'},
      );
      final ProviderContainer container = newContainer();
      addTearDown(container.dispose);
      container.read(pinnedTagsProvider);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(pinnedTagsProvider.notifier)
          .pinTag('myco');
      // ignore: avoid_print
      expect(ok, isTrue);
      expect(container.read(pinnedTagsProvider), <String>['myco']);
      expect(engine.activeInterests, <String>['myco']);
      expect(engine.noticeSubscriptions, <Map<String, Object?>>[
        _notice('exact-tag-notice', 'myco'),
      ]);
    });

    test('a pin the backend never took reports the miss', () async {
      engine = MockHyfaeEngine(
        failures: <String, Map<String, Object?>>{
          'retention.interest.set': <String, Object?>{'message': 'refused'},
        },
      );
      final ProviderContainer container = newContainer();
      addTearDown(container.dispose);
      container.read(pinnedTagsProvider);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(pinnedTagsProvider.notifier)
          .pinTag('myco');
      expect(ok, isFalse);
      expect(container.read(pinnedTagsProvider), isEmpty);
      expect(engine.activeInterests, isEmpty);
      // No half-subscribe: the plan leg must not run for a pin the
      // backend refused.
      expect(engine.noticeSubscriptions, isEmpty);
    });

    test('an unpin that landed while its ladder burned releases the plan',
        () async {
      engine = MockHyfaeEngine(
        activeInterests: <String>['myco'],
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'myco'),
        ],
        failures: <String, Map<String, Object?>>{
          'retention.interest.set': <String, Object?>{'message': 'burned'},
        },
        landThenFail: <String>{'retention.interest.set'},
      );
      final ProviderContainer container = newContainer();
      addTearDown(container.dispose);
      container.read(pinnedTagsProvider);
      await Future<void>.delayed(Duration.zero);
      // The load can complete before a listener would fire (the mock
      // answers within a microtask or two): settle until the backend's
      // rows are visible instead of racing a change listener.
      for (int i = 0;
          i < 50 && container.read(pinnedTagsProvider).isEmpty;
          i++) {
        await Future<void>.delayed(Duration.zero);
      }
      expect(container.read(pinnedTagsProvider), <String>['myco']);

      final bool ok = await container
          .read(pinnedTagsProvider.notifier)
          .unpinTag('myco');
      expect(ok, isTrue);
      expect(container.read(pinnedTagsProvider), isEmpty);
      expect(engine.activeInterests, isEmpty);
      expect(engine.noticeSubscriptions, isEmpty);
    });
  });

  group('TagSuggestionsController', () {
    test('recordUsed keeps most-recent-first, dedupes, and persists', () async {
      final ProviderContainer first = ProviderContainer();
      addTearDown(first.dispose);
      first.read(tagSuggestionsProvider.notifier).recordUsed('mycology');
      first.read(tagSuggestionsProvider.notifier).recordUsed('fermentation');
      first.read(tagSuggestionsProvider.notifier).recordUsed('mycology');
      expect(first.read(tagSuggestionsProvider), <String>[
        'mycology',
        'fermentation',
      ]);

      final ProviderContainer second = ProviderContainer();
      addTearDown(second.dispose);
      final Completer<void> loaded = Completer<void>();
      second.listen<List<String>>(tagSuggestionsProvider, (previous, next) {
        if (next.isNotEmpty && !loaded.isCompleted) loaded.complete();
      }, fireImmediately: false);
      await loaded.future.timeout(const Duration(seconds: 2));
      expect(second.read(tagSuggestionsProvider), <String>[
        'mycology',
        'fermentation',
      ]);
    });
  });
}
