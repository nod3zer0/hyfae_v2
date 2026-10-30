// The browser tier of the account-store seam: IndexedDB, through the
// hyfaeWorkerBridge glue that owns it. Selected by
// account_store_seam.dart's conditional import; do not import directly.
//
// The database itself is web/hyfae_bridge.js's business — it is the half that
// can await a storage read, which the engine inside the worker cannot be
// (ADR 0037). This file only forwards.
import 'dart:js_interop';

import 'package:frontend/src/core/ffi/hyfae_worker_bridge.dart';

Future<void> adoptSealedKey(String pubkey, String hostBlob) async {
  final HyfaeWorkerBridge? bridge = hyfaeWorkerBridge;
  if (bridge == null) {
    // The bridge is what writes the envelope, so there is no fallback that
    // keeps the passphrase change: report it rather than returning as if the
    // write had happened somewhere.
    throw StateError(
      'hyfaeWorkerBridge is not installed — the new passphrase cannot be '
      'saved on this browser.',
    );
  }
  await bridge.setSealedKey(pubkey.toJS, hostBlob.toJS).toDart;
}

Future<String?> readLegacyMnemonic() async {
  final HyfaeWorkerBridge? bridge = hyfaeWorkerBridge;
  if (bridge == null) return null;
  final String? stored = (await bridge.readLegacyMnemonic().toDart)?.toDart;
  // An empty string and no entry are the same answer to the caller: there is
  // nothing to offer the restore path.
  if (stored == null || stored.trim().isEmpty) return null;
  return stored;
}

bool? lastBootKeyPersisted(String pubkey) =>
    hyfaeWorkerBridge?.keyPersistedFor(pubkey.toJS)?.toDart;
