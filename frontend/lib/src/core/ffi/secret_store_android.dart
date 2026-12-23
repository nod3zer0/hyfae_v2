// Android's half of the secret-store seam (ADR 0040), dispatched to from
// secret_store_io.dart's runtime Platform.isAndroid check — dart.library.io
// is true on every native tier, so the compile-time conditional import in
// secret_store_seam.dart cannot tell Android and Linux apart; that split
// has to happen here, at runtime.
//
// Why a plugin here when secret_store_io.dart's own doc explains why one
// was rejected for Linux: the reasoning there was "a dependency priced
// against nothing" — libsecret has no per-item access control to gate a
// fresh-authentication read on, so flutter_secure_storage would buy Linux
// nothing it does not already have via secret-tool. Android is the
// opposite case: EncryptedSharedPreferences is backed by the Android
// Keystore, which can be hardware-backed (TEE/StrongBox) where the device
// supports it — a real, OS-enforced guarantee a hand-rolled MethodChannel
// against android.security.keystore would also need to reach, so the
// maintained plugin is the cheaper way to the same place, not a shortcut
// past it.
//
// What the vault here is and is not, since the copy has to be honest about
// it, same as the Linux doc: an entry lands in Keystore-backed storage,
// readable by this app's own UID. It is not a plaintext file a backup job
// carries off unnoticed, which is the exposure ADR 0040 writes against. It
// is not a second factor: this app, running as itself, can read it back —
// EncryptedSharedPreferences does not gate reads on biometric/device-credential
// re-authentication the way a `setUserAuthenticationRequired` Keystore key
// would, so the consent sentence in the dialog should keep talking about a
// compromised password manager rather than promising a second factor this
// tier does not enforce.
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import 'secret_store_types.dart';

// v10 migrates the old EncryptedSharedPreferences store to maintained
// ciphers. Preserve a backup for that migration, and never let a read error
// reset the vault behind the user's back: the callers below report an
// unreadable value as refused or unconfirmed instead.
// encryptedSharedPreferences is gone in v10 (the parameter is ignored);
// the library migrates the legacy store to maintained ciphers on first
// access, which is the comment above's migration path.
const FlutterSecureStorage _storage = FlutterSecureStorage(
  aOptions: AndroidOptions(
    resetOnError: false,
    migrateWithBackup: true,
  ),
);

/// This tier has a Keystore-backed vault, unconditionally — the write
/// below is where a real-device refusal (a corrupted keystore, a very old
/// device) would surface, matching secret_store_io.dart's own "the button
/// is offered, the refusal comes from the write" stance.
bool vaultSupported() => true;

Future<VaultWrite> saveVaultSecret({
  required VaultEntry entry,
  required String account,
  required String secret,
  required String label,
}) async {
  final String key = _key(entry: entry, account: account);
  try {
    await _storage.write(key: key, value: secret);
  } catch (_) {
    // Includes the plugin's channel never answering (no Keystore, a
    // corrupted entry EncryptedSharedPreferences cannot decrypt its own
    // master key for): this tier does not have a vault right now, same
    // reporting shape as secret-tool not existing on Linux.
    return VaultWrite.refused;
  }

  final String? readBack;
  try {
    readBack = await _storage.read(key: key);
  } catch (_) {
    // The write call returned without throwing but the confirmation read
    // could not be performed — the same "wrote, cannot confirm" neighbour
    // secret_store_io.dart reports as unconfirmed rather than guessing.
    return VaultWrite.unconfirmed;
  }
  return readBack == secret ? VaultWrite.kept : VaultWrite.refused;
}

/// No download on this tier either: a file written outside app-private
/// storage needs a storage-access-framework picker this seam does not
/// have wired, and app-private storage is not a place the user could
/// find and move off-device, which is the whole point of a backup copy.
bool vaultBackupDownloadable() => false;

Future<bool> downloadVaultBackup({
  required String filename,
  required String contents,
}) async => false;

/// The key an entry is filed under. flutter_secure_storage is a flat
/// key-value store (no multi-attribute lookup the way secret-tool has),
/// so the account is folded into the key itself rather than filed as a
/// separate attribute — same `unknown`-for-empty convention
/// secret_store_io.dart uses, so two accounts on one device never share
/// an entry and a caller that could not name one still gets a deterministic
/// slot rather than a silently shared one.
String _key({required VaultEntry entry, required String account}) =>
    'hyfae:${entry.attribute}:${account.isEmpty ? 'unknown' : account}';

// The passkey vault is the browser tier's ride (ADR 0040 amendment,
// 2026-12-19): this tier has the Keystore-backed vault above, which is the
// store a passkey provider imitates. Both answers are tier facts rather than
// stubs.

Future<bool> passkeyVaultTakesAccountKey() async => false;

Future<String?> passkeyVaultReadAccountKey() async => null;

Future<PasskeyWrite> savePasskeyVaultSecret({
  required String account,
  required String secret,
}) async => PasskeyWrite.unavailable;
