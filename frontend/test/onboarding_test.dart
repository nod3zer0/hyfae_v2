import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:frontend/src/core/identity/identity_provider.dart';

void main() {
  test(
    'identityProvider resolves pubkey/npub from identity.whoami, with no user action',
    () async {
      // The new engine provisions its own identity automatically (a mnemonic
      // generated and persisted per data directory at first boot) and never
      // accepts a private key over the wire, unlike the old engine's
      // identity.generate/identity.restore — so onboarding is reduced to
      // waiting for this one query to resolve.
      final engine = MockHyfaeEngine(
        responses: {
          'identity.whoami': {'pubkey': 'deadbeef', 'npub': 'npub1deadbeef'},
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final identity = await container.read(identityProvider.future);

      expect(identity['pubkey'], 'deadbeef');
      expect(identity['nostrNpub'], 'npub1deadbeef');
    },
  );
}
