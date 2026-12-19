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

Future<MockHyfaeEngine> _engine({
  required double score,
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
              'trustTag': 'gardening',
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
        ],
      },
      'rating.trustForPerson': {
        'trust': {'gardening': score},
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
      final engine = await _engine(score: 0.8, requests: requests);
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

  test('smart group excludes people below tag trust threshold', () async {
    final requests = <EngineRequest>[];
    final engine = await _engine(score: 0.2, requests: requests);
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final members = await container.read(
      effectiveGroupMembersProvider('gardeners').future,
    );
    expect(members, [explicit]);
  });

  test('tag feed sends the resolved group as backend author filter', () async {
    final requests = <EngineRequest>[];
    final engine = await _engine(score: 0.8, requests: requests);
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
    expect(payload['authors'], [explicit, trusted]);
  });
}
