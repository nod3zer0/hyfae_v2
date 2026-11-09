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
