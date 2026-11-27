import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/twitter_feed_provider.dart';
import 'package:frontend/modules/twitter/twitter_object_feed_provider.dart';
import 'package:frontend/modules/twitter/trending_objects_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// The objects feature's frontend wire shape: the object feed request
/// carries the object ref (kind + value) and NO rank block and NO
/// widen flag — the object slice is a recency read, honestly local,
/// and the request says so.
void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  SharedPreferences.setMockInitialValues(<String, Object>{});

  test('the object feed request carries the ref, no rank, no widen',
      () async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: const <String, Map<String, Object?>>{
        'post.feed': <String, Object?>{'posts': <Object?>[]},
      },
      onSend: requests.add,
    );
    final ProviderContainer container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final ProviderSubscription<TwitterFeedState> s = container.listen(
      twitterObjectFeedProvider(
        const ObjectRef(kind: 'url', value: 'https://example.com/a'),
      ),
      (_, _) {},
    );
    addTearDown(s.close);

    for (int i = 0; i < 20 && requests.isEmpty; i++) {
      await Future<void>.delayed(Duration.zero);
    }

    final EngineRequest feed = requests.firstWhere(
      (EngineRequest r) =>
          r.module == BackendEndpoints.postModule &&
          r.operation == BackendEndpoints.twitterFeedGet,
    );
    final dynamic payload = feed.payload is String
        ? jsonDecode(feed.payload as String)
        : feed.payload;
    expect(payload['objects'], isA<List<dynamic>>());
    final List<dynamic> objects = payload['objects'] as List<dynamic>;
    expect(objects, hasLength(1));
    expect(objects.single['kind'], 'url');
    expect(
      objects.single['value'],
      'https://example.com/a',
    );
    expect(payload.containsKey('rank'), isFalse,
        reason: 'the object slice is a recency read, never composed');
    expect(payload.containsKey('widen'), isFalse,
        reason: 'no object-scoped relay query exists; the slice is local');
  });
}
