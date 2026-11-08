import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/twitter_friends_feed_provider.dart';
import 'package:frontend/modules/twitter/twitter_feed_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test(
    'Shelf pages are immediate, event-ID deduplicated and coalesced',
    () async {
      final engine = _ShelfEngine();
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      const query = (author: 'alice', tag: 'kept');
      final sub = container.listen(authorPostsProvider(query), (_, _) {});
      addTearDown(sub.close);
      await _flushDelivery();

      final controller = container.read(authorPostsProvider(query).notifier);
      expect(container.read(authorPostsProvider(query)).posts, hasLength(15));
      expect(
        engine.feedRequests.every((payload) => payload['includeRead'] == true),
        isTrue,
        reason: 'a Shelf is full author history, not an unread-only feed',
      );
      expect(engine.explicitAsks, isEmpty);

      await controller.loadMore(
        signedInPubkey: 'self',
        confirm: () async => true,
      );
      final secondPage = container.read(authorPostsProvider(query));
      expect(secondPage.posts, hasLength(30));
      expect(engine.explicitAsks, hasLength(1));
      expect(engine.explicitAsks.single['before'], <String, Object?>{
        'createdAt': 31,
        'eventId': 'post-31',
      });
      expect(secondPage.networkPending, isTrue);
      expect(secondPage.shelf.phase, ShelfAskPhase.waiting);

      // A further held page in the requested range does not emit another want.
      await controller.loadMore(
        signedInPubkey: 'self',
        confirm: () async => true,
      );
      final thirdPage = container.read(authorPostsProvider(query));
      expect(thirdPage.posts, hasLength(45));
      expect(
        thirdPage.posts.map((post) => post.id).toSet(),
        hasLength(45),
        reason:
            'an inclusive same-second boundary row must not duplicate a card',
      );
      expect(engine.explicitAsks, hasLength(1));
      expect(thirdPage.shelf.phase, ShelfAskPhase.waiting);

      engine.emitReady('shelf-query-1');
      await _flushDelivery();
      expect(
        container.read(authorPostsProvider(query)).shelf.phase,
        ShelfAskPhase.arrived,
      );
    },
  );
  test(
    'local Shelf pages survive refusal and a later command failure',
    () async {
      final failures = <String, Map<String, Object?>>{};
      final engine = _ShelfEngine(failures: failures);
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      const query = (author: 'alice', tag: 'kept');
      final sub = container.listen(authorPostsProvider(query), (_, _) {});
      addTearDown(sub.close);
      await _flushDelivery();
      final controller = container.read(authorPostsProvider(query).notifier);

      await controller.loadMore(
        signedInPubkey: 'self',
        confirm: () async => false,
      );
      expect(container.read(authorPostsProvider(query)).posts, hasLength(30));
      expect(engine.explicitAsks, isEmpty);

      await controller.loadMore(
        signedInPubkey: 'self',
        confirm: () async {
          // The held page has already been revealed before consent returns;
          // only the following explicit request fails.
          failures['post.feed'] = <String, Object?>{'error': 'forced failure'};
          return true;
        },
      );
      final afterFailure = container.read(authorPostsProvider(query));
      expect(afterFailure.posts, hasLength(45));
      expect(afterFailure.shelf.phase, ShelfAskPhase.failed);
      expect(engine.explicitAsks, hasLength(1));
    },
  );
}

Future<void> _flushDelivery() async {
  for (var i = 0; i < 8; i++) {
    await Future<void>.delayed(Duration.zero);
  }
}

class _ShelfEngine extends MockHyfaeEngine {
  factory _ShelfEngine({Map<String, Map<String, Object?>>? failures}) {
    final responses = <String, Map<String, Object?>>{
      'post.feed': <String, Object?>{'posts': <Object>[]},
    };
    late _ShelfEngine engine;
    engine = _ShelfEngine._(
      responses,
      failures: failures,
      onSend: (request) => engine._capture(request),
    );
    return engine;
  }

  _ShelfEngine._(this._responses, {super.onSend, super.failures})
    : super(responses: _responses);

  final Map<String, Map<String, Object?>> _responses;
  final feedRequests = <Map<String, Object?>>[];

  List<Map<String, Object?>> get explicitAsks => feedRequests
      .where((payload) => payload['askNetwork'] == true)
      .toList(growable: false);

  void _capture(EngineRequest request) {
    if (request.operation == 'feed') {
      final payload = Map<String, Object?>.from(request.payload);
      feedRequests.add(payload);
      final before = payload['before'] as Map<String, Object?>?;
      final oldest = before?['createdAt'] as int? ?? 61;
      final rows = <Map<String, Object?>>[
        for (var second = oldest - 1; second >= 1; second--) _post(second),
      ];
      final page = rows.take(15).toList();
      final hasMore = rows.length > 15;
      _responses['post.feed'] = <String, Object?>{
        'posts': page,
        'hasMore': hasMore,
        if (hasMore)
          'nextCursor': <String, Object?>{
            'createdAt': oldest - 15,
            'eventId': 'post-${oldest - 15}',
          },
        'pending': payload['askNetwork'] == true,
        'askIssued': payload['askNetwork'] == true,
        if (payload['askNetwork'] == true) 'queryId': 'shelf-query-1',
      };
    }
  }

  Map<String, Object?> _post(int second) => <String, Object?>{
    'note': <String, Object?>{
      'ID': 'post-$second',
      'Content': 'held post $second',
      'Kind': 1,
      'Timestamp': DateTime.fromMillisecondsSinceEpoch(
        second * 1000,
        isUtc: true,
      ).toIso8601String(),
      'Tags': <String>['kept'],
      'Author': <String, Object?>{
        'Node': <String, Object?>{'Pubkey': 'alice'},
      },
    },
  };

  void emitReady(String queryId) {
    emit(
      EngineEvent(
        type: 'notification',
        module: 'network',
        operation: 'content.requestReady',
        payload: <String, Object?>{
          'payload': <String, Object?>{'kind': 'shelf', 'queryId': queryId},
        },
      ),
    );
  }
}
