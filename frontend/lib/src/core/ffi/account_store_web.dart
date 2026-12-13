// The browser tier of the account-store seam: IndexedDB, through the
// hyfaeWorkerBridge glue that owns it. Selected by
// account_store_seam.dart's conditional import; do not import directly.
//
// The database itself is web/hyfae_bridge.js's business — it is the half that
// can await a storage read, which the engine inside the worker cannot be
// (ADR 0037). This file only forwards.
import 'dart:js_interop';

import 'package:frontend/src/core/ffi/account_slot.dart';
import 'package:frontend/src/core/ffi/hyfae_worker_bridge.dart';

/// The bridge's public-half slot record, crossed without JSON: the bridge
/// answers live objects, and the envelope is never on them (hyfae_bridge.js's
/// `publicSlots` is the projection).
extension type _SlotRecord._(JSObject _) implements JSObject {
  external JSString? get pubkey;
  external JSString? get pubkey8;
  external JSString? get mode;
  external JSString? get displayName;
  external JSString? get avatarUrl;
}

Future<List<AccountSlot>> listAccountSlots() async {
  final HyfaeWorkerBridge? bridge = hyfaeWorkerBridge;
  if (bridge == null) return const <AccountSlot>[];
  try {
    final JSAny? raw = await bridge.slots().toDart;
    if (raw == null || !raw.isA<JSArray>()) return const <AccountSlot>[];
    final List<AccountSlot> slots = <AccountSlot>[];
    for (final JSAny? entry in (raw as JSArray).toDart) {
      if (entry == null || !entry.isA<JSObject>()) continue;
      final _SlotRecord r = entry as _SlotRecord;
      final AccountSlot slot = AccountSlot.fromWire(<String, Object?>{
        'pubkey': r.pubkey?.toDart,
        'pubkey8': r.pubkey8?.toDart,
        'mode': r.mode?.toDart,
        'displayName': r.displayName?.toDart,
        'avatarUrl': r.avatarUrl?.toDart,
      });
      if (slot.pubkey.isNotEmpty) slots.add(slot);
    }
    return slots;
  } on Object {
    // See the seam's contract: an unreadable store is "no list", not a crash.
    return const <AccountSlot>[];
  }
}

Future<void> deleteAccountSlot(String pubkey) async {
  final HyfaeWorkerBridge? bridge = hyfaeWorkerBridge;
  if (bridge == null) {
    throw StateError('hyfaeWorkerBridge is not installed');
  }
  final bool deleted = (await bridge.deleteAccount(pubkey.toJS).toDart).toDart;
  if (!deleted) {
    throw StateError('the browser refused account deletion');
  }
}

Future<void> adoptSealedKey(
  String pubkey,
  String hostBlob, {
  String? passphrase,
}) async {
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
  // The new passphrase travels with the envelope it goes with, so the glue can
  // renew this account's saved sign-in in the same breath (ADR 0044). Empty
  // rather than null on the way over: the glue tests for a string it can wrap.
  await bridge
      .setSealedKey(pubkey.toJS, hostBlob.toJS, (passphrase ?? '').toJS)
      .toDart;
}

bool canKeepSignedIn() => hyfaeWorkerBridge?.canKeepSignedIn ?? false;

/// The glue's one-shot note, forwarded verbatim — including the one-shot part,
/// which is why this is a plain read rather than a provider: a cached answer is
/// the opposite of what the caller asked for.
bool takeResumeNote() => hyfaeWorkerBridge?.takeResumeNote() ?? false;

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

/// The bridge's demo wire outcome, crossed without JSON: the JS side
/// answers plain objects (`{ok, pubkey, pubkey8}` or `{ok: false,
/// unavailable, error}`), and the parsing this file owes the seam is the
/// same two-answer shape the native tier reads out of a string.
extension type _DemoSeedWire._(JSObject _) implements JSObject {
  external JSBoolean get ok;
  external JSString? get pubkey;
  external JSString? get error;
  external JSBoolean? get unavailable;
}

/// The web tier's answer to the one-tap demo (demo-account ticket 06):
/// the glue's own advertisement. hyfae_bridge.js and hyfae.wasm are one
/// build, so the glue knowing the seam is the honest probe - the web
/// twin of the native library's defensive `hy_demo_seed` lookup. False
/// only where the bridge itself is absent (every `flutter test` tier),
/// which is the row simply not appearing there.
Future<bool> demoAccountAvailable() async =>
    hyfaeWorkerBridge?.demoSeedAvailable ?? false;

/// The web tier's seed: the bridge spawns a dedicated one-shot worker,
/// runs the wasm seeder's two stages around the OPFS pre-open, persists
/// the slot record its Go half cannot write, and answers. A stale
/// pairing (this glue newer than the wasm it loaded) answers
/// `unavailable`, which maps to null - the shape the seam shares with
/// the native tier, "this tier cannot", never a failure sentence the
/// reader could act on: the availability probe already hid the row, so
/// this is the never-tapped path rather than a refusal.
Future<DemoSeedOutcome?> seedDemoAccount({bool force = false}) async {
  final HyfaeWorkerBridge? bridge = hyfaeWorkerBridge;
  if (bridge == null || !bridge.demoSeedAvailable) return null;
  try {
    final JSAny? raw = await bridge.demoSeed(force).toDart;
    if (raw == null || !raw.isA<JSObject>()) {
      return const DemoSeedOutcome.failed('unreadable seed answer');
    }
    final _DemoSeedWire wire = raw as _DemoSeedWire;
    if (wire.unavailable?.toDart ?? false) return null;
    if (wire.ok.toDart) {
      return DemoSeedOutcome.ok(pubkey: wire.pubkey?.toDart ?? '');
    }
    return DemoSeedOutcome.failed(
      wire.error?.toDart ?? 'the seed was refused without a reason',
    );
  } on Object {
    return const DemoSeedOutcome.failed('the seed call itself failed');
  }
}
