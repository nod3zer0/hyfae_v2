import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../../../shared/engine_provider.dart';

final identityProvider = AsyncNotifierProvider<IdentityNotifier, Map<String, dynamic>?>(IdentityNotifier.new);

class IdentityNotifier extends AsyncNotifier<Map<String, dynamic>?> {
  static const _mnemonicKey = 'hyfae_identity_mnemonic';
  static const _nostrNpubKey = 'hyfae_identity_nostr_npub';
  static const _nostrPrivKey = 'hyfae_identity_nostr_priv';
  static const _yggPubKey = 'hyfae_identity_ygg_pub';

  @override
  Future<Map<String, dynamic>?> build() async {
    final prefs = await SharedPreferences.getInstance();
    final mnemonic = prefs.getString(_mnemonicKey);
    final nostrNpub = prefs.getString(_nostrNpubKey);
    final nostrPriv = prefs.getString(_nostrPrivKey);
    final yggPub = prefs.getString(_yggPubKey);

    if (mnemonic != null && nostrNpub != null) {
      if (nostrPriv != null) {
        final engine = ref.read(engineProvider);
        final req = EngineRequest(
          module: 'identity',
          operation: 'restore',
          requestId: DateTime.now().microsecondsSinceEpoch,
          type: EngineOperationType.command,
          payload: {'nsec': nostrPriv},
        );
        await engine.send(req);
      }
      return {
        'mnemonic': mnemonic,
        'nostrNpub': nostrNpub,
        'nostrPriv': nostrPriv,
        'yggPubKey': yggPub,
      };
    }
    return null;
  }

  Future<void> generateIdentity() async {
    state = const AsyncValue.loading();
    try {
      final engine = ref.read(engineProvider);

      // We listen for the upcoming result from the engine event stream.
      final futureEvent = engine.events.firstWhere(
        (event) => event.module == 'identity' && event.operation == 'generate' && event.type == 'result',
      );

      final req = const EngineRequest(
        module: 'identity',
        operation: 'generate',
        requestId: 1,
        type: EngineOperationType.command,
        payload: {},
      );
      final int status = await engine.send(req);
      if (status != 0) {
        throw Exception('Failed to send identity.generate request (status: $status).');
      }

      // Wait for the response event
      final event = await futureEvent.timeout(const Duration(seconds: 10));

      final payload = Map<String, dynamic>.from(event.payload);
      final mnemonic = payload['mnemonic'] as String;
      final nostrNpub = payload['nostrNpub'] as String;
      final nostrPriv = payload['nostrPriv'] as String;
      final yggPubKey = payload['yggPubKey'] as String;

      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(_mnemonicKey, mnemonic);
      await prefs.setString(_nostrNpubKey, nostrNpub);
      await prefs.setString(_nostrPrivKey, nostrPriv);
      await prefs.setString(_yggPubKey, yggPubKey);

      state = AsyncValue.data(payload);
    } catch (e, st) {
      state = AsyncValue.error(e, st);
    }
  }

  Future<void> logout() async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.remove(_mnemonicKey);
    await prefs.remove(_nostrNpubKey);
    await prefs.remove(_nostrPrivKey);
    await prefs.remove(_yggPubKey);
    state = const AsyncValue.data(null);
  }
}
