import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// The follow list (ticket 25): who the local user follows, read
/// through the follow module's list op. This replaces the old
/// network.graph.get read against the never-existent "network" module —
/// the fake-fabricated graph data is gone with it.
///
/// A Follow is a one-way, public declaration of interest (kind-3);
/// it is not a Friendship, which is bilateral and consented and has
/// its own provider (friendship_provider.dart). Consumers that need
/// "people I know" for chat pickup use this list.
final followsProvider = FutureProvider<List<String>>((ref) async {
  final payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: BackendEndpoints.followModule,
    operation: BackendEndpoints.followList,
  );

  final Object? pubkeysRaw = payload['pubkeys'];
  final List<String> pubkeys = <String>[];
  if (pubkeysRaw is List) {
    for (final dynamic raw in pubkeysRaw) {
      final String pubkey = raw.toString();
      if (pubkey.isNotEmpty) {
        pubkeys.add(pubkey);
      }
    }
  }
  return pubkeys;
}, retry: (_, _) => null);
