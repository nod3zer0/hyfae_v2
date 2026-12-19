import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/tag_feed_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

/// live-app-fixes ticket 05: a post whose author has no ingested kind-0
/// rendered its npub fallback until the app restarted — the backfill ask
/// was fire-and-forget, so whatever it ingested only showed on the next
/// feed read. The provider now re-reads the feed after the fetch acks,
/// and a session-scoped asked-set keeps that re-read from looping on
/// authors whose kind-0 never arrives. Pinned WITHOUT a widget tree: the
/// whole observable contract is on the provider's state and the request
/// sequence.
void main() {
  test(
    'a missing author is asked once and the feed re-reads after the fetch',
    () async {
      final engine = _BackfillEngine();
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      // Keep the provider alive across microtask turns, like the open feed
      // does; an unwatched autoDispose notifier between steps would make
      // every re-read look like a first build.
      final sub = container.listen(
        tagFeedProvider(TagFeedQuery('mycology')),
        (_, _) {},
      );
      addTearDown(sub.close);
      container.read(tagFeedProvider(TagFeedQuery('mycology')));

      for (var i = 0; i < 100 && engine.feedCalls < 2; i++) {
        await Future<void>.delayed(const Duration(milliseconds: 10));
      }

      // Exactly one ask for exactly the missing author (no loop on the
      // re-read), and the second feed read carries the ingested name.
      expect(engine.fetchPubkeys, hasLength(1));
      expect(engine.fetchPubkeys.single, [
        'aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899',
      ]);
      expect(engine.feedCalls, 2);
      for (var i = 0; i < 100; i++) {
        final posts = container
            .read(tagFeedProvider(TagFeedQuery('mycology')))
            .posts;
        if (posts.isNotEmpty && posts.single.author.nickname == 'alice') {
          return;
        }
        await Future<void>.delayed(const Duration(milliseconds: 10));
      }
      fail('the re-read never surfaced the ingested kind-0 name');
    },
  );
}

/// Answers post.feed with one npub-fallback author; a profile.fetch ack
/// flips the switch and every later feed read serves the ingested name —
/// mirroring the backend's kind-0 ingest.
class _BackfillEngine implements HyfaeEngine {
  final _controller = StreamController<EngineEvent>.broadcast();
  var feedCalls = 0;
  final fetchPubkeys = <List<Object?>>[];
  var _fetched = false;

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<int> send(EngineRequest request) async {
    EngineEvent? event;
    switch (request.operation) {
      case 'feed':
        feedCalls++;
        event = EngineEvent(
          type: 'result',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: {
            'posts': [
              {
                'note': {
                  'ID': 'note-1',
                  'Content': 'hello',
                  'Kind': 1,
                  'Timestamp': '2026-10-30T12:00:00.000Z',
                  'Tags': <String>[],
                  'Author': {
                    'Node': {
                      'Pubkey':
                          'aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899',
                      'Name': _fetched ? 'alice' : '',
                    },
                  },
                },
              },
            ],
          },
        );
      case 'fetch':
        _fetched = true;
        fetchPubkeys.add(
          List<Object?>.from(request.payload['pubkeys'] as List? ?? const []),
        );
        event = EngineEvent(
          type: 'ack',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: const {},
        );
    }
    final EngineEvent? e = event;
    if (e != null) {
      // The real engine delivers results from a native callback on a
      // later turn, never synchronously inside send().
      scheduleMicrotask(() => _controller.add(e));
    }
    return request.requestId;
  }

  @override
  Future<void> shutdown() => _controller.close();
}
