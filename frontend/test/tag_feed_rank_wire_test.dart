import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/feed/feed_filter_provider.dart';
import 'package:frontend/modules/feed/feed_provider.dart';
import 'package:frontend/modules/feed/tag_feed_provider.dart';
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

  test(
    'the tag feed request carries the rank block for non-neutral dials',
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

      // Non-neutral dials BEFORE the provider builds, so even the first
      // request carries them.
      final ProviderContainer sub = container;
      sub
          .read(feedFilterProvider.notifier)
          .setFilter(
            const FeedFilter(
              quality: 0.9,
              agreement: 0.6,
              trust: 0.7,
              recency: 1.0,
            ),
          );

      final ProviderSubscription<FeedState> s = container.listen(
        tagFeedProvider(TagFeedQuery('golang')),
        (_, _) {},
      );
      addTearDown(s.close);

      // Let the build's async request land.
      for (int i = 0; i < 20 && requests.isEmpty; i++) {
        await Future<void>.delayed(Duration.zero);
      }

      final EngineRequest feed = requests.firstWhere(
        (EngineRequest r) =>
            r.module == BackendEndpoints.postModule &&
            r.operation == BackendEndpoints.postFeedGet,
      );
      final dynamic payload = feed.payload is String
          ? jsonDecode(feed.payload as String)
          : feed.payload;
      expect(payload['tag'], 'golang');
      final Map<String, dynamic> rank = payload['rank'] as Map<String, dynamic>;
      expect(rank['qualityFloor'], 0.9);
      expect(rank['bodShare'], 0.7);
      expect(rank['agreeSplit'], 0.6);
      expect(rank['window'], 60);
    },
  );

  test(
    'a neutral filter sends the backend defaults as the rank block',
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

      final ProviderSubscription<FeedState> s = container.listen(
        tagFeedProvider(TagFeedQuery('golang')),
        (_, _) {},
      );
      addTearDown(s.close);

      for (int i = 0; i < 20 && requests.isEmpty; i++) {
        await Future<void>.delayed(Duration.zero);
      }

      final EngineRequest feed = requests.firstWhere(
        (EngineRequest r) =>
            r.module == BackendEndpoints.postModule &&
            r.operation == BackendEndpoints.postFeedGet,
      );
      final dynamic payload = feed.payload is String
          ? jsonDecode(feed.payload as String)
          : feed.payload;
      // Neutral sends the defaults it means, EXPLICITLY: the empty
      // block this test once pinned read as rank==nil on the backend
      // and degraded the feed to recency — the bug the user reported
      // ("Rank by trust disabled in most feeds most of the time").
      // Neutral is the default composition: floor 0.4, BoD 0.3, even
      // split, window 30.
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

  test(
    'a dial move re-requests the tag feed with the new composition',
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

      final ProviderSubscription<FeedState> s = container.listen(
        tagFeedProvider(TagFeedQuery('golang')),
        (_, _) {},
      );
      addTearDown(s.close);

      for (int i = 0; i < 20 && requests.isEmpty; i++) {
        await Future<void>.delayed(Duration.zero);
      }
      final int before = requests
          .where(
            (EngineRequest r) =>
                r.module == BackendEndpoints.postModule &&
                r.operation == BackendEndpoints.postFeedGet,
          )
          .length;
      expect(before, 1);

      container
          .read(feedFilterProvider.notifier)
          .setFilter(
            const FeedFilter(
              quality: 0.9,
              agreement: 0.5,
              trust: 0.5,
              recency: 0.5,
            ),
          );
      // The re-request is debounced (a slider fires onChanged on every
      // drag frame; one gesture used to open dozens of concurrent relay
      // REQs until relays answered 'too many concurrent REQs'): wait
      // past the 300ms settle window before counting.
      await Future<void>.delayed(const Duration(milliseconds: 400));
      for (int i = 0; i < 20; i++) {
        await Future<void>.delayed(Duration.zero);
      }

      final List<EngineRequest> feeds = requests
          .where(
            (EngineRequest r) =>
                r.module == BackendEndpoints.postModule &&
                r.operation == BackendEndpoints.postFeedGet,
          )
          .toList();
      expect(
        feeds.length,
        2,
        reason: 'a dial move must re-request the tag feed (after the debounce)',
      );
      final dynamic payload = feeds.last.payload is String
          ? jsonDecode(feeds.last.payload as String)
          : feeds.last.payload;
      expect((payload['rank'] as Map<String, dynamic>)['qualityFloor'], 0.9);
    },
  );

  test('rapid dial moves debounced into one re-request', () async {
    // The relay-flood regression: sliders fire onChanged on every drag
    // frame, and each post.feed on a cold tag opens WSS REQs to the
    // relays — one drag gesture used to open dozens of concurrent
    // REQs until nos.lol answered 'too many concurrent REQs'. The
    // re-request must fire once per settled gesture, not per frame.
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

    final ProviderSubscription<FeedState> s = container.listen(
      tagFeedProvider(TagFeedQuery('golang')),
      (_, _) {},
    );
    addTearDown(s.close);

    for (int i = 0; i < 20 && requests.isEmpty; i++) {
      await Future<void>.delayed(Duration.zero);
    }

    // A burst of dial moves, one per 'frame' — none of these may hit
    // the network until the gesture settles.
    for (final double q in <double>[0.55, 0.6, 0.65, 0.7, 0.75, 0.8]) {
      container
          .read(feedFilterProvider.notifier)
          .setFilter(
            FeedFilter(quality: q, agreement: 0.5, trust: 0.5, recency: 0.5),
          );
      await Future<void>.delayed(const Duration(milliseconds: 50));
    }

    int feedsDuringGesture = requests
        .where(
          (EngineRequest r) =>
              r.module == BackendEndpoints.postModule &&
              r.operation == BackendEndpoints.postFeedGet,
        )
        .length;
    expect(
      feedsDuringGesture,
      1,
      reason: 'only the initial request; the drag frames fire nothing',
    );

    // Gesture settled: exactly one re-request, carrying the final
    // dial position.
    await Future<void>.delayed(const Duration(milliseconds: 400));
    final List<EngineRequest> feeds = requests
        .where(
          (EngineRequest r) =>
              r.module == BackendEndpoints.postModule &&
              r.operation == BackendEndpoints.postFeedGet,
        )
        .toList();
    expect(feeds.length, 2, reason: 'one re-request after the settle');
    final dynamic payload = feeds.last.payload is String
        ? jsonDecode(feeds.last.payload as String)
        : feeds.last.payload;
    expect((payload['rank'] as Map<String, dynamic>)['qualityFloor'], 0.8);
    // The debounced re-request never carries the reopen flag — a
    // composition change alone must not force the network widen.
    expect(payload.containsKey('widen'), isFalse);
  });

  test(
    'reopening a tag (provider rebuild) requests with widen: true',
    () async {
      // The user's Facebook-refresh gesture: re-entering a tag slice
      // rebuilds the autoDispose provider, and that build-time request
      // carries the widen flag — the backend re-consults the relays for
      // the newest posts even when the local feed is fresh.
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

      final ProviderSubscription<FeedState> s = container.listen(
        tagFeedProvider(TagFeedQuery('golang')),
        (_, _) {},
      );
      addTearDown(s.close);

      for (int i = 0; i < 20 && requests.isEmpty; i++) {
        await Future<void>.delayed(Duration.zero);
      }

      // The surface-following leg's stand command rides the same open
      // (net module), so the feed read is selected by module+operation.
      final List<EngineRequest> firstFeeds = requests
          .where(
            (EngineRequest r) =>
                r.module == BackendEndpoints.postModule &&
                r.operation == BackendEndpoints.postFeedGet,
          )
          .toList();
      final dynamic payload = firstFeeds.first.payload is String
          ? jsonDecode(firstFeeds.first.payload as String)
          : firstFeeds.first.payload;
      expect(
        payload['widen'],
        isTrue,
        reason: 'the open/reopen request forces the network widen',
      );

      // A navigation-style invalidation rebuilds the provider inside the
      // throttle window, so this reopen must not spend another network ask.
      container.invalidate(tagFeedProvider(TagFeedQuery('golang')));
      for (int i = 0; i < 20; i++) {
        await Future<void>.delayed(Duration.zero);
      }
      final List<EngineRequest> feeds = requests
          .where(
            (EngineRequest r) =>
                r.module == BackendEndpoints.postModule &&
                r.operation == BackendEndpoints.postFeedGet,
          )
          .toList();
      expect(feeds, hasLength(2));
      final dynamic again = feeds.last.payload is String
          ? jsonDecode(feeds.last.payload as String)
          : feeds.last.payload;
      expect(
        again['widen'],
        isNull,
        reason:
            'an immediate reopen does not re-consult: the widen throttle '
            'keeps the responders discovery-emission budget for the want '
            'that carries the actual catch-up (the offline-window '
            'comments), instead of spending it on one want per slice '
            're-entry',
      );

      await container
          .read(tagFeedProvider(TagFeedQuery('golang')).notifier)
          .refreshFromNetwork();
      final forced = requests
          .where(
            (r) =>
                r.module == BackendEndpoints.postModule &&
                r.operation == BackendEndpoints.postFeedGet,
          )
          .toList();
      expect(forced, hasLength(3));
      final forcedPayload = forced.last.payload is String
          ? jsonDecode(forced.last.payload as String)
          : forced.last.payload;
      expect(
        forcedPayload['widen'],
        isTrue,
        reason: 'an explicit pull or button always forces the network refresh',
      );
    },
  );

  test(
    'tag feed merges calendar events through the shared controller',
    () async {
      final List<EngineRequest> requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: const <String, Map<String, Object?>>{
          'post.feed': <String, Object?>{'posts': <Object?>[]},
          'calendar.feed': <String, Object?>{
            'events': <Object?>[
              <String, Object?>{
                'id': 'event-golang',
                'author': 'organizer',
                'd': 'golang-meetup',
                'coordinate': '31923:organizer:golang-meetup',
                'title': 'Golang meetup',
                'description': 'Calendar in the tag feed',
                'start': 1800000000,
                'createdAt': 1700000000,
                'tags': <String>['golang'],
              },
            ],
          },
        },
        onSend: requests.add,
      );
      final ProviderContainer container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      final ProviderSubscription<FeedState> sub = container.listen(
        tagFeedProvider(TagFeedQuery('golang')),
        (_, _) {},
      );
      addTearDown(sub.close);

      for (var i = 0; i < 100; i++) {
        if (container
            .read(tagFeedProvider(TagFeedQuery('golang')))
            .events
            .isNotEmpty) {
          break;
        }
        await Future<void>.delayed(const Duration(milliseconds: 10));
      }
      final FeedState state = container.read(
        tagFeedProvider(TagFeedQuery('golang')),
      );
      expect(state.events.map((event) => event.id), ['event-golang']);
      final EngineRequest calendar = requests.firstWhere(
        (request) =>
            request.module == BackendEndpoints.calendarModule &&
            request.operation == BackendEndpoints.calendarFeed,
      );
      expect(calendar.payload['tags'], ['golang']);
      final EngineRequest surface = requests.firstWhere(
        (request) => request.operation == BackendEndpoints.netSurfaceStand,
      );
      expect(surface.payload['kinds'], [1, 31923]);
    },
  );
}
