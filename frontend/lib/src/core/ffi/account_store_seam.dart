// The account-store seam (user-testing ticket 05): the platform-agnostic
// selector for the one piece of the account the app cannot reach through the
// engine — the browser's own storage.
//
// The real bodies live in account_store_web.dart (js_interop calls into
// hyfaeWorkerBridge, which owns IndexedDB on the main thread) and
// account_store_none.dart (native/test tier: nothing to do, because the Go
// side reads and writes `DataDir/identity.sealed.json` itself). Do not import
// the implementations directly — this file is the conditional import, the
// engine_factory and identity_mode pattern.
//
// Why a seam and not a method on HyfaeEngine: on the native tiers a passphrase
// change is already durable by the time the response arrives, and there is no
// legacy plaintext key to find, so a tier-invariant interface would have to
// carry methods whose only honest body on two of three tiers is "not
// applicable here". Two files that differ because their storage differs is the
// same shape ADR 0037 gives the Go side (keyStore, installSealedKey).
import 'package:flutter/foundation.dart' show debugPrint;

import 'account_slot.dart';
import 'account_store_session.dart';
import '../../../shared/telemetry/telemetry_service.dart';
import 'account_store_none.dart'
    if (dart.library.js_interop) 'account_store_web.dart'
    as impl;

export 'account_slot.dart' show AccountSlot, DemoSeedOutcome;

/// The passphrase the demo account's sealed envelope uses — public by
/// design, and the same constant the Go side seals with (demo-account
/// ticket 03's threat-model note: the demo signs nothing of value and its
/// content is 100% scripted, so a known phrase costs nothing and buys
/// zero-friction re-login on every device).
const String kDemoPassphrase = 'demo-mushroom-grove';

/// Whether this tier can offer the one-tap demo account at all: the native
/// library exports `hy_demo_seed`, and the web tier's glue answers its own
/// advertisement (demo-account ticket 06: hyfae_bridge.js and hyfae.wasm
/// are one build, so the glue knowing the seam is the honest probe).
/// A variable rather than a function of its own, for the reason
/// [takeResumeNote] gives - the call site is the thing a widget test has to
/// be able to see, and the body below answers false on the tier every widget
/// test runs on (no `.so` under `flutter test`, so the honest native answer
/// is false there too).
Future<bool> Function() demoAccountAvailable = impl.demoAccountAvailable;

/// Seeds (or, with [force], re-seeds) the scripted demo account: real
/// engines over a fake wire, a real slot, a public passphrase - into this
/// device's documents directory on native (`hy_demo_seed`), into OPFS via
/// a dedicated one-shot worker on the web. The gate owns the busy and
/// failure faces; this answers the outcome or null when the tier has no
/// seam (which [demoAccountAvailable] already said, so null is the
/// never-tapped path rather than a silent refusal).
Future<DemoSeedOutcome?> Function({bool force}) seedDemoAccount =
    impl.seedDemoAccount;

/// Adopts [hostBlob] — the envelope the engine returned in an
/// `identity.changePassword` response — as [pubkey]'s key on this device, on
/// the tier where the host owns the storage.
///
/// The pubkey names which account record took the change (multi-account
/// ticket 03): a browser holding several must not guess which envelope a
/// passphrase change replaced, and an unlocked engine opens exactly one
/// account, so the caller cannot be wrong about whose key it changed.
///
/// [passphrase] is the new passphrase, so that the same write can renew this
/// account's saved sign-in (ADR 0044): a wrap left holding the old one is not a
/// resume, it is a refusal waiting for the next reload. Passing it renews an
/// enrolment that already exists and never creates one — the ask lives on the
/// gate, not in a settings sheet (ADR 0040's rule). Omit it and only the
/// envelope changes, which is what the native tiers do anyway.
///
/// Throws if the write fails: a passphrase change that did not land must not be
/// reported as one that did, and on this tier the response is the only copy of
/// the new envelope. Returns immediately on the native tiers, where the change
/// was durable before the response was built.
Future<void> adoptSealedKey(
  String pubkey,
  String hostBlob, {
  String? passphrase,
}) => impl.adoptSealedKey(pubkey, hostBlob, passphrase: passphrase);

/// Whether this browser could keep a passphrase for the reader (ADR 0044):
/// WebCrypto, and a place to put it. The account gate's input for whether to
/// offer "keep me signed in on this browser" at all — false and the row is
/// absent, not greyed out, the rule the extension's row settled one ticket
/// earlier. False on every native tier, where the honest answer to "stay signed
/// in" is that the key already lives on the machine its owner is sitting at.
bool canKeepSignedIn() => impl.canKeepSignedIn();

/// Whether this browser just threw away a saved sign-in it could not open
/// (ADR 0044), and — because the sentence is about one event on one load — the
/// only time it will say so. The gate reads it once when it builds.
///
/// A variable holding the function rather than a function of its own, for the
/// reason `holdSession` in `identity_mode_seam.dart` gives: the call site is the
/// thing a test has to be able to see, and the body below answers false on the
/// tier every widget test runs on.
bool Function() takeResumeNote = impl.takeResumeNote;

/// The pre-ticket-05 plaintext mnemonic this browser holds, or null when there
/// is none — the legacy-key screen's input, and always null on the native tiers
/// where the legacy key was a file the engine names in its own refusal.
///
/// Read-only by contract: the engine refuses to accept that key as a key, so
/// the only thing the app does with it is offer it to the restore path, which
/// adopts the words as a phrase the user typed and seals them.
Future<String?> readLegacyMnemonic() => impl.readLegacyMnemonic();

/// Whether the last boot's newly sealed key for [pubkey] actually reached
/// storage: false when it did not, null when the boot produced no key at
/// all (or sealed a different account's). The recovery screen uses false to
/// warn that a reload will find no account. Per account since ticket 03: a
/// browser holding several must be able to say which one it would forget.
bool? lastBootKeyPersisted(String pubkey) => impl.lastBootKeyPersisted(pubkey);

/// The accounts this device holds, readable while fully locked - the account
/// picker's input (multi-account ticket 04). Both tiers answer the same
/// public-half records (see [AccountSlot]); the native tier asks the engine
/// itself (`hy_slots_json` needs no boot, which is precisely the state the
/// question matters in), the browser tier asks its IndexedDB glue.
///
/// A store that will not read answers an empty list, not an error: the picker
/// degrades to the bare passphrase gate rather than crashing on the one
/// question it cannot re-ask while locked.
Future<List<AccountSlot>> listAccountSlots() => impl.listAccountSlots();

/// Deletes [pubkey] and its local data from this device, never from Nostr.
/// The browser bridge shuts its worker down before touching OPFS; native
/// callers shut an active engine down first and the native ABI refuses a live
/// account. The saved sign-in is revoked only after storage deletion succeeds.
Future<void> _deleteAccountSlot(String pubkey) async {
  await impl.deleteAccountSlot(pubkey);
  // Account deletion is also the telemetry pseudonym boundary: pending data
  // from the deleted account is dropped and later activity gets a fresh ID.
  // A telemetry-store failure cannot turn a completed account deletion into a
  // reported failure, so keep the best-effort boundary separate from storage.
  try {
    await TelemetryService.instance.rotateInstallId();
  } on Object catch (error) {
    debugPrint('telemetry rotation after account deletion failed: $error');
  }
  final String pubkey8 = pubkey.length >= 8 ? pubkey.substring(0, 8) : pubkey;
  await forgetResume(pubkey8);
}

/// Assignable for widget tests, matching [seedDemoAccount] and [takeResumeNote].
Future<void> Function(String pubkey) deleteAccountSlot = _deleteAccountSlot;
