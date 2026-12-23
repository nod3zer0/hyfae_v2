import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/comment_thread_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

const CommentRoot _root = CommentRoot(
  eventId: 'root-1',
  kind: 1,
  authorPub: 'root-author',
);

/// Keeps commentThreadProvider (a NotifierProvider.autoDispose.family)
/// alive: with nothing watching it beyond the test's own reads, the provider
/// disposes itself between engine round trips, tearing down the Ref the
/// controller's own refresh/post calls still rely on.
Future<List<ThreadComment>> _waitUntilLoaded(
  ProviderContainer container,
) async {
  final completer = Completer<void>();
  container.listen<List<ThreadComment>>(commentThreadProvider(_root), (
    prev,
    next,
  ) {
    if (!completer.isCompleted && next.isNotEmpty) completer.complete();
  });
  // Seed an initial read so build() runs and the controller subscribes.
  container.read(commentThreadProvider(_root));
  // If the list stays empty (e.g. the thread really has no comments) this
  // completes on the post-load signal below instead: any refresh lands back
  // as an empty list, which a watch-derived listener can't distinguish from
  // the seed state, so tests that expect emptiness use _waitForLoadSignal.
  await completer.future.timeout(const Duration(seconds: 2));
  return container.read(commentThreadProvider(_root));
}

/// For tests where the loaded thread is legitimately empty: a not-empty
/// signal never fires, so we instead wait for any state assignment after the
/// initial build (the controller assigns even an empty list on load).
Future<void> _waitForLoadSignal(ProviderContainer container) {
  final completer = Completer<void>();
  container.listen<List<ThreadComment>>(commentThreadProvider(_root), (
    prev,
    next,
  ) {
    if (!completer.isCompleted) completer.complete();
  });
  container.read(commentThreadProvider(_root));
  return completer.future.timeout(const Duration(seconds: 2));
}

/// The v3 comment.list response shape: network.Note serializes with Go's
/// default field names on the wire.
Map<String, Object?> _noteJson(
  String id,
  String parentId,
  String author,
  String content,
) => <String, Object?>{
  'ID': id,
  'Content': content,
  'Timestamp': '2026-09-01T12:00:00Z',
  'Author': <String, Object?>{
    'Node': <String, Object?>{'Pubkey': author},
  },
  'Kind': 1111,
  'ReplyTo': <String, Object?>{'ID': parentId},
  'Tags': const <String>[],
};

void main() {
  test(
    'commentThreadProvider maps comment.list v3 notes into ThreadComments',
    () async {
      final engine = MockHyfaeEngine(
        responses: {
          'comment.list': {
            'comments': [
              _noteJson('c1', 'root-1', 'alice-pub', 'first thought'),
              _noteJson('c2', 'c1', 'bob-pub', 'second thought'),
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final comments = await _waitUntilLoaded(container);

      expect(comments, hasLength(2));

      final first = comments[0];
      expect(first.eventId, 'c1');
      expect(first.parentEventId, 'root-1');
      expect(first.authorPub, 'alice-pub');
      expect(first.authorNickname, 'alice-pub');
      expect(first.content, 'first thought');
      expect(first.createdAt, DateTime.parse('2026-09-01T12:00:00Z'));

      // A threaded reply keeps the immediate parent, not the root.
      final reply = comments[1];
      expect(reply.eventId, 'c2');
      expect(reply.parentEventId, 'c1');
    },
  );

  test('refresh sends comment.list with rootId and no parent filter', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: {
        'comment.list': {'comments': <Object?>[]},
      },
      onSend: requests.add,
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    await _waitForLoadSignal(container);

    final listReqs = requests.where(
      (r) => r.module == 'comment' && r.operation == 'list',
    );
    expect(listReqs, isNotEmpty);
    final payload = listReqs.first.payload;
    expect(payload['rootId'], 'root-1');
    expect(payload, isNot(contains('parentId')));
  });

  test('empty thread loads to an empty list', () async {
    final engine = MockHyfaeEngine(
      responses: {
        'comment.list': {'comments': <Object?>[]},
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    await _waitForLoadSignal(container);

    expect(container.read(commentThreadProvider(_root)), isEmpty);
  });

  test(
    'post sends comment.create with rootId/parentId and refreshes',
    () async {
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: {
          'comment.list': {'comments': <Object?>[]},
        },
        onSend: requests.add,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      await _waitForLoadSignal(container);

      await container
          .read(commentThreadProvider(_root).notifier)
          .post('hello', parentEventId: 'c1');

      final createReqs = requests.where(
        (r) => r.module == 'comment' && r.operation == 'create',
      );
      expect(createReqs, hasLength(1));
      final payload = createReqs.single.payload;
      expect(payload['rootId'], 'root-1');
      expect(payload['parentId'], 'c1');
      expect(payload['content'], 'hello');

      // post() terminates with a refresh, so comment.list must have been sent
      // at least twice: the initial load plus the post-create refresh.
      final listReqs = requests.where(
        (r) => r.module == 'comment' && r.operation == 'list',
      );
      expect(listReqs.length, greaterThanOrEqualTo(2));
    },
  );

  test('top-level post targets the root as its parent', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: {
        'comment.list': {'comments': <Object?>[]},
      },
      onSend: requests.add,
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    await _waitForLoadSignal(container);

    await container.read(commentThreadProvider(_root).notifier).post('hi');

    final payload = requests
        .firstWhere((r) => r.module == 'comment' && r.operation == 'create')
        .payload;
    expect(payload['rootId'], 'root-1');
    expect(payload['parentId'], 'root-1');
  });
}
