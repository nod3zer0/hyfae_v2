import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/twitter_feed_provider.dart';
import 'package:frontend/modules/twitter/twitter_home_feed_provider.dart';
import 'package:frontend/modules/twitter/trending_objects_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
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
        twitterHomeFeedProvider(HomeFeedKey(<String>['home-tag'], const <ObjectRef>[])),
        (_, _) {},
      );
      addTearDown(sub.close);
      container.read(
        twitterHomeFeedProvider(HomeFeedKey(<String>['home-tag'], const <ObjectRef>[])),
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

  test('home falls back to the all feed with no follows and no tags', () async {
    final engine = _HomeEngine(
      followed: <String>[],
      tagPosts: <String>[],
      authorPosts: <String>[],
      allPosts: <String>['all-only'],
    );
    final container = ProviderContainer(
      overrides: <Override>[engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final sub = container.listen(
      twitterHomeFeedProvider(HomeFeedKey(const <String>[], const <ObjectRef>[])),
      (_, _) {},
    );
    addTearDown(sub.close);
    container.read(
      twitterHomeFeedProvider(HomeFeedKey(const <String>[], const <ObjectRef>[])),
    );

    final state = await _settled(
      container,
      HomeFeedKey(const <String>[], const <ObjectRef>[]),
    );
    expect(state.loading, isFalse);
    expect(state.posts.map((post) => post.id).toList(), <String>['all-only']);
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
    final sub = container.listen(twitterHomeFeedProvider(key), (_, _) {});
    addTearDown(sub.close);
    container.read(twitterHomeFeedProvider(key));

    final state = await _settled(container, key);
    expect(state.loading, isFalse);
    expect(
      state.posts.map((post) => post.id).toSet(),
      <String>{'follow-only', 'tag-only', 'object-only'},
      reason: 'the object branch merges into the union and dedupes',
    );
  });
}

Future<TwitterFeedState> _settled(
  ProviderContainer container,
  HomeFeedKey key,
) async {
  for (var i = 0; i < 100; i++) {
    await Future<void>.delayed(const Duration(milliseconds: 10));
    final state = container.read(twitterHomeFeedProvider(key));
    if (!state.loading) return state;
  }
  return container.read(twitterHomeFeedProvider(key));
}

class _HomeEngine implements HyfaeEngine {
  _HomeEngine({
    required this.followed,
    required this.tagPosts,
    required this.authorPosts,
    this.objectPosts = const <String>[],
    this.allPosts = const <String>[],
  });

  final List<String> followed;
  final List<String> tagPosts;
  final List<String> authorPosts;
  final List<String> objectPosts;
  final List<String> allPosts;

  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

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
