import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../shared/engine/engine_helper.dart';
import '../../../../shared/engine_provider.dart';
import '../contracts/backend_endpoints.dart';

/// The running node's own public identity. Unlike the old engine, the new
/// one never accepts a private key over the wire and provisions its
/// identity automatically (a mnemonic generated and persisted per data
/// directory at first boot) — so there is nothing left for the app to
/// generate, restore, or log out of. This provider only ever surfaces
/// what identity.whoami reports; build() never resolves to null.
final identityProvider = AsyncNotifierProvider<IdentityNotifier, Map<String, dynamic>>(IdentityNotifier.new);

class IdentityNotifier extends AsyncNotifier<Map<String, dynamic>> {
  @override
  Future<Map<String, dynamic>> build() async {
    final payload = await EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.identityModule,
      operation: BackendEndpoints.identityWhoami,
    );
    // Null-safe reads with a legible error: this provider gates the
    // whole app shell, so a shape-drifted response (or a mock engine
    // answering with an ack) must surface as a named problem, not the
    // raw "Null is not a subtype of type String" (ticket 35).
    final pubkey = payload['pubkey'];
    final npub = payload['npub'];
    if (pubkey is! String || npub is! String) {
      throw Exception(
        'identity.whoami returned an unexpected shape '
        '(pubkey: $pubkey, npub: $npub) — is the real engine loaded?',
      );
    }
    return {
      'pubkey': pubkey,
      'nostrNpub': npub,
    };
  }
}
