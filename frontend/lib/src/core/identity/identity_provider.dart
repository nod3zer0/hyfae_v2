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
    return {
      'pubkey': payload['pubkey'] as String,
      'nostrNpub': payload['npub'] as String,
    };
  }
}
