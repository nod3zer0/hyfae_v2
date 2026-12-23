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

/// The passkey vault's capability read, forwarded to the glue's memoized
/// promise. Null bridge (every `flutter test` build, a stale page) is the same
/// "no" the glue would answer for a browser without largeBlob: the row simply
/// does not appear, which is the absent-rather-than-disabled rule the demo
/// seed row already lives by.
Future<bool> passkeyVaultTakesAccountKey() async {
  final JSPromise<JSBoolean>? promise = hyfaeWorkerBridge
      ?.passkeyVaultAvailable;
  if (promise == null) return false;
  return (await promise.toDart).toDart;
}

/// The read, forwarded the same way. The glue's wire shape
/// (`{ok, secret}` / `{ok: false, unavailable?, error?}`) parses here, one
/// field at a time, the way `_DemoSeedWire` does one file over.
Future<String?> passkeyVaultReadAccountKey() async {
  final HyfaeWorkerBridge? bridge = hyfaeWorkerBridge;
  if (bridge == null) return null;
  final JSAny? raw = await bridge.passkeyLoadFromVault().toDart;
  if (raw == null) return null;
  final _PasskeyOutcome outcome = raw as _PasskeyOutcome;
  if (!outcome.ok.toDart) return null;
  final String? secret = outcome.secret?.toDart;
  if (secret == null || secret.trim().isEmpty) return null;
  return secret;
}

/// The write, through the same bridge call the glue exposes. The wire's three
/// answers (`ok`, `unavailable`, `error`) are exactly [PasskeyWrite]'s three.
Future<PasskeyWrite> savePasskeyVaultSecret({
  required String account,
  required String secret,
}) async {
  final HyfaeWorkerBridge? bridge = hyfaeWorkerBridge;
  if (bridge == null) return PasskeyWrite.unavailable;
  final JSAny? raw = await bridge.passkeySaveToVault(
    account.toJS,
    secret.toJS,
  ).toDart;
  if (raw == null) return PasskeyWrite.refused;
  final _PasskeyOutcome outcome = raw as _PasskeyOutcome;
  if (outcome.ok.toDart) return PasskeyWrite.kept;
  return outcome.unavailable?.toDart ?? false
      ? PasskeyWrite.unavailable
      : PasskeyWrite.refused;
}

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

/// The glue's passkey wire outcome, crossed without JSON: `{ok, secret?, id?}`
/// on a write's success, `{ok: false, unavailable?, error?}` on any refusal.
extension type _PasskeyOutcome._(JSObject _) implements JSObject {
  external JSBoolean get ok;
  external JSString? get secret;
  external JSBoolean? get unavailable;
}
