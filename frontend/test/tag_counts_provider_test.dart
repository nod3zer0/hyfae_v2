import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/tag_counts_provider.dart';
import 'package:frontend/shared/providers/topic_candidates_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test('tag census maps rows, most-used first', () async {
    final engine = MockHyfaeEngine(
      responses: {
        'post.tagCounts': {
          'tags': <Object?>[
            <String, Object?>{
              'tag': 'golang',
              'count': 2,
              'members': <String>['go', 'golang', 'go-news'],
              'displayTag': 'golang',
            },
            <String, Object?>{'tag': 'nostr', 'count': 1},
          ],
        },
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    // autoDispose: hold the subscription for the duration of the await.
    final sub = container.listen(tagCountsProvider(''), (_, _) {});
    addTearDown(sub.close);

    final List<TagCountView> rows = await container.read(
      tagCountsProvider('').future,
    );
    expect(rows, hasLength(2));
    expect(rows.first.tag, 'golang');
    expect(rows.first.count, 2);
    expect(rows.first.exactMembers, <String>['go', 'golang', 'go-news']);
    expect(rows.first.displayTag, 'golang');
    expect(rows.first.merged, isTrue);
    expect(rows.last.tag, 'nostr');
    expect(rows.last.exactMembers, <String>['nostr']);
    expect(rows.last.count, 1);
  });

  test('tag census maps an empty census to an empty list', () async {
    final engine = MockHyfaeEngine(
      responses: {
        'post.tagCounts': {'tags': <Object?>[]},
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    // autoDispose: hold the subscription for the duration of the await.
    final sub = container.listen(tagCountsProvider(''), (_, _) {});
    addTearDown(sub.close);

    final List<TagCountView> rows = await container.read(
      tagCountsProvider('').future,
    );
    expect(rows, isEmpty);
  });

  test('topic candidates map weight and signaler count', () async {
    final engine = MockHyfaeEngine(
      responses: {
        'topic.candidates': {
          'tag': 'golang',
          'candidates': <Object?>[
            <String, Object?>{
              'relay': 'wss://relay.example',
              'weight': 0.75,
              'signalers': <String>['a', 'b'],
            },
          ],
        },
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    // autoDispose: hold the subscription for the duration of the await.
    final sub = container.listen(topicCandidatesProvider('golang'), (_, _) {});
    addTearDown(sub.close);

    final List<TopicCandidateView> rows = await container.read(
      topicCandidatesProvider('golang').future,
    );
    expect(rows, hasLength(1));
    expect(rows.single.relay, 'wss://relay.example');
    expect(rows.single.weight, 0.75);
    expect(rows.single.signalerCount, 2);
  });
}
