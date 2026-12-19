// The tag feed's pagination contract (the reported dead-end's fix): the
// wire's hasMore/nextCursor land in the state, the load-more read asks
// past the cursor, and the returned page APPENDS with duplicates
// removed — the feed scrolls into the held store instead of ending at
// its first wire page.

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/feed/feed_provider.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/modules/feed/tag_feed_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  SharedPreferences.setMockInitialValues(<String, Object>{});

  // post.feed's row shape: PostWithEngagement around the wire note.
  Map<String, Object?> postJson(String id, String createdAt) =>
      <String, Object?>{
        'note': <String, Object?>{
          'ID': id,
          'Content': 'post $id',
          'Author': <String, Object?>{
            'Node': <String, Object?>{'Pubkey': 'a' * 64},
          },
          'Timestamp': createdAt,
          'Tags': <String>['golang'],
        },
        'repostCount': 0,
        'repostedBySelf': false,
        'numRaters': 0,
        'avgQuality': 0,
        'avgAgreement': 0,
      };

  Future<ProviderContainer> pumpFeed(
    WidgetTester tester,
    Map<String, Map<String, Object?>> responses,
    List<EngineRequest> requests,
  ) async {
    final engine = MockHyfaeEngine(responses: responses, onSend: requests.add);
    final ProviderContainer container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final ProviderSubscription<FeedState> sub = container.listen(
      tagFeedProvider(TagFeedQuery('golang')),
      (_, _) {},
    );
    addTearDown(sub.close);
    // The build's request lands through the mock's stream: pump the
    // microtask queue until the state carries the page.
    await tester.pumpAndSettle();
    return container;
  }

  testWidgets('the first page read carries the wire cursor contract', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final Map<String, Map<String, Object?>> responses =
        <String, Map<String, Object?>>{
          'post.feed': <String, Object?>{
            'posts': <Object?>[
              postJson('post-a', '2026-01-01T00:00:00Z'),
              postJson('post-b', '2025-12-31T23:59:50Z'),
            ],
            'hasMore': true,
            'nextCursor': <String, Object?>{
              'createdAt': 90,
              'eventId': 'post-b',
            },
            'hidden': <String, Object?>{},
          },
        };
    final ProviderContainer container = await pumpFeed(
      tester,
      responses,
      requests,
    );

    final FeedState state = container.read(
      tagFeedProvider(TagFeedQuery('golang')),
    );
    expect(state.pageHasMore, isTrue);
    expect(state.pageCursor, <String, Object?>{
      'createdAt': 90,
      'eventId': 'post-b',
    });
    expect(state.posts.map((Post p) => p.id), <String>['post-a', 'post-b']);
  });

  testWidgets('loadMore asks past the cursor and appends without dupes', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final Map<String, Map<String, Object?>> responses =
        <String, Map<String, Object?>>{
          'post.feed': <String, Object?>{
            'posts': <Object?>[
              postJson('post-a', '2026-01-01T00:00:00Z'),
              postJson('post-b', '2025-12-31T23:59:50Z'),
            ],
            'hasMore': true,
            'nextCursor': <String, Object?>{
              'createdAt': 90,
              'eventId': 'post-b',
            },
            'hidden': <String, Object?>{},
          },
        };
    final ProviderContainer container = await pumpFeed(
      tester,
      responses,
      requests,
    );
    final List<EngineRequest> feeds = requests
        .where(
          (EngineRequest r) =>
              r.module == BackendEndpoints.postModule &&
              r.operation == BackendEndpoints.postFeedGet,
        )
        .toList();
    // Two before loadMore: the build's initial widen read plus the
    // profile-backfill re-read (the fixture's authors are npub
    // fallbacks, so the inherited backfill asks profile.fetch once and
    // then re-reads the feed).
    expect(feeds, hasLength(2));
    expect(
      feeds.map((request) => request.payload['_intent']),
      everyElement('feed:tag:golang'),
    );
    expect((feeds[0].payload as Map)['widen'], isTrue);
    expect((feeds[1].payload as Map)['widen'], isNull);

    // The second page: one new post and one the first page already
    // carried (an ingest that landed between the reads hands it back).
    responses['post.feed'] = <String, Object?>{
      'posts': <Object?>[
        postJson('post-c', '2025-12-31T23:59:40Z'),
        postJson('post-b', '2025-12-31T23:59:50Z'),
      ],
      'hasMore': false,
      'hidden': <String, Object?>{},
    };

    await container
        .read(tagFeedProvider(TagFeedQuery('golang')).notifier)
        .loadMore();
    await tester.pumpAndSettle();

    // The load-more read went past the first page's boundary (the next
    // feed read after the two opening ones).
    final List<EngineRequest> afterLoadMore = requests
        .where(
          (EngineRequest r) =>
              r.module == BackendEndpoints.postModule &&
              r.operation == BackendEndpoints.postFeedGet,
        )
        .toList();
    expect((afterLoadMore[2].payload as Map)['before'], <String, Object?>{
      'createdAt': 90,
      'eventId': 'post-b',
    });

    final FeedState state = container.read(
      tagFeedProvider(TagFeedQuery('golang')),
    );
    expect(state.posts.map((Post p) => p.id), <String>[
      'post-a',
      'post-b',
      'post-c',
    ], reason: 'the returned page appends and the duplicate drops');
    expect(state.pageHasMore, isFalse);
  });

  test('refresh cancels the request it supersedes', () async {
    final engine = _SupersededFeedEngine();
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final sub = container.listen(
      tagFeedProvider(TagFeedQuery('golang')),
      (_, _) {},
    );
    addTearDown(sub.close);

    container.read(tagFeedProvider(TagFeedQuery('golang')));
    expect(engine.feeds, hasLength(1));
    await container
        .read(tagFeedProvider(TagFeedQuery('golang')).notifier)
        .refresh();

    expect(engine.feeds, hasLength(2));
    expect(
      engine.cancelled,
      <int>[engine.feeds.first.requestId],
      reason:
          'the old feed execution must not continue beneath its replacement',
    );
    expect(engine.feeds.first.requestId, isNot(engine.feeds.last.requestId));
  });
}

class _SupersededFeedEngine implements HyfaeEngine, HyfaeRequestCancellation {
  final List<EngineRequest> requests = <EngineRequest>[];
  final List<int> cancelled = <int>[];

  List<EngineRequest> get feeds => requests
      .where(
        (request) =>
            request.module == BackendEndpoints.postModule &&
            request.operation == BackendEndpoints.postFeedGet,
      )
      .toList(growable: false);

  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<int> send(EngineRequest request) async {
    requests.add(request);
    if (requests.length > 1) {
      _controller.add(
        EngineEvent(
          type: 'result',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: const <String, Object?>{
            'posts': <Object?>[],
            'hasMore': false,
            'hidden': <String, Object?>{},
          },
        ),
      );
    }
    return 0;
  }

  @override
  Future<void> cancelRequest(int requestId) async {
    cancelled.add(requestId);
  }

  @override
  Future<void> shutdown() async => _controller.close();
}
