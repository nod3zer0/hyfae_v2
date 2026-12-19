// The default arm of the secret-store seam: this tier keeps nothing. Selected by
// secret_store_seam.dart's conditional import when there is neither dart:io nor
// dart:js_interop; do not import directly.
//
// In the builds this app ships today the arm is not reached - a desktop has
// dart:io and gets the keyring body, a browser has js_interop and gets the
// download - which is exactly why it is worth having. The conditional import needs
// a default, and the two candidates were this file and secret_store_io.dart.
// Defaulting to io would send an unbuilt-for tier into a keyring call nobody had
// run, on a screen whose whole job is to be truthful about where a secret is.
// Defaulting to none sends it to "this device keeps nothing", which is a thing the
// screen can say out loud and still leaves the user the paper path and the text
// they can paste wherever they keep secrets. Wrong on the side of under-promising
// is the only wrong that is recoverable here.

import 'package:frontend/src/core/ffi/secret_store_types.dart';

bool vaultSupported() => false;

Future<VaultWrite> saveVaultSecret({
  required VaultEntry entry,
  required String account,
  required String secret,
  required String label,
}) async => VaultWrite.refused;

bool vaultBackupDownloadable() => false;

Future<bool> downloadVaultBackup({
  required String filename,
  required String contents,
}) async => false;

// The passkey vault rides the browser tier only (ADR 0040 amendment,
// 2026-12-19); the default arm keeps nothing and says so, the same posture
// every answer in this file takes.

Future<bool> passkeyVaultTakesAccountKey() async => false;

Future<String?> passkeyVaultReadAccountKey() async => null;

Future<PasskeyWrite> savePasskeyVaultSecret({
  required String account,
  required String secret,
}) async => PasskeyWrite.unavailable;
