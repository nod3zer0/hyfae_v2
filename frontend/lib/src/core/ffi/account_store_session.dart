// The native tier's stay-signed-in store (ADR 0044's native sibling): the
// passphrase that just opened the account, wrapped in Android Keystore /
// iOS Keychain hardware-backed storage, keyed per account the way the web
// tier keys its IndexedDB rows.
//
// The threat model is ADR 0044's own: the adversary is opportunistic — an
// unlocked phone is in scope by definition (the reader has to have unlocked
// it to use the app), and what enrollment buys back is exactly what every
// "keep me signed in" checkbox buys: the account opens without the typed
// passphrase until the reader logs OUT. The explicit logout is the boundary
// this store honors: forgetAllResume clears every row, so "logged out" means
// the passphrase is asked again, while an app kill or a background death
// (the OS reclaiming the process) resumes.
//
// Every call degrades quietly: an unreadable store is "no resume", not an
// error state — the gate shows its passphrase form and nothing is lost.

import 'dart:io' show Platform;

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

const String _resumePrefix = 'resume:';
const String _lastBootKey = 'resume-last-boot';
const FlutterSecureStorage _storage = FlutterSecureStorage();

/// Whether this platform can keep the reader signed in at all. The web tier
/// answers through its bridge; the native tier answers true on the mobile
/// platforms where hardware-backed storage exists. Desktop keeps the ADR
/// 0044-none stance (its gate offers no box) until a tier-appropriate store
/// is chosen for it — a false here is the absent-rather-than-disabled rule,
/// not a half-feature.
bool nativeCanKeepSignedIn() {
  if (kIsWeb) return false;
  try {
    return Platform.isAndroid || Platform.isIOS;
  } on Object {
    return false;
  }
}

/// Remembers the passphrase that just opened [pubkey8], and marks that
/// account the one a silent boot tries first.
Future<void> rememberResume(String pubkey8, String passphrase) async {
  if (!nativeCanKeepSignedIn() || pubkey8.isEmpty || passphrase.isEmpty) {
    return;
  }
  try {
    await _storage.write(key: '$_resumePrefix$pubkey8', value: passphrase);
    await _storage.write(key: _lastBootKey, value: pubkey8);
  } on Object {
    // Enrollment that could not land is the convenience lost, discovered
    // as one more passphrase ask — never a failure surface.
  }
}

/// The last account this device enrolled (or booted) under, for the
/// single-account silent boot to try.
Future<String?> resumeLastPubkey8() async {
  if (!nativeCanKeepSignedIn()) return null;
  try {
    return await _storage.read(key: _lastBootKey);
  } on Object {
    return null;
  }
}

/// The remembered passphrase for [pubkey8], or null when none was enrolled.
Future<String?> resumePassphrase(String pubkey8) async {
  if (!nativeCanKeepSignedIn() || pubkey8.isEmpty) return null;
  try {
    return await _storage.read(key: '$_resumePrefix$pubkey8');
  } on Object {
    return null;
  }
}

/// Drops one account's row — the wrong-passphrase path (a stale row must
/// not survive to be retried forever).
Future<void> forgetResume(String pubkey8) async {
  if (!nativeCanKeepSignedIn() || pubkey8.isEmpty) return;
  try {
    await _storage.delete(key: '$_resumePrefix$pubkey8');
    final String? last = await _storage.read(key: _lastBootKey);
    if (last == pubkey8) {
      await _storage.delete(key: _lastBootKey);
    }
  } on Object {
    // Nothing to recover here either: a row that will not delete is
    // functionally the stale row the boot failure already abandons.
  }
}

/// Drops every row — the explicit logout. "Logged out" under ADR 0037 is
/// the node stopped and the gate back in front; with enrollment in play,
/// the promise that logout asks for the passphrase again is what makes the
/// checkbox honest.
Future<void> forgetAllResume() async {
  if (!nativeCanKeepSignedIn()) return;
  try {
    final Map<String, String> all = await _storage.readAll();
    for (final String key in all.keys) {
      if (key.startsWith(_resumePrefix) || key == _lastBootKey) {
        await _storage.delete(key: key);
      }
    }
  } on Object {
    // Same degraded quiet as the rest.
  }
}
