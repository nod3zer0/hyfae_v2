// The browser tier of the secret-store seam: no vault, one download. Selected by
// secret_store_seam.dart's conditional import; do not import directly.
//
// A page cannot reach an OS keyring - that is the tier's actual answer, and the
// reason this file exists instead of the io body gaining an `if`. What it does
// have, and what the desktop tier does not, is a way to hand the person a file:
// the same ADR 0040 artifact, arriving through the browser's own save path, which
// is a fine place to keep an encrypted key and a better one than a clipboard.
//
// The download goes through the bridge rather than being built here because this
// Dart code runs in the engine's Worker, and a Worker has no DOM: no anchor, no
// click, no save. hyfae_bridge.js is the half of this app that lives on the main
// thread and already owns everything the engine cannot reach from inside a
// synchronous Go call - IndexedDB, OPFS, and now the one anchor element a save
// needs.
import 'dart:js_interop';

import 'package:frontend/src/core/ffi/hyfae_worker_bridge.dart';
import 'package:frontend/src/core/ffi/secret_store_types.dart';

bool vaultSupported() => false;

Future<VaultWrite> saveVaultSecret({
  required VaultEntry entry,
  required String account,
  required String secret,
  required String label,
}) async {
  // Unreachable by construction - the screen asks vaultSupported() first and shows
  // the download on this tier - and still not allowed to be a quiet success,
  // because "the vault kept it" is a sentence this tier can never earn.
  return VaultWrite.refused;
}

bool vaultBackupDownloadable() => true;

Future<bool> downloadVaultBackup({
  required String filename,
  required String contents,
}) async {
  final JSBoolean? took = await hyfaeWorkerBridge
      ?.saveFile(filename.toJS, contents.toJS)
      .toDart;
  // `null` is the absent bridge (a page without the glue: the mock-engine path, a
  // stale index.html), which is a refusal and not an unknown - the difference
  // being that nobody should look for a stuck browser.
  return took?.toDart ?? false;
}
