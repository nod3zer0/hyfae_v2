import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/blocked_tags_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test('blocked tags load from the census blocked list', () async {
    final engine = MockHyfaeEngine(
      responses: {
        'post.tagCounts': {
          'tags': <Object?>[
            <String, Object?>{'tag': 'golang', 'count': 2},
          ],
          'blocked': <String>['noise', 'crypto'],
        },
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final sub = container.listen(blockedTagsProvider, (_, _) {});
    addTearDown(sub.close);

    // The load is async off build; poll until it lands.
    for (
      int i = 0;
      i < 20 && container.read(blockedTagsProvider).isEmpty;
      i++
    ) {
      await Future<void>.delayed(Duration.zero);
    }
    expect(container.read(blockedTagsProvider), <String>['noise', 'crypto']);
  });

  test('blockTag sends post.blockTag with the tag', () async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: {
        // A non-empty seed list lets the test await the initial load
        // before mutating, so the load cannot race the optimistic set.
        'post.tagCounts': {
          'tags': <Object?>[],
          'blocked': <String>['seed'],
        },
        'post.blockTag': <String, Object?>{'purged': 3},
      },
      onSend: requests.add,
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final sub = container.listen(blockedTagsProvider, (_, _) {});
    addTearDown(sub.close);

    // Let the initial load land before mutating, so it cannot overwrite
    // the optimistic update.
    for (
      int i = 0;
      i < 20 && container.read(blockedTagsProvider).isEmpty;
      i++
    ) {
      await Future<void>.delayed(Duration.zero);
    }

    final bool ok = await container
        .read(blockedTagsProvider.notifier)
        .blockTag('noise');
    expect(ok, isTrue);
    // Optimistic state: the tag is in the list without a reload.
    expect(container.read(blockedTagsProvider), contains('noise'));
    // The wire shape: one blockTag command carrying the tag.
    final List<EngineRequest> blocks = requests
        .where((r) => r.module == 'post' && r.operation == 'blockTag')
        .toList();
    expect(blocks, hasLength(1));
    final dynamic payload = blocks.first.payload is String
        ? jsonDecode(blocks.first.payload as String)
        : blocks.first.payload;
    expect(payload, <String, dynamic>{'tag': 'noise'});
  });

  test('unblockTag clears state and sends the tag', () async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: {
        'post.tagCounts': {
          'tags': <Object?>[],
          'blocked': <String>['noise'],
        },
        'post.unblockTag': <String, Object?>{},
      },
      onSend: requests.add,
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final sub = container.listen(blockedTagsProvider, (_, _) {});
    addTearDown(sub.close);

    // Let the initial load land before mutating, so it cannot overwrite
    // the optimistic update.
    for (
      int i = 0;
      i < 20 && container.read(blockedTagsProvider).isEmpty;
      i++
    ) {
      await Future<void>.delayed(Duration.zero);
    }

    final bool ok = await container
        .read(blockedTagsProvider.notifier)
        .unblockTag('noise');
    expect(ok, isTrue);
    expect(container.read(blockedTagsProvider), isEmpty);
    final List<EngineRequest> unblocks = requests
        .where((r) => r.module == 'post' && r.operation == 'unblockTag')
        .toList();
    expect(unblocks, hasLength(1));
    final dynamic payload = unblocks.first.payload is String
        ? jsonDecode(unblocks.first.payload as String)
        : unblocks.first.payload;
    expect(payload, <String, dynamic>{'tag': 'noise'});
  });

  test(
    'a failed block reverts the optimistic state and reports false',
    () async {
      // The provider's main correctness claim: the UI never claims a
      // block the store does not hold. Without the revert, a failed
      // persist leaves the tag in the list and the census striking it
      // through on a verdict the backend never armed.
      final engine = MockHyfaeEngine(
        responses: {
          'post.tagCounts': {
            'tags': <Object?>[],
            'blocked': <String>['seed'],
          },
        },
        failures: {
          'post.blockTag': <String, Object?>{'message': 'store full'},
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final sub = container.listen(blockedTagsProvider, (_, _) {});
      addTearDown(sub.close);

      for (
        int i = 0;
        i < 20 && container.read(blockedTagsProvider).isEmpty;
        i++
      ) {
        await Future<void>.delayed(Duration.zero);
      }

      final bool ok = await container
          .read(blockedTagsProvider.notifier)
          .blockTag('noise');
      expect(ok, isFalse);
      expect(
        container.read(blockedTagsProvider),
        <String>['seed'],
        reason: 'the optimistic add must revert to the previous list',
      );
    },
  );

  test(
    'a failed unblock reverts the optimistic state and reports false',
    () async {
      final engine = MockHyfaeEngine(
        responses: {
          'post.tagCounts': {
            'tags': <Object?>[],
            'blocked': <String>['noise'],
          },
        },
        failures: {
          'post.unblockTag': <String, Object?>{'message': 'store full'},
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final sub = container.listen(blockedTagsProvider, (_, _) {});
      addTearDown(sub.close);

      for (
        int i = 0;
        i < 20 && container.read(blockedTagsProvider).isEmpty;
        i++
      ) {
        await Future<void>.delayed(Duration.zero);
      }

      final bool ok = await container
          .read(blockedTagsProvider.notifier)
          .unblockTag('noise');
      expect(ok, isFalse);
      expect(
        container.read(blockedTagsProvider),
        <String>['noise'],
        reason: 'the optimistic removal must revert to the previous list',
      );
    },
  );

  test(
    'the entry guards: empty tag and already-blocked tag are no-ops',
    () async {
      final engine = MockHyfaeEngine(
        responses: {
          'post.tagCounts': {
            'tags': <Object?>[],
            'blocked': <String>['noise'],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final sub = container.listen(blockedTagsProvider, (_, _) {});
      addTearDown(sub.close);

      for (
        int i = 0;
        i < 20 && container.read(blockedTagsProvider).isEmpty;
        i++
      ) {
        await Future<void>.delayed(Duration.zero);
      }

      // Already-blocked short-circuits true without a second command.
      final bool again = await container
          .read(blockedTagsProvider.notifier)
          .blockTag('noise');
      expect(again, isTrue);
      expect(container.read(blockedTagsProvider), hasLength(1));

      // Empty tag short-circuits false, no command sent.
      final bool empty = await container
          .read(blockedTagsProvider.notifier)
          .blockTag('');
      expect(empty, isFalse);
    },
  );
}
