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

/// The web tier's answer to the one-tap demo: not offered. The wasm engine
/// the bridge loads is the same Go code, but the seed seam is native-only for
/// now (demo-account ticket 04's scope: the row a browser shows would have
/// to route through the worker, and a scripted showcase is the one account
/// a browser that already has accounts does not need). Absent rather than
/// disabled, the rule the extension's row and the keep-signed-in box follow:
/// a row that cannot run is a promise, not an affordance.
Future<bool> demoAccountAvailable() async => false;

/// Never called - [demoAccountAvailable] already said the row is absent on
/// this tier, so there is no tap that could reach here. Null rather than a
/// failure outcome, so the shape it shares with the native tier stays "no
/// seam" rather than "a seam that refuses".
Future<DemoSeedOutcome?> seedDemoAccount({bool force = false}) async => null;
