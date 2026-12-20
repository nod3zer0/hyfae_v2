import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/circles/circle_providers.dart';
import 'package:frontend/modules/feed/tag_feed_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

const explicit =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const trusted =
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const untrusted =
    'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';

Future<MockHyfaeEngine> _engine({
  required Map<String, double> scores,
  required List<EngineRequest> requests,
}) async {
  final engine = MockHyfaeEngine(
    responses: {
      'sync.list': {
        'records': [
          {
            'recordId': 'gardeners',
            'revision': 1,
            'deleted': false,
            'createdAt': 1,
            'payload': {
              'name': 'Gardeners',
              'members': [explicit],
              'trustTags': ['gardening', 'bees'],
              'minimumTrust': 0.5,
            },
          },
        ],
        'conflicts': <Object>[],
      },
      'rendezvous.people.activeInTag': {
        'people': [
          {
            'pubkey': trusted,
            'name': 'Trusted gardener',
            'avatarUrl': '',
            'score': 1,
            'serves': false,
            'lastSeen': 1,
          },
          {
            'pubkey': untrusted,
            'name': 'Untrusted person',
            'avatarUrl': '',
            'score': 1,
            'serves': false,
            'lastSeen': 1,
          },
        ],
      },
      // Every trust read answers the same per-tag scores; union
      // semantics are what separates admission from exclusion.
      'rating.trustForPerson': {
        'trust': {for (final entry in scores.entries) entry.key: entry.value},
      },
      'post.feed': {'posts': <Object>[]},
    },
    onSend: requests.add,
  );
  await engine.initialize();
  addTearDown(engine.shutdown);
  return engine;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  SharedPreferences.setMockInitialValues({});

  test(
    'smart group unions explicit members with people above tag trust',
    () async {
      final requests = <EngineRequest>[];
      final engine = await _engine(
        scores: {'gardening': 0.8, 'bees': 0.2},
        requests: requests,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      final members = await container.read(
        effectiveGroupMembersProvider('gardeners').future,
      );
      expect(members, containsAll([explicit, trusted]));
    },
  );

  test(
    'any one tag clearing the threshold admits (union, not average)',
    () async {
      final requests = <EngineRequest>[];
      // Averaging 0.8 and 0.2 lands at 0.5, exactly at the threshold;
      // union semantics must not depend on that — the person is in on
      // the strength of the single tag score alone.
      final engine = await _engine(
        scores: {'gardening': 0.8, 'bees': 0.2},
        requests: requests,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      final members = await container.read(
        effectiveGroupMembersProvider('gardeners').future,
      );
      expect(members, contains(trusted));
      // And the trust read carried BOTH selected tags at once.
      final trustCall = requests.firstWhere(
        (r) => r.module == 'rating' && r.operation == 'trustForPerson',
      );
      expect(trustCall.payload['tags'], ['gardening', 'bees']);
    },
  );

  test('smart group excludes people below every tag threshold', () async {
    final requests = <EngineRequest>[];
    final engine = await _engine(
      scores: {'gardening': 0.2, 'bees': 0.2},
      requests: requests,
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final members = await container.read(
      effectiveGroupMembersProvider('gardeners').future,
    );
    // Only the explicit member survives; explicit members are kept
    // regardless of any trust score.
    expect(members, [explicit]);
  });

  test('candidates are fetched per selected tag and deduped', () async {
    final requests = <EngineRequest>[];
    final engine = await _engine(
      scores: {'gardening': 0.8, 'bees': 0.2},
      requests: requests,
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    await container.read(effectiveGroupMembersProvider('gardeners').future);
    final tagReads = requests
        .where(
          (r) =>
              r.module == 'rendezvous' && r.operation == 'people.activeInTag',
        )
        .toList(growable: false);
    // One candidate read per selected tag.
    expect(
      tagReads.map((r) => r.payload['tag']),
      containsAll(['gardening', 'bees']),
    );
    // A single trust read per deduped candidate, despite both tags
    // listing the same people.
    final trustCalls = requests
        .where((r) => r.module == 'rating' && r.operation == 'trustForPerson')
        .toList(growable: false);
    expect(trustCalls.length, 2);
    expect(
      trustCalls.map((r) => r.payload['person']),
      containsAll([trusted, untrusted]),
    );
  });

  test('tag feed sends the resolved group as backend author filter', () async {
    final requests = <EngineRequest>[];
    final engine = await _engine(
      scores: {'gardening': 0.8, 'bees': 0.2},
      requests: requests,
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final sub = container.listen(
      tagFeedProvider(
        const TagFeedQuery('gardening', authors: [explicit, trusted]),
      ),
      (_, _) {},
    );
    addTearDown(sub.close);
    for (var i = 0; i < 20; i++) {
      await Future<void>.delayed(Duration.zero);
    }
    final feed = requests.firstWhere(
      (r) => r.module == 'post' && r.operation == 'feed',
    );
    final payload = feed.payload is String
        ? jsonDecode(feed.payload as String)
        : feed.payload;
    expect(payload['tag'], 'gardening');
    expect(payload['authors'], containsAll([explicit, trusted]));
  });
}
