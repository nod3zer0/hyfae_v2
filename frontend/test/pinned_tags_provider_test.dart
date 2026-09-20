import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/shared/providers/topic_provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  group('PinnedTagsController', () {
    test('pin/unpin persist across a restart (new container, no engine)', () async {
      // Pinned tags are a personal-view preference in device-local storage
      // (ticket 29's recorded decision) — no engine, no core.config.
      final first = ProviderContainer();
      addTearDown(first.dispose);

      await first.read(pinnedTagsProvider.notifier).pinTag('mycology');
      await first.read(pinnedTagsProvider.notifier).pinTag('fermentation');
      await first.read(pinnedTagsProvider.notifier).unpinTag('mycology');
      expect(first.read(pinnedTagsProvider), <String>['fermentation']);

      // A fresh container simulates a relaunch (the provider re-reads
      // SharedPreferences).
      final second = ProviderContainer();
      addTearDown(second.dispose);
      final loaded = Completer<void>();
      second.listen<List<String>>(pinnedTagsProvider, (prev, next) {
        if (next.isNotEmpty) loaded.complete();
      }, fireImmediately: false);
      await loaded.future.timeout(const Duration(seconds: 2));
      expect(second.read(pinnedTagsProvider), <String>['fermentation']);
    });

    test('pinning the same tag twice is a no-op', () async {
      final container = ProviderContainer();
      addTearDown(container.dispose);

      await container.read(pinnedTagsProvider.notifier).pinTag('mycology');
      await container.read(pinnedTagsProvider.notifier).pinTag('mycology');
      expect(container.read(pinnedTagsProvider), <String>['mycology']);
    });
  });

  group('TagSuggestionsController', () {
    test('recordUsed keeps most-recent-first, dedupes, and persists', () async {
      final first = ProviderContainer();
      addTearDown(first.dispose);

      await first.read(tagSuggestionsProvider.notifier).recordUsed('mycology');
      await first.read(tagSuggestionsProvider.notifier).recordUsed('fermentation');
      await first.read(tagSuggestionsProvider.notifier).recordUsed('mycology');
      // Most-recent-first: mycology was used last.
      expect(first.read(tagSuggestionsProvider),
          <String>['mycology', 'fermentation']);

      // Persists across a relaunch.
      final second = ProviderContainer();
      addTearDown(second.dispose);
      final loaded = Completer<void>();
      second.listen<List<String>>(tagSuggestionsProvider, (prev, next) {
        if (next.isNotEmpty) loaded.complete();
      });
      await loaded.future.timeout(const Duration(seconds: 2));
      expect(second.read(tagSuggestionsProvider),
          containsAll(<String>['mycology', 'fermentation']));
    });

    test('recordUsed normalizes and ignores empty input', () async {
      final container = ProviderContainer();
      addTearDown(container.dispose);

      await container.read(tagSuggestionsProvider.notifier).recordUsed('  Mycology  ');
      await container.read(tagSuggestionsProvider.notifier).recordUsed('   ');
      expect(container.read(tagSuggestionsProvider), <String>['mycology']);
    });
  });
}
