import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/feed_filter_provider.dart';
import 'package:frontend/modules/twitter/twitter_feed_provider.dart';
import 'package:frontend/modules/twitter/twitter_tag_feed_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// main-functions ticket 04, frontend wire shape: the tag feed
/// request rides the builder's rank block — the dials' current
/// composition params — and a dial move re-requests (live composition
/// cannot be honored by resorting a fixed batch).
void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  SharedPreferences.setMockInitialValues(<String, Object>{});

  test('the tag feed request carries the rank block for non-neutral dials',
      () async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: const <String, Map<String, Object?>>{
        'post.feed': <String, Object?>{'posts': <Object?>[]},
      },
      onSend: requests.add,
    );
    final ProviderContainer container = ProviderContainer(overrides: [
      engineProvider.overrideWithValue(engine),
    ]);
    addTearDown(container.dispose);

    // Non-neutral dials BEFORE the provider builds, so even the first
    // request carries them.
    final ProviderContainer sub = container;
    sub.read(feedFilterProvider.notifier).setFilter(
        const FeedFilter(quality: 0.9, agreement: 0.6, trust: 0.7, recency: 1.0));

    final ProviderSubscription<TwitterFeedState> s =
        container.listen(twitterTagFeedProvider('golang'), (_, _) {});
    addTearDown(s.close);

    // Let the build's async request land.
    for (int i = 0; i < 20 && requests.isEmpty; i++) {
      await Future<void>.delayed(Duration.zero);
    }

    final EngineRequest feed = requests.firstWhere(
        (EngineRequest r) =>
            r.module == BackendEndpoints.postModule &&
            r.operation == BackendEndpoints.twitterFeedGet);
    final dynamic payload = feed.payload is String
        ? jsonDecode(feed.payload as String)
        : feed.payload;
    expect(payload['tag'], 'golang');
    final Map<String, dynamic> rank = payload['rank'] as Map<String, dynamic>;
    expect(rank['qualityFloor'], 0.9);
    expect(rank['bodShare'], 0.7);
    expect(rank['agreeSplit'], 0.6);
    expect(rank['window'], 60);
  });

  test('a neutral filter sends no rank block - the backend defaults compose',
      () async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: const <String, Map<String, Object?>>{
        'post.feed': <String, Object?>{'posts': <Object?>[]},
      },
      onSend: requests.add,
    );
    final ProviderContainer container = ProviderContainer(overrides: [
      engineProvider.overrideWithValue(engine),
    ]);
    addTearDown(container.dispose);

    final ProviderSubscription<TwitterFeedState> s =
        container.listen(twitterTagFeedProvider('golang'), (_, _) {});
    addTearDown(s.close);

    for (int i = 0; i < 20 && requests.isEmpty; i++) {
      await Future<void>.delayed(Duration.zero);
    }

    final EngineRequest feed = requests.firstWhere(
        (EngineRequest r) =>
            r.module == BackendEndpoints.postModule &&
            r.operation == BackendEndpoints.twitterFeedGet);
    final dynamic payload = feed.payload is String
        ? jsonDecode(feed.payload as String)
        : feed.payload;
    // Neutral sends NO rank block: the backend still composes (the
    // tag feed's default experience), with its own defaults.
    expect(payload.containsKey('rank'), isFalse,
        reason: 'neutral dials must omit the rank overrides');
  });

  test('a dial move re-requests the tag feed with the new composition',
      () async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: const <String, Map<String, Object?>>{
        'post.feed': <String, Object?>{'posts': <Object?>[]},
      },
      onSend: requests.add,
    );
    final ProviderContainer container = ProviderContainer(overrides: [
      engineProvider.overrideWithValue(engine),
    ]);
    addTearDown(container.dispose);

    final ProviderSubscription<TwitterFeedState> s =
        container.listen(twitterTagFeedProvider('golang'), (_, _) {});
    addTearDown(s.close);

    for (int i = 0; i < 20 && requests.isEmpty; i++) {
      await Future<void>.delayed(Duration.zero);
    }
    final int before = requests
        .where((EngineRequest r) =>
            r.module == BackendEndpoints.postModule &&
            r.operation == BackendEndpoints.twitterFeedGet)
        .length;
    expect(before, 1);

    container.read(feedFilterProvider.notifier).setFilter(
        const FeedFilter(quality: 0.9, agreement: 0.5, trust: 0.5, recency: 0.5));
    for (int i = 0; i < 20; i++) {
      await Future<void>.delayed(Duration.zero);
    }

    final List<EngineRequest> feeds = requests
        .where((EngineRequest r) =>
            r.module == BackendEndpoints.postModule &&
            r.operation == BackendEndpoints.twitterFeedGet)
        .toList();
    expect(feeds.length, 2,
        reason: 'a dial move must re-request the tag feed');
    final dynamic payload = feeds.last.payload is String
        ? jsonDecode(feeds.last.payload as String)
        : feeds.last.payload;
    expect((payload['rank'] as Map<String, dynamic>)['qualityFloor'], 0.9);
  });
}
