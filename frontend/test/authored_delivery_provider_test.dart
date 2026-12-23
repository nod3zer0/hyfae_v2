import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/providers/authored_delivery_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:frontend/src/core/identity/identity_provider.dart';

Map<String, Object?> _note(String id, String content, {String? parentId}) =>
    <String, Object?>{
      'ID': id,
      'Content': content,
      'Timestamp': '2026-12-23T12:00:00Z',
      'Tags': const <String>['ffi'],
      'Author': <String, Object?>{
        'Node': <String, Object?>{'Pubkey': 'self'},
      },
      if (parentId != null)
        'ReplyTo': <String, Object?>{'ID': parentId, 'Root': 'root'},
    };

Future<ProviderContainer> _container(
  MockHyfaeEngine engine,
  List<EngineRequest> requests,
) async {
  final container = ProviderContainer(
    overrides: [engineProvider.overrideWithValue(engine)],
  );
  addTearDown(container.dispose);
  addTearDown(engine.shutdown);
  await container.read(identityProvider.future);
  return container;
}

void main() {
  test(
    'a post is visible as sending before the signed response arrives',
    () async {
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'pubkey': 'self',
            'npub': 'npub1self',
          },
          'post.create': <String, Object?>{
            'note': _note('signed-post', 'hello now'),
            'published': true,
          },
        },
        onSend: requests.add,
      );
      final container = await _container(engine, requests);
      final controller = container.read(authoredDeliveryProvider.notifier);

      final completion = controller.publishPost(
        content: 'hello now',
        tags: const <String>['ffi'],
      );
      final sending = container.read(authoredDeliveryProvider).values.single;
      expect(sending.status, AuthoredDeliveryStatus.sending);
      expect(sending.post!.content, 'hello now');
      expect(sending.post!.id, startsWith('local-'));

      final completed = await completion;
      expect(completed.status, AuthoredDeliveryStatus.sent);
      expect(completed.post!.id, 'signed-post');
      expect(completed.post!.author.pubkey, 'self');

      final held = mergeAuthoredPosts(const <Post>[], <Post>[completed.post!]);
      expect(held.single.id, 'signed-post');
      expect(requests.where((r) => r.operation == 'create'), hasLength(1));
    },
  );

  test('an unpublished post retries its exact signed note', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'self',
          'npub': 'npub1self',
        },
        'post.create': <String, Object?>{
          'note': _note('saved-post', 'keep this one'),
          'published': false,
        },
        'post.republish': <String, Object?>{'published': true},
      },
      onSend: requests.add,
    );
    final container = await _container(engine, requests);
    final controller = container.read(authoredDeliveryProvider.notifier);
    final action = await controller.publishPost(
      content: 'keep this one',
      tags: const <String>['ffi'],
    );
    expect(action.status, AuthoredDeliveryStatus.failed);
    expect(action.post!.id, 'saved-post');

    final retry = controller.retry(action.id);
    expect(
      container.read(authoredDeliveryProvider)[action.id]!.status,
      AuthoredDeliveryStatus.retrying,
    );
    expect((await retry)!.status, AuthoredDeliveryStatus.sent);

    expect(requests.where((r) => r.operation == 'create'), hasLength(1));
    final republish = requests.singleWhere(
      (request) => request.operation == 'republish',
    );
    expect(republish.payload['noteId'], 'saved-post');
  });

  test(
    'a boost updates its target immediately and retries the wrapper',
    () async {
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'pubkey': 'self',
            'npub': 'npub1self',
          },
          'post.repost': <String, Object?>{
            'repost': <String, Object?>{'repostEventId': 'boost-event'},
            'published': false,
          },
          'post.republish': <String, Object?>{'published': true},
        },
        onSend: requests.add,
      );
      final container = await _container(engine, requests);
      final controller = container.read(authoredDeliveryProvider.notifier);
      final target = Post(
        id: 'target',
        author: const Profile(pubkey: 'other'),
        content: 'target',
        timestamp: DateTime.utc(2026),
        repostCount: 4,
      );

      final completion = controller.boost(target: target, baseTargetCount: 4);
      var actions = container.read(authoredDeliveryProvider);
      expect(authoredRepostCount(4, actions, 'target'), 5);
      expect(actions.values.single.status, AuthoredDeliveryStatus.sending);
      final action = await completion;
      expect(action.status, AuthoredDeliveryStatus.failed);
      await controller.retry(action.id);
      actions = container.read(authoredDeliveryProvider);
      expect(actions[action.id]!.status, AuthoredDeliveryStatus.sent);
      expect(authoredRepostCount(5, actions, 'target'), 5);
      expect(requests.where((r) => r.operation == 'repost'), hasLength(1));
      expect(
        requests.singleWhere((r) => r.operation == 'republish').payload,
        containsPair('noteId', 'boost-event'),
      );
    },
  );

  test(
    'a comment draft survives reconciliation and remains in its thread',
    () async {
      final engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'pubkey': 'self',
            'npub': 'npub1self',
          },
          'comment.create': <String, Object?>{
            'comment': _note('signed-comment', 'reply now', parentId: 'root'),
            'published': true,
          },
        },
      );
      final container = await _container(engine, <EngineRequest>[]);
      final controller = container.read(authoredDeliveryProvider.notifier);
      final completion = controller.publishComment(
        rootId: 'root',
        parentId: 'root',
        content: 'reply now',
      );
      final sending = container.read(authoredDeliveryProvider).values.single;
      expect(sending.rootId, 'root');
      expect(sending.post!.parentId, 'root');
      expect(sending.post!.content, 'reply now');

      final completed = await completion;
      expect(completed.post!.id, 'signed-comment');
      expect(completed.post!.parentId, 'root');
      expect(
        authoredReplyCount(0, <String, AuthoredAction>{
          completed.id: completed,
        }, 'root'),
        1,
      );
    },
  );
}
