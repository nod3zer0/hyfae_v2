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
      // answer never arrived. The outbox keeps the row and retries
      // until the backend's own read confirms the tag — the plan leg
      // rides the flush, so the subscribe completes (pin + plan) once
      // the burst drains, never mid-burst.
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
      expect(ok, isTrue, reason: 'the pin is adopted, not dropped');
      expect(container.read(pinnedTagsProvider), <String>['myco']);
      // The write landed on the fake backend (land-then-fail); the
      // flush's confirmation read sees it and runs the plan leg.
      await container
          .read(pinnedTagsProvider.notifier)
          .debugFlushOutboxForTests();
      expect(engine.activeInterests, <String>['myco']);
      expect(engine.noticeSubscriptions, <Map<String, Object?>>[
        _notice('exact-tag-notice', 'myco'),
      ]);
      // The confirmed pin leaves the outbox: the desired state and the
      // backend agree, nothing left to retry.
      expect(container.read(pinnedTagsProvider), <String>['myco']);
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
      // The outbox adopts the pin: the UI keeps the row while the
      // flush retries. A permanently refusing backend exhausts the
      // budget and resyncs — the UI ends on the backend's truth.
      expect(ok, isTrue, reason: 'the row stays while the flush retries');
      expect(container.read(pinnedTagsProvider), <String>['myco']);
      for (int i = 0; i < 12; i++) {
        await container
            .read(pinnedTagsProvider.notifier)
            .debugFlushOutboxForTests();
      }
      // Exhausted: the resync realigned the UI with the backend, which
      // never took the tag. No half-subscribe either — the plan leg
      // only runs for confirmed pins.
      expect(container.read(pinnedTagsProvider), isEmpty);
      expect(engine.activeInterests, isEmpty);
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
      expect(ok, isTrue, reason: 'the unpin is adopted, not dropped');
      expect(container.read(pinnedTagsProvider), isEmpty);
      // The write landed on the fake backend (land-then-fail) AND the
      // unpin adopted the tag into the outbox: the flush re-writes the
      // list (already correct), the confirmation read sees the drop,
      // and the plan-release leg runs — the unsubscribe completes.
      await container
          .read(pinnedTagsProvider.notifier)
          .debugFlushOutboxForTests();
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
