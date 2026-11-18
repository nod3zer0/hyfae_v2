import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/suggest_tags_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:frontend/shared/engine_provider.dart';

void main() {
  // Real debounce is 400ms; tests shrink it so the settle wait is
  // trivially short but still ordering-meaningful.
  TagSuggestController.debounce = const Duration(milliseconds: 1);

  group('TagSuggestController', () {
    test(
      'suggestions ride a post.suggestTags query with content and tags',
      () async {
        final List<EngineRequest> sent = [];
        final engine = MockHyfaeEngine(
          onSend: sent.add,
          responses: const {
            'post.suggestTags': <String, Object?>{
              'suggestions': [
                {'tag': 'mycology', 'score': 2.5},
                {'tag': 'foraging', 'score': 1.25},
              ],
            },
          },
        );
        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(engine)],
        );
        addTearDown(container.dispose);

        final suggest = container.read(tagSuggestProvider.notifier);
        await suggest.suggest('  mushroom hunting notes  ', const ['foraging']);
        await Future<void>.delayed(const Duration(milliseconds: 50));

        final payload = sent.single.payload;
        expect(payload['content'], 'mushroom hunting notes');
        expect(payload['tags'], const ['foraging']);
        expect(payload['limit'], 6);
        // The selected tag rides the request as the op's exclusion
        // list; the answer honors it, so only the unselected one lands.
        expect(container.read(tagSuggestProvider), const ['mycology']);
      },
    );

    test('rapid re-suggests debounce to one request', () async {
      final List<EngineRequest> sent = [];
      final engine = MockHyfaeEngine(
        onSend: sent.add,
        responses: const {
          'post.suggestTags': <String, Object?>{'suggestions': <Object>[]},
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final suggest = container.read(tagSuggestProvider.notifier);
      // All three land within the debounce window (no awaits between
      // them — the test's own settling happens only afterwards).
      suggest.suggest('m', const []);
      suggest.suggest('mu', const []);
      suggest.suggest('mus', const []);
      await Future<void>.delayed(const Duration(milliseconds: 50));
      expect(sent, hasLength(1));
      // The last content wins.
      expect(sent.single.payload['content'], 'mus');
    });

    test('selected tags are filtered client-side', () async {
      final engine = MockHyfaeEngine(
        responses: const {
          'post.suggestTags': <String, Object?>{
            'suggestions': [
              {'tag': 'mycology', 'score': 2.5},
              {'tag': 'foraging', 'score': 1.25},
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      // The user added mycology while the request was in flight — the
      // op's exclusion rode the older tag list.
      final suggest = container.read(tagSuggestProvider.notifier);
      suggest.suggest('mushroom', const []);
      suggest.accepted('mycology');
      await Future<void>.delayed(const Duration(milliseconds: 50));

      expect(container.read(tagSuggestProvider), const ['foraging']);
    });

    test('error or empty answer clears to nothing', () async {
      final engine = MockHyfaeEngine(
        failures: const {
          'post.suggestTags': <String, Object?>{'message': 'boom'},
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final suggest = container.read(tagSuggestProvider.notifier);
      suggest.suggest('anything', const []);
      await Future<void>.delayed(const Duration(milliseconds: 50));
      expect(container.read(tagSuggestProvider), isEmpty);
    });

    test('empty content does not ask the engine', () async {
      final List<EngineRequest> sent = [];
      final engine = MockHyfaeEngine(onSend: sent.add);
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final suggest = container.read(tagSuggestProvider.notifier);
      await suggest.suggest('   ', const []);
      await Future<void>.delayed(const Duration(milliseconds: 50));
      expect(sent, isEmpty);
      expect(container.read(tagSuggestProvider), isEmpty);
    });
  });
}
