import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/providers/author_profiles_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

const String _pubkey =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';

void main() {
  test('shared cache uses locally held kind-0 before profile.fetch', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'profile.get': <String, Object?>{
          'name': 'Alice',
          'avatarUrl': 'https://example.test/a.png',
        },
      },
      onSend: requests.add,
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final profile = await container.read(authorProfilesProvider).fetch(_pubkey);
    expect(profile?.name, 'Alice');
    expect(profile?.avatarUrl, 'https://example.test/a.png');
    expect(profile?.fetched, isTrue);
    expect(
      requests.map((request) => request.operation),
      <String>['get'],
      reason:
          'a locally held kind-0 must not spend profile.fetch on the network',
    );
  });

  test(
    'shared cache asks the network only when no local kind-0 is held',
    () async {
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'profile.get': <String, Object?>{},
          'profile.fetch': <String, Object?>{'fetched': 0},
        },
        onSend: requests.add,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final profile = await container
          .read(authorProfilesProvider)
          .fetch(_pubkey);
      expect(
        profile,
        isNotNull,
        reason:
            'requests=${requests.map((request) => '${request.module}.${request.operation}').toList()}',
      );
      expect(profile?.name, isNull);
      expect(profile?.fetched, isTrue);
      expect(requests.map((request) => request.operation), <String>[
        'get',
        'fetch',
        'get',
      ]);
      expect(requests[1].payload['pubkeys'], <String>[_pubkey]);
    },
  );

  test(
    'a profile fetched by the network ask is read back immediately',
    () async {
      final requests = <EngineRequest>[];
      final responses = <String, Map<String, Object?>>{
        'profile.get': <String, Object?>{},
        'profile.fetch': <String, Object?>{'fetched': 1},
      };
      final engine = MockHyfaeEngine(
        responses: responses,
        onSend: (EngineRequest request) {
          requests.add(request);
          // Stand in for the backend's synchronous ingest: by the time the
          // fetch command has been sent, profile.get can already answer.
          if (request.module == 'profile' && request.operation == 'fetch') {
            responses['profile.get'] = <String, Object?>{
              'name': 'Alice',
              'avatarUrl': 'https://example.test/a.png',
            };
          }
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final profile = await container
          .read(authorProfilesProvider)
          .fetch(_pubkey);
      expect(profile?.name, 'Alice');
      expect(profile?.avatarUrl, 'https://example.test/a.png');
      expect(profile?.fetched, isTrue);
      expect(requests.map((request) => request.operation), <String>[
        'get',
        'fetch',
        'get',
      ]);
    },
  );

  test('a richer wire seed patches a fetched-empty row', () async {
    final engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'profile.get': <String, Object?>{},
        'profile.fetch': <String, Object?>{'fetched': 0},
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final cache = container.read(authorProfilesProvider);
    final fetched = await cache.fetch(_pubkey);
    expect(fetched?.name, isNull);

    // The same author can arrive later on a feed row whose payload
    // carries the name. A fetched-empty cache row must not pin that
    // row as permanently anonymous.
    cache.seed(<String, Profile>{
      _pubkey: const Profile(
        pubkey: _pubkey,
        nickname: 'Alice',
        avatarUrl: 'https://example.test/a.png',
      ),
    });
    final patched = cache.of(_pubkey);
    expect(patched.name, 'Alice');
    expect(patched.avatarUrl, 'https://example.test/a.png');
    expect(patched.fetched, isTrue);
  });

  test('profile.updated replaces a cached name without refetching', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'profile.get': <String, Object?>{'name': 'Old Name'},
      },
      onSend: requests.add,
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final cache = container.read(authorProfilesProvider);
    expect((await cache.fetch(_pubkey))?.name, 'Old Name');
    requests.clear();

    engine.emit(
      const EngineEvent(
        type: 'notification',
        module: 'profile',
        operation: 'profile.updated',
        payload: <String, Object?>{
          'for': _pubkey,
          'payload': <String, Object?>{
            'pubkey': _pubkey,
            'name': 'New Name',
            'avatarUrl': '',
          },
        },
      ),
    );
    await Future<void>.delayed(Duration.zero);

    expect(cache.of(_pubkey).name, 'New Name');
    expect(requests, isEmpty, reason: 'the live patch must not re-query');
  });
}
