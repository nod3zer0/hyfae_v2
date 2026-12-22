import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/feed_provider.dart';
import 'package:frontend/modules/feed/home_feed_provider.dart';
import 'package:frontend/modules/feed/trending_objects_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/models/local_event.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

/// Home is the union surface: posts from followed people plus posts
/// carrying subscribed tags, deduplicated by note id and newest first.
/// This test exercises the provider's request merging without the
/// widget tree.
void main() {
  test('deleted events are purged from every cached home revision', () {
    final deleted = LocalEvent.fromJson(const {
      'id': 'latest',
      'coordinate': '31923:self:deleted',
    });
    final stale = LocalEvent.fromJson(const {
      'id': 'older',
      'coordinate': '31923:self:deleted',
    });
    final other = LocalEvent.fromJson(const {
      'id': 'other',
      'coordinate': '31923:self:other',
    });
    const key = HomeFeedKey(<String>['deletion-test'], <ObjectRef>[]);
    feedPageCache['deletion-test'] = FeedState(events: [deleted, stale, other]);
    homeUnionPageCache[key] = FeedState(events: [deleted, stale, other]);
    addTearDown(() {
      feedPageCache.remove('deletion-test');
      homeUnionPageCache.remove(key);
    });

    removeDeletedEventFromFeedCaches(deleted);

    expect(feedPageCache['deletion-test']!.events, [other]);
    expect(homeUnionPageCache[key]!.events, [other]);
  });

  test(
    'home unions follows and subscribed tags, deduplicating posts',
    () async {
      final engine = _HomeEngine(
        followed: <String>['followed-author'],
        tagPosts: <String>['tag-only', 'overlap'],
        authorPosts: <String>['follow-only', 'overlap'],
      );
      final container = ProviderContainer(
        overrides: <Override>[engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final sub = container.listen(
        homeFeedProvider(
          HomeFeedKey(<String>['home-tag'], const <ObjectRef>[]),
        ),
        (_, _) {},
      );
      addTearDown(sub.close);
      container.read(
        homeFeedProvider(
          HomeFeedKey(<String>['home-tag'], const <ObjectRef>[]),
        ),
      );

      final state = await _settled(
        container,
        HomeFeedKey(<String>['home-tag'], const <ObjectRef>[]),
      );
      expect(state.loading, isFalse);
      expect(
        state.posts.map((post) => post.id).toList(),
        <String>['overlap', 'follow-only', 'tag-only'],
        reason:
            'Home merges both sources, deduplicates, and sorts newest first',
      );
    },
  );

  test('a calendar outage does not erase followed posts', () async {
    final engine = _HomeEngine(
      followed: const <String>['friend'],
      tagPosts: const <String>[],
      authorPosts: const <String>['follow-only'],
      failCalendar: true,
    );
    final container = ProviderContainer(
      overrides: <Override>[engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    const key = HomeFeedKey(<String>['calendar-outage-test'], <ObjectRef>[]);
    addTearDown(() {
      homeUnionPageCache.remove(key);
      feedPageCache.remove('home:calendar-outage-test:');
    });
    final sub = container.listen(homeFeedProvider(key), (_, _) {});
    addTearDown(sub.close);
    container.read(homeFeedProvider(key));

    final state = await _settled(container, key);

    expect(state.loading, isFalse);
    expect(state.posts.map((post) => post.id), ['follow-only']);
    expect(state.events, isEmpty);
  });

  test(
    "Home's tag branch sends the composition params (home is WoT-ordered)",
    () async {
      // The regression: the rank block was the authors branch's alone,
      // so Home's tag contribution ordered recency while every tag
      // slice composed — the same held posts, two different feeds.
      // Neutral dials send the backend's default composition; the
      // payload NEVER reads as "unranked" (toRankParams's own doc).
      final engine = _HomeEngine(
        followed: const <String>[],
        tagPosts: <String>['tag-only'],
        authorPosts: const <String>[],
      );
      final container = ProviderContainer(
        overrides: <Override>[engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final sub = container.listen(
        homeFeedProvider(
          HomeFeedKey(<String>['home-tag'], const <ObjectRef>[]),
        ),
        (_, _) {},
      );
      addTearDown(sub.close);
      container.read(
        homeFeedProvider(
          HomeFeedKey(<String>['home-tag'], const <ObjectRef>[]),
        ),
      );
      await _settled(
        container,
        HomeFeedKey(<String>['home-tag'], const <ObjectRef>[]),
      );

      final tagReads = engine.feedPayloads
          .where((payload) => payload['tags'] != null)
          .toList(growable: false);
      expect(tagReads, isNotEmpty, reason: 'the tags branch must have fired');
      for (final payload in tagReads) {
        expect(
          payload['rank'],
          isA<Map<String, Object?>>(),
          reason:
              "Home's tag branch must send the composition params — "
              'recency-ordered Home tag posts are the regression',
        );
      }
    },
  );

  test('a cold graph never fires the rejected unscoped all read', () async {
    // The unscoped All read is gone (materialized-pools spec, owner
    // decision 2026-12-02): the backend rejects a request naming no
    // authors and no tags. The provider therefore fires nothing on a
    // cold graph — the screen's designed empty state (the gathering
    // card, the questionnaire) is the cold start. The engine here
    // FAILS any feed request, so a regression (a request fired) turns
    // into a result the settled state cannot have come from.
    final engine = _HomeEngine(
      followed: <String>[],
      tagPosts: <String>[],
      authorPosts: <String>[],
      allPosts: <String>['all-only'],
      failFeed: true,
    );
    final container = ProviderContainer(
      overrides: <Override>[engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final sub = container.listen(
      homeFeedProvider(HomeFeedKey(const <String>[], const <ObjectRef>[])),
      (_, _) {},
    );
    addTearDown(sub.close);
    container.read(
      homeFeedProvider(HomeFeedKey(const <String>[], const <ObjectRef>[])),
    );

    final state = await _settled(
      container,
      HomeFeedKey(const <String>[], const <ObjectRef>[]),
    );
    expect(state.loading, isFalse);
    expect(state.posts, isEmpty);
  });

  // The objects branch (the objects feature, grilling Q6): subscribed
  // objects ride Home as a third union read, merged and deduplicated
  // like the others — a post that carries a subscribed link lands in
  // Home even though its author is not followed and its tags are not
  // subscribed.
  test('home unions subscribed objects as a third branch', () async {
    final engine = _HomeEngine(
      followed: <String>['followed-author'],
      tagPosts: <String>['tag-only'],
      authorPosts: <String>['follow-only'],
      objectPosts: <String>['object-only', 'follow-only'],
    );
    final container = ProviderContainer(
      overrides: <Override>[engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final HomeFeedKey key = HomeFeedKey(
      const <String>['home-tag'],
      const <ObjectRef>[ObjectRef(kind: 'url', value: 'https://a.example/x')],
    );
    final sub = container.listen(homeFeedProvider(key), (_, _) {});
    addTearDown(sub.close);
    container.read(homeFeedProvider(key));

    final state = await _settled(container, key);
    expect(state.loading, isFalse);
    expect(state.posts.map((post) => post.id).toSet(), <String>{
      'follow-only',
      'tag-only',
      'object-only',
    }, reason: 'the object branch merges into the union and dedupes');
  });

  // The Join-clears-the-page report: subscribing to a tag widens the
  // union and mints a new family key. The new controller's own cache
  // slot is empty, but every post the narrower union held is still a
  // member of the wider one (subscriptions only add), so the page
  // renders the carried posts instead of clearing to a spinner while
  // the wider reads fly.
  test(
    'a widened union carries the superseded page instead of clearing',
    () async {
      final engine = _HomeEngine(
        followed: <String>['followed-author'],
        tagPosts: <String>['tag-only'],
        authorPosts: <String>['follow-only'],
      );
      final container = ProviderContainer(
        overrides: <Override>[engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final HomeFeedKey narrow = HomeFeedKey(const <String>[
        'home-tag',
      ], const <ObjectRef>[]);
      final sub = container.listen(homeFeedProvider(narrow), (_, _) {});
      addTearDown(sub.close);
      container.read(homeFeedProvider(narrow));
      await _settled(container, narrow);

      // The owner taps Join on an activity card: the subscribed set
      // grows by one tag, the union key widens, the provider rebuilds.
      final HomeFeedKey wider = HomeFeedKey(const <String>[
        'home-tag',
        'new-join',
      ], const <ObjectRef>[]);
      final wideSub = container.listen(homeFeedProvider(wider), (_, _) {});
      addTearDown(wideSub.close);
      final seeded = container.read(homeFeedProvider(wider));
      expect(
        seeded.posts.map((post) => post.id).toSet(),
        containsAll(<String>{'follow-only', 'tag-only'}),
        reason: 'the wider union renders the carried page, not a blank spinner',
      );
      final settled = await _settled(container, wider);
      expect(settled.loading, isFalse);
    },
  );

  test(
    'ingest retains one trailing quiet read without overlapping reads',
    () async {
      final engine = _ControlledHomeEngine(<Completer<void>>[
        Completer<void>(),
        Completer<void>(),
      ]);
      final container = ProviderContainer(
        overrides: <Override>[engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      final key = HomeFeedKey(const <String>['home-tag'], const <ObjectRef>[]);
      final sub = container.listen(homeFeedProvider(key), (_, _) {});
      addTearDown(sub.close);
      container.read(homeFeedProvider(key));
      await _settled(container, key);

      final int initialFeeds = engine.feedAttempts;
      final int initialFollows = engine.followAttempts;
      engine.pause = true;
      engine.emitIngested();
      await _until(() => engine.feedAttempts == initialFeeds + 1);
      engine.emitIngested();
      await pumpEventQueue();

      expect(engine.followAttempts, initialFollows + 1);
      expect(
        engine.feedAttempts,
        initialFeeds + 1,
        reason: 'a second ingest signal must not start a concurrent quiet read',
      );

      engine.gates[0].complete();
      await Future<void>.delayed(const Duration(milliseconds: 50));
      expect(
        engine.feedAttempts,
        initialFeeds + 1,
        reason:
            'a pending catch-up leaves an idle gap instead of restarting immediately',
      );
      await _until(() => engine.feedAttempts == initialFeeds + 2);
      expect(
        engine.followAttempts,
        initialFollows + 2,
        reason:
            'the signal held during the first read produces one trailing read',
      );
      expect(engine.feedAttempts, initialFeeds + 2);

      engine.gates[1].complete();
      await pumpEventQueue();
      await pumpEventQueue();
      expect(engine.feedAttempts, initialFeeds + 2);
    },
  );
  test('calendar ingest refreshes an open Home feed', () async {
    final engine = _HomeEngine(
      followed: const <String>[],
      tagPosts: const <String>[],
      authorPosts: const <String>[],
      friendEvents: <String>[],
    );
    final container = ProviderContainer(
      overrides: <Override>[engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    const key = HomeFeedKey(<String>['home-tag'], <ObjectRef>[]);
    final sub = container.listen(homeFeedProvider(key), (_, _) {});
    addTearDown(sub.close);
    final initial = await _settled(container, key);
    expect(initial.events, isEmpty);

    engine.friendEvents.add('event-arrived');
    engine.emitCalendarIngested();
    await _until(() => container.read(homeFeedProvider(key)).events.isNotEmpty);
    expect(
      container.read(homeFeedProvider(key)).events.single.id,
      'event-arrived',
    );
  });

  test(
    'home includes events matching subscribed tags without an organizer',
    () async {
      final engine = _HomeEngine(
        followed: const <String>[],
        tagPosts: const <String>[],
        authorPosts: const <String>[],
        friendEvents: const <String>['event-tag'],
      );
      final container = ProviderContainer(
        overrides: <Override>[engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      const key = HomeFeedKey(<String>['home-tag'], <ObjectRef>[]);
      final sub = container.listen(homeFeedProvider(key), (_, _) {});
      addTearDown(sub.close);
      final state = await _settled(container, key);
      expect(state.events.map((event) => event.id), ['event-tag']);
      expect(engine.calendarPayloads.single['tags'], ['home-tag']);
      expect(engine.calendarPayloads.single['authors'], isEmpty);
    },
  );

  test('home includes events accepted by followed people', () async {
    final engine = _HomeEngine(
      followed: const <String>['friend'],
      tagPosts: const <String>[],
      authorPosts: const <String>[],
      friendEvents: const <String>['event-1'],
    );
    final container = ProviderContainer(
      overrides: <Override>[engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    const key = HomeFeedKey(<String>[], <ObjectRef>[]);
    final sub = container.listen(homeFeedProvider(key), (_, _) {});
    addTearDown(sub.close);
    final state = await _settled(container, key);
    expect(state.events.map((event) => event.id), ['event-1']);
    expect(engine.calendarPayloads.single['attendingBy'], ['friend']);
    expect(engine.calendarPayloads.single['boostedBy'], ['friend']);
    expect(engine.feedPayloads.single['boostedBy'], ['friend']);
  });
}

Future<void> _until(bool Function() condition) async {
  for (var i = 0; i < 300; i++) {
    if (condition()) return;
    await Future<void>.delayed(const Duration(milliseconds: 10));
  }
  fail('condition was not met within 3s');
}

Future<FeedState> _settled(ProviderContainer container, HomeFeedKey key) async {
  for (var i = 0; i < 100; i++) {
    await Future<void>.delayed(const Duration(milliseconds: 10));
    final state = container.read(homeFeedProvider(key));
    if (!state.loading) return state;
  }
  return container.read(homeFeedProvider(key));
}

class _HomeEngine implements HyfaeEngine {
  _HomeEngine({
    required this.followed,
    required this.tagPosts,
    required this.authorPosts,
    this.objectPosts = const <String>[],
    this.allPosts = const <String>[],
    this.friendEvents = const <String>[],
    this.failFeed = false,
    this.failCalendar = false,
  });

  final List<String> followed;
  final List<String> tagPosts;
  final List<String> authorPosts;
  final List<String> objectPosts;
  final List<String> allPosts;
  final List<String> friendEvents;

  /// When true, every feed request answers the backend's rejection
  /// ("a feed request needs a tag...") — the probe a cold-graph test
  /// uses: a provider that fires the removed unscoped read at all
  /// surfaces as an error event instead of silent success.
  final bool failFeed;
  final bool failCalendar;

  /// Every feed request's payload, in order — the regression pin reads
  /// this to assert the tag branch carries the composition params.
  final List<Map<String, Object?>> feedPayloads = <Map<String, Object?>>[];
  final List<Map<String, Object?>> calendarPayloads = <Map<String, Object?>>[];

  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  void emitIngested() => _controller.add(
    const EngineEvent(
      type: 'notification',
      module: BackendEndpoints.postModule,
      operation: 'post.ingested',
      payload: <String, Object?>{},
    ),
  );

  void emitCalendarIngested() => _controller.add(
    const EngineEvent(
      type: 'notification',
      module: BackendEndpoints.calendarModule,
      operation: 'event.ingested',
      payload: <String, Object?>{},
    ),
  );

  @override
  Future<void> initialize() async {}

  @override
  Future<int> send(EngineRequest request) async {
    EngineEvent event;
    if (request.module == BackendEndpoints.followModule &&
        request.operation == 'list') {
      event = EngineEvent(
        type: 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: <String, Object?>{'pubkeys': followed},
      );
    } else if (request.module == BackendEndpoints.postModule &&
        request.operation == 'feed') {
      feedPayloads.add(request.payload);
      if (failFeed) {
        event = EngineEvent(
          type: 'error',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: <String, Object?>{
            'message':
                'post: a feed request needs a tag, a tag set, or an author set',
          },
        );
      } else {
        final List<String> ids;
        if (request.payload['authors'] != null) {
          ids = authorPosts;
        } else if (request.payload['objects'] != null) {
          ids = objectPosts;
        } else if (request.payload['tags'] != null) {
          ids = tagPosts;
        } else {
          ids = allPosts;
        }
        event = EngineEvent(
          type: 'result',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: <String, Object?>{
            'posts': ids.map(_post).toList(growable: false),
          },
        );
      }
    } else if (request.module == BackendEndpoints.calendarModule &&
        request.operation == 'feed') {
      calendarPayloads.add(request.payload);
      event = EngineEvent(
        type: failCalendar ? 'error' : 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: failCalendar
            ? const <String, Object?>{'message': 'calendar unavailable'}
            : <String, Object?>{
                'events': friendEvents.map(_event).toList(growable: false),
              },
      );
    } else {
      event = EngineEvent(
        type: 'ack',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: request.payload,
      );
    }
    scheduleMicrotask(() => _controller.add(event));
    return 0;
  }

  @override
  Future<void> shutdown() async => _controller.close();
}

class _ControlledHomeEngine extends _HomeEngine {
  _ControlledHomeEngine(this.gates)
    : super(
        followed: const <String>[],
        tagPosts: const <String>['tag-only'],
        authorPosts: const <String>[],
      );

  final List<Completer<void>> gates;
  bool pause = false;
  int feedAttempts = 0;
  int followAttempts = 0;
  int _gatedFeeds = 0;

  @override
  Future<int> send(EngineRequest request) async {
    if (request.module == BackendEndpoints.followModule &&
        request.operation == 'list') {
      followAttempts++;
    }
    if (request.module == BackendEndpoints.postModule &&
        request.operation == 'feed') {
      feedAttempts++;
      if (pause) {
        final int gate = _gatedFeeds++;
        if (gate < gates.length) await gates[gate].future;
      }
    }
    return super.send(request);
  }
}

Map<String, Object?> _event(String id) => <String, Object?>{
  'id': id,
  'author': 'organizer',
  'd': id,
  'coordinate': '31923:organizer:$id',
  'title': 'Event $id',
  'description': 'Friend event',
  'locations': <String>['Hall'],
  'g': 'u2fkb',
  'start': 2000000000,
  'end': 2000007200,
  'tags': <String>['prague'],
  'placeTag': 'prague',
  'createdAt': 2000000000,
  'attending': 2,
  'tentative': 0,
};
Map<String, Object?> _post(String id) {
  final DateTime timestamp = switch (id) {
    'overlap' => DateTime.parse('2026-10-30T12:00:00Z'),
    'follow-only' => DateTime.parse('2026-10-30T11:00:00Z'),
    'tag-only' => DateTime.parse('2026-10-30T10:00:00Z'),
    _ => DateTime.parse('2026-10-30T09:00:00Z'),
  };
  return <String, Object?>{
    'note': <String, Object?>{
      'ID': id,
      'Content': 'post $id',
      'Kind': 1,
      'Timestamp': timestamp.toIso8601String(),
      'Tags': <String>[],
      'Author': <String, Object?>{
        'Node': <String, Object?>{'Pubkey': '$id-author', 'Name': id},
      },
    },
  };
}
