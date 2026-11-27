// The objects feature's feed tailoring: object trend cards ride the
// same interleave cadence cursor as the tag activity cards — tags
// first, objects after, the same eligibility (>= 2 held posts, not
// subscribed, not blocked) — and never masquerade as posts.
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/feed_interleave.dart';
import 'package:frontend/modules/twitter/feed_tuning_provider.dart';
import 'package:frontend/modules/twitter/trending_objects_provider.dart';
import 'package:frontend/modules/twitter/trending_tags_provider.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

Post _post(String id) {
  return Post(
    id: id,
    author: Profile(pubkey: 'pk$id', nickname: 'author$id'),
    content: 'content $id',
    timestamp: DateTime.now(),
  );
}

TrendingObjectView _object(String kind, String value, int count,
        {bool blocked = false}) =>
    TrendingObjectView(
      ref: ObjectRef(kind: kind, value: value),
      count: count,
      blocked: blocked,
    );

void main() {
  group('interleaveFeedItems objects', () {
    test('object cards land in the same cadence slots, after tag cards',
        () {
      final List<Post> posts = List<Post>.generate(
        12,
        (int i) => _post('p$i'),
      );
      final List<FeedEntry> items = interleaveFeedItems(
        posts: posts,
        trending: <TrendingTagView>[
          const TrendingTagView(tag: 'alpha', count: 5),
        ],
        subscribed: const <String>{},
        blocked: const <String>{},
        prompt: const FeedTuningPrompt(
          kind: FeedTuningKind.subscribe,
          tag: 'alpha',
        ),
        objects: <TrendingObjectView>[
          _object('url', 'https://example.com/a', 4),
          _object('sha256', 'beef' * 16, 3),
        ],
      );

      // 12 posts + 2 activity rows (tags first, objects after) + 1
      // prompt — the objects never add slots, they fill the same
      // cadence the tag cards own. Positions: the prompt sits after
      // the third post, so the first cadence slot lands at list
      // index 7 (after the sixth post) and the second at 14.
      expect(items.length, 15);
      expect(items[7], isA<FeedActivityEntry>());
      expect(items[14], isA<FeedObjectEntry>());
      final FeedObjectEntry objectEntry = items[14] as FeedObjectEntry;
      expect(objectEntry.active.ref, const ObjectRef(
        kind: 'url',
        value: 'https://example.com/a',
      ));
    });

    test('a subscribed or blocked object never gets a card', () {
      final List<Post> posts = List<Post>.generate(
        12,
        (int i) => _post('p$i'),
      );
      final List<FeedEntry> items = interleaveFeedItems(
        posts: posts,
        trending: const <TrendingTagView>[],
        subscribed: const <String>{},
        blocked: const <String>{},
        objects: <TrendingObjectView>[
          _object('url', 'https://subscribed.example/a', 4),
          _object('url', 'https://blocked.example/b', 4, blocked: true),
          _object('url', 'https://quiet.example/c', 1),
          _object('url', 'https://eligible.example/d', 3),
        ],
        subscribedObjects: <ObjectRef>{
          const ObjectRef(
            kind: 'url',
            value: 'https://subscribed.example/a',
          ),
        },
      );
      final List<FeedObjectEntry> cards = items
          .whereType<FeedObjectEntry>()
          .toList(growable: false);
      expect(cards.length, 1);
      expect(
        cards.single.active.ref,
        const ObjectRef(kind: 'url', value: 'https://eligible.example/d'),
      );
    });
  });
}
