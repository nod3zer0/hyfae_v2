import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/providers/author_profiles_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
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
      ]);
      expect(requests.last.payload['pubkeys'], <String>[_pubkey]);
    },
  );
}
