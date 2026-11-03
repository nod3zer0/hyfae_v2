// The native/test tier of the account-store seam: there is nothing here to
// store, because the key was never the app's to hold. Selected by
// account_store_seam.dart's conditional import; do not import directly.
//
// The engine reads and writes `DataDir/identity.sealed.json` itself, inside the
// same call that changed the passphrase, and returns an error if the write
// failed — so the durability the browser tier has to arrange host-side is
// already arranged here, and a legacy plaintext key on this tier was a *file*,
// which the engine names in its own refusal instead of the app going looking.
// Returning quietly is accurate on both counts, which is what the seam's
// doc comments promise; it is not a swallowed write.

import 'dart:convert';

import 'package:path_provider/path_provider.dart';

import 'package:frontend/src/core/ffi/account_slot.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_loader.dart';

Future<void> adoptSealedKey(
  String pubkey,
  String hostBlob, {
  String? passphrase,
}) async {
  // The envelope on this tier is whatever the engine already wrote to disk.
  // Nothing to adopt — and the boot request carries no blob for exactly this
  // reason, so no caller can be waiting on a write that did not happen. The
  // passphrase argument goes with the browser's saved sign-in, which is the
  // next two members' subject.
}

/// ADR 0044: nothing to keep it in, because the tier has no browser. The sealing
/// passphrase here lives where its owner's key already lives — a file on the
/// machine, guarded by whatever that machine is guarded by — so "stay signed in
/// on this device" describes today, not a change this tier could make. The gate
/// therefore offers no box, which is the absent-rather-than-disabled rule and not
/// a feature left unimplemented.
bool canKeepSignedIn() => false;

/// Nothing was ever saved, so nothing was thrown away (ADR 0044). Also the body
/// every widget test gets unless it assigns over the seam's variable — which is
/// why the gate's resume sentence never appears in a test by accident.
bool takeResumeNote() => false;

Future<String?> readLegacyMnemonic() async => null;

bool? lastBootKeyPersisted(String pubkey) => null;

/// The native tier's listing... is the app asking the engine library directly:
/// `hy_slots_json` answers without a boot, which is exactly the state the
/// picker runs in (multi-account ticket 04). So unlike its neighbors in this
/// file this one is not a no-op - it only LOOKS like this file's theme:
/// "the host cannot help here" is still true, because the engine is the host.
Future<List<AccountSlot>> listAccountSlots() async {
  try {
    // The directory first, because under flutter test this is the ONLY call
    // that knows there is nothing to list: the test binding never answers an
    // unmocked platform channel, so without a mock the listing hangs here
    // instead of erroring, and keeping the hang at this line keeps every
    // defer-to-the-listing test's fix in one place (a path_provider mock or
    // an accountSlotsProvider override), never at the FFI below.
    final dir = await getApplicationDocumentsDirectory();
    final HyfaeBindings bindings = HyfaeBindings(
      const HyfaeLibraryLoader().load(),
    );
    final String? json = bindings.slotsJson(dir.path);
    if (json == null) return const <AccountSlot>[];
    return accountSlotsFromJson(json);
  } on Object {
    // The seam's contract: an unreadable store (or a library that predates
    // the listing) is "no list", and the gate falls back to today's bare
    // passphrase form instead of inheriting a storage problem.
    return const <AccountSlot>[];
  }
}

/// The native tier's demo availability is the library's own answer: does
/// the loaded `.so` export `hy_demo_seed`? False under `flutter test` (no
/// library to open), which is the row simply not appearing there - the
/// widget tests that stage it assign over the seam variable instead.
Future<bool> demoAccountAvailable() async {
  try {
    final HyfaeBindings bindings = HyfaeBindings(
      const HyfaeLibraryLoader().load(),
    );
    return bindings.demoSeedOffered;
  } on Object {
    return false;
  }
}

/// The native tier's seed: the engine library itself, over the same
/// documents directory the listing reads. The directory resolves first for
/// the same reason it does in [listAccountSlots] - under `flutter test` the
/// platform channel never answers, so a test that forgets to override this
/// seam variable hangs here rather than somewhere the FFI gets blamed for.
Future<DemoSeedOutcome?> seedDemoAccount({bool force = false}) async {
  try {
    final dir = await getApplicationDocumentsDirectory();
    final HyfaeBindings bindings = HyfaeBindings(
      const HyfaeLibraryLoader().load(),
    );
    final String? json = bindings.demoSeed(
      jsonEncode(<String, Object?>{'dataDir': dir.path, 'force': force}),
    );
    // A library from before the symbol: the availability check already
    // hides the row, so this is unreachable rather than a refusal - but a
    // null here is still the honest "this tier cannot", never a failure
    // sentence the reader could act on.
    if (json == null) return null;
    final Object? decoded = jsonDecode(json);
    if (decoded is! Map) {
      return const DemoSeedOutcome.failed('unreadable seed answer');
    }
    final Map<String, Object?> answer = decoded.cast<String, Object?>();
    if (answer['ok'] == true) {
      return DemoSeedOutcome.ok(pubkey: (answer['pubkey'] as String?) ?? '');
    }
    return DemoSeedOutcome.failed(
      (answer['error'] as String?) ?? 'seed refused without a reason',
    );
  } on Object {
    return const DemoSeedOutcome.failed('the seed call itself failed');
  }
}
