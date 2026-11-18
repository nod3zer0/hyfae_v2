import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/profile/expertise_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test(
    'expertise aggregates the viewer ratings per tag, count-ordered',
    () async {
      final engine = MockHyfaeEngine(
        responses: {
          'rating.history': {
            'ratings': <Object?>[
              <String, Object?>{
                'postId': 'p1',
                'authorPubkey': 'b' * 64,
                'agreement': 0.5,
                'quality': 0.8,
                'createdAt': 1770000001,
                'excerpt': 'a',
                'tags': <String>['golang', 'nostr'],
              },
              <String, Object?>{
                'postId': 'p2',
                'authorPubkey': 'b' * 64,
                'agreement': 0.0,
                'quality': 0.4,
                'createdAt': 1770000002,
                'excerpt': 'b',
                'tags': <String>['golang'],
              },
            ],
          },
          // The per-tag trust enrichment (trust-surfacing ticket 01): the
          // engine reports only the tags it has materialised scores for —
          // rust here stays absent, never zero.
          'rating.trustForPerson': {
            'trust': <String, Object?>{'golang': 0.7, 'nostr': 0.9},
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      final sub = container.listen(expertiseProvider('b' * 64), (_, _) {});
      addTearDown(sub.close);

      final List<ExpertiseView> rows = await container.read(
        expertiseProvider('b' * 64).future,
      );
      expect(rows, hasLength(2));
      // golang: two ratings (0.8, 0.4) -> 0.6 mean, count 2 — listed first.
      expect(rows.first.tag, 'golang');
      expect(rows.first.avgQuality, closeTo(0.6, 1e-9));
      expect(rows.first.count, 2);
      // nostr: one rating (0.8) -> 0.8, count 1.
      expect(rows.last.tag, 'nostr');
      expect(rows.last.avgQuality, 0.8);
      expect(rows.last.count, 1);
      // The trust enrichment rides along — the radar's spokes.
      expect(rows.first.trust, 0.7);
      expect(rows.last.trust, 0.9);
    },
  );

  test('an unrated author reads as empty, not zero', () async {
    final engine = MockHyfaeEngine(
      responses: {
        'rating.history': {'ratings': <Object?>[]},
        // A failed trust fetch degrades to no radar, not a broken cloud.
        'rating.trustForPerson': <String, Object?>{
          'trust': <String, Object?>{},
        },
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final sub = container.listen(expertiseProvider('c' * 64), (_, _) {});
    addTearDown(sub.close);

    final List<ExpertiseView> rows = await container.read(
      expertiseProvider('c' * 64).future,
    );
    expect(rows, isEmpty);
  });

  test(
    'a failed trust fetch degrades to no spokes, not a broken cloud',
    () async {
      // No 'rating.trustForPerson' response registered: the mock engine
      // answers with a bare ack, sendQuery throws — the cloud must still
      // render from history alone (trust null on every row).
      final engine = MockHyfaeEngine(
        responses: {
          'rating.history': {
            'ratings': <Object?>[
              <String, Object?>{
                'postId': 'p1',
                'authorPubkey': 'b' * 64,
                'agreement': 0.5,
                'quality': 0.8,
                'createdAt': 1770000001,
                'excerpt': 'a',
                'tags': <String>['golang'],
              },
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      final sub = container.listen(expertiseProvider('b' * 64), (_, _) {});
      addTearDown(sub.close);

      final List<ExpertiseView> rows = await container.read(
        expertiseProvider('b' * 64).future,
      );
      expect(rows, hasLength(1));
      expect(rows.single.tag, 'golang');
      expect(rows.single.trust, isNull);
    },
  );
}
