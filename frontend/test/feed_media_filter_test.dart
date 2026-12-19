import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/feed_filter_provider.dart';
import 'package:frontend/modules/feed/feed_provider.dart';
import 'package:frontend/modules/feed/tag_feed_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  SharedPreferences.setMockInitialValues({});

  test(
    'media-only place feed keeps neutral rank defaults and sends hasMedia',
    () async {
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: const {
          'post.feed': {'posts': <Object?>[]},
        },
        onSend: requests.add,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      container
          .read(feedFilterProvider.notifier)
          .setFilter(const FeedFilter(mediaOnly: true));
      final subscription = container.listen<FeedState>(
        tagFeedProvider(TagFeedQuery('prague')),
        (_, _) {},
      );
      addTearDown(subscription.close);
      for (var i = 0; i < 20 && requests.isEmpty; i++) {
        await Future<void>.delayed(Duration.zero);
      }
      final feed = requests.firstWhere(
        (request) => request.operation == 'feed',
      );
      final payload = feed.payload is String
          ? jsonDecode(feed.payload as String) as Map<String, dynamic>
          : feed.payload as Map<String, dynamic>;
      expect(payload['tag'], 'prague');
      expect(payload['hasMedia'], true);
      final rank = payload['rank'] as Map<String, dynamic>;
      expect(rank['qualityFloor'], 0.4);
      expect(rank['bodShare'], 0.3);
      expect(rank['agreeSplit'], 0.5);
      expect(rank['window'], 30);
      expect(rank['nearShare'], 0.6);
      expect(rank['widerShare'], 0.25);
      expect(rank['exploreShare'], 0.15);
      expect(rank['exploreSeed'], isA<String>());
    },
  );
}
