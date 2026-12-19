import 'dart:convert';

import 'package:frontend/src/core/contracts/backend_contracts.dart';

/// The transport seam every frontend module talks to. Implementations:
///
/// - [FfiHyfaeEngine] (ffi_hyfae_engine.dart, native only): the cgo
///   .so/.dylib/.dll through dart:ffi.
/// - [WasmHyfaeEngine] (wasm_hyfae_engine.dart, web only): the Go wasm
///   module in its Worker through the hyfaeWorkerBridge glue.
/// - [MockHyfaeEngine] (mock_hyfae_engine.dart): the scripted in-process
///   engine — the test double AND the degraded-mode fallback the bootstrap
///   ships when the real engine fails to load (bootstrap.dart's
///   loud-banner path; removing it white-screens that path). Its header
///   names the demo it seeds (ticket 35).
///
/// Which implementation a build gets is decided once, in
/// engine_factory_stub.dart's conditional import; nothing else in the
/// app is platform-aware.
abstract class HyfaeEngine {
  Stream<EngineEvent> get events;

  /// Boots this engine. Which account it boots *with* is fixed at
  /// construction, by the [BootRequest] the platform factory was given, and
  /// not here: a passphrase is an input to existence, not a command to a
  /// running node (ADR 0037).
  Future<void> initialize();

  /// Tears the node down. Since ticket 05 this is also what "log out" means:
  /// there is no locked flag to set on an engine that no longer exists.
  Future<void> shutdown();

  Future<int> send(EngineRequest request);
}

/// Request-lifetime control implemented by every production transport.
///
/// Kept separate from the base engine type so lightweight test engines that
/// only script responses do not need to emulate execution cancellation.
abstract interface class HyfaeRequestCancellation {
  /// Stops [requestId] if it is still queued or executing. Cancellation is
  /// idempotent; an unknown or already-completed request is a no-op.
  Future<void> cancelRequest(int requestId);
}

/// Cancels backend work when the transport supports it. Scripted test engines
/// without executing backend work do not advertise the capability.
Future<void> cancelHyfaeRequest(HyfaeEngine engine, int requestId) {
  if (engine case final HyfaeRequestCancellation cancellation) {
    return cancellation.cancelRequest(requestId);
  }
  return Future<void>.value();
}

/// What the next boot should do with this device's key (user-testing ticket 05).
/// ticket 05).
///
/// A value handed to `createEngine`, not an operation on an engine: the node
/// has no create / import / unlock / lock operation, because eleven of the
/// twenty modules it registers refuse their `Validate()` with no signer and
/// `Engine.Init` aborts on the first such refusal. There is therefore never a
/// booted node to ask, and the passphrase arrives before the node does
/// (ADR 0037). "Logged out" is the gap between one boot and the next, and this
/// is what the next one carries.
///
/// It deliberately says nothing about *where* the key lives: the native tiers
/// read `DataDir/identity.sealed.json` themselves and the browser tier's
/// envelope is read and written by its JS host, so storage stays on the tier
/// that can reach it and this stays platform-agnostic.
class BootRequest {
  const BootRequest({
    this.passphrase = '',
    this.createAccount = false,
    this.restoreMnemonic,
    this.ncryptsec,
    this.ncryptsecPassword,
    this.accountPubkey = '',
    this.extensionAccount = false,
    this.keepSignedIn = false,
    this.disableBootstrapRelays = false,
    this.mediaHttpAllowPrivate = false,
    this.anonymous = false,
  });

  /// The boot the app attempts on its own initiative: open whatever this
  /// device already holds and ask for nothing. A device with no key answers
  /// `no-account` and a sealed one answers `locked` — which is precisely how
  /// the gate learns which of the two screens to show, since a locked device
  /// has no engine left to ask (ADR 0037's consequence, and the reason this is
  /// the app's first move rather than a guess).
  static const BootRequest unlockExisting = BootRequest();

  /// The passphrase that opens (or seals) the device key. Never logged: the
  /// engine blanks it in `redactedConfigJSON` before printing a config.
  final String passphrase;

  /// Asks for a brand-new key. The engine refuses with `account-exists` rather
  /// than replacing an account it already has, so this is only ever sent from
  /// the create screen — which the app only reaches after a `no-account` boot.
  final bool createAccount;

  /// A recovery phrase the user typed, adopted as this device's account.
  /// It is also the only route a legacy plaintext key has back in: the engine
  /// will not read that key, so the words have to come from the user.
  final String? restoreMnemonic;

  /// A NIP-49 `ncryptsec…` backup, adopted as this device's account (ADR 0040).
  /// The third thing a reader can arrive with, beside nothing and a phrase: the
  /// artifact a password manager or a file was actually suited to hold, which is
  /// what ticket 02 saves and this consumes.
  ///
  /// It carries the key and no seed, so an account adopted this way has no
  /// recovery phrase and never gets one: [restoreMnemonic] is the other route and
  /// it is empty here, `identity.reveal` refuses, and ADR 0042's rotation (which
  /// derives from the seed) cannot run on it. The screen that offers this field
  /// says so before it signs anything.
  final String? ncryptsec;

  /// The password that opens [ncryptsec]. A second secret, deliberately not
  /// [passphrase]: the backup's password is written into a file the user keeps
  /// forever while the sealing passphrase is re-seated by every
  /// `identity.changePassword`, so pinning them together would make every backup
  /// go silently stale on the first passphrase change (ADR 0040). The engine
  /// therefore asks for the backup's password first, as the gate on the
  /// operation, and refuses with `wrong-export-password` rather than
  /// `wrong-passphrase` when it does not open.
  final String? ncryptsecPassword;

  /// Which of this device's accounts an unlock opens — the account picker's
  /// answer as a full pubkey or its eight-char slot key (multi-account
  /// ticket 02, wired end-to-end by 03). Empty means "the only one there
  /// is", the pre-picker shape the gate keeps sending until 04 lands: a
  /// single-account device must not need to know its own pubkey to boot.
  final String accountPubkey;

  /// This boot opens the account whose key lives in the browser's NIP-07
  /// extension rather than a key this device holds (ADR 0027, and auth-login
  /// ticket 03's move of that choice onto the gate).
  ///
  /// A boot input, deliberately, rather than a device setting. The mode used to
  /// be stored once per browser and applied to whichever boot came next, which
  /// made it outvote whatever the reader had actually asked for — a stored
  /// "extension" turned a typed passphrase, and even a create, into an extension
  /// session. The key the extension holds IS an account (the owner's report put
  /// it that way), so it belongs to one boot choosing one account, beside the
  /// passphrase and the phrase and the backup.
  ///
  /// Web tier only: `window.nostr` exists in a browser and nowhere else, so this
  /// is absent from [toJson] rather than sent to a Go engine that has no word for
  /// it. The gate cannot offer it where the seam reports no provider, which is
  /// every native tier and every widget test that does not override the probe.
  final bool extensionAccount;

  /// Tells the engine the world this boot joins has no bootstrap relays: the
  /// composition root pre-seeds an off-verdict for every seed relay so the
  /// planner and the fetch fallbacks skip them outright. The demo account is
  /// the reader of this (demo-account ticket 07): its entire world was seeded
  /// into the local store from a fake wire, so every relay dial is a dead one
  /// — 3-10 s of futile connect waiting per boot fetch leg and a dead-relay
  /// reconnect churn that can absorb the result-event queue ahead of a query's
  /// answer. Sent to both tiers.
  final bool disableBootstrapRelays;

  /// The HTTP fetch source's public-address gate lifts for this boot
  /// (the sim tier's posture, e2e harnesses included; production never
  /// sets it). Web tier only — the worker passes it to hy_init.
  final bool mediaHttpAllowPrivate;

  /// Public-read-only boot for a shared link. The engine generates a
  /// session-only signer and store; no account slot or recovery phrase exists.
  final bool anonymous;

  /// This boot also asks the browser to remember [passphrase], so the next load
  /// opens the account without asking again (ADR 0044).
  ///
  /// An ask, not an arrangement: what it means is carried by the tier that can
  /// keep anything, and the arrangement is that the passphrase is stored wrapped
  /// under a key this browser cannot export. The reader agreed to it at the box
  /// beside the passphrase, unticked by default (ADR 0040's rule), and log out
  /// takes it back.
  ///
  /// Web tier only, like [extensionAccount], and for the same reason: a wrapped
  /// passphrase is a browser's IndexedDB arrangement, so this is absent from
  /// [toJson] rather than sent to a Go engine that would have to explain why it
  /// ignored it. Off the browser the passphrase lives wherever its owner's
  /// machine does already, which is the honest answer to "stay signed in" and not
  /// one this field could improve on.
  final bool keepSignedIn;

  /// The slot key [accountPubkey] names: its first eight characters, the same
  /// rule the Go side's `slotKey` applies on both tiers. Empty when no account
  /// was selected (a create, a restore, or the single-account boot) - the
  /// engine then learns the key from the account itself and no host can
  /// prename it.
  String get accountPubkey8 =>
      accountPubkey.length >= 8 ? accountPubkey.substring(0, 8) : accountPubkey;

  /// The `hy_init` config fields this contributes. Keys are omitted when they
  /// carry nothing, so a plain unlock sends an empty map and the tier's own
  /// storage fields are all the engine sees.
  ///
  /// [extensionAccount] and [keepSignedIn] are missing from this map rather than
  /// sent as false: NIP-07 is `window.nostr` and a wrap key is IndexedDB, so the
  /// native engine has no code path that could honour either and no refusal to
  /// answer with. The wasm tier passes them to its own glue as arguments of
  /// `init`, which is the only place a browser is asked.
  Map<String, Object?> toJson() => <String, Object?>{
    if (passphrase.isNotEmpty) 'password': passphrase,
    if (createAccount) 'createAccount': true,
    if (restoreMnemonic != null && restoreMnemonic!.isNotEmpty)
      'restore': restoreMnemonic,
    if (ncryptsec != null && ncryptsec!.isNotEmpty) 'ncryptsec': ncryptsec,
    if (ncryptsecPassword != null && ncryptsecPassword!.isNotEmpty)
      'ncryptsecPassword': ncryptsecPassword,
    if (accountPubkey.isNotEmpty) 'accountPubkey': accountPubkey,
    if (disableBootstrapRelays) 'disableBootstrapRelays': true,
    if (mediaHttpAllowPrivate) 'mediaHttpAllowPrivate': true,
    if (anonymous) 'anonymous': true,
  };

  /// Never a blob and never a password. This type is what a boot logs on its way
  /// to `hy_init` (and what a test prints), and every field in it except
  /// [createAccount], [extensionAccount] and [keepSignedIn] is secret material:
  /// the engine blanks all four in `redactedConfigJSON` before printing a config,
  /// and a `toString` that spelled them out would open the one door that guard
  /// does not cover. The three flags are named because a log line that cannot say
  /// which boot was asked for cannot say which one failed - and of these three,
  /// [keepSignedIn] is the one worth reading in a report: a reload that asked
  /// again, or asked when it should not have, is decided by it.
  @override
  String toString() =>
      'BootRequest(anonymous: $anonymous, createAccount: $createAccount, extension: $extensionAccount, keepSignedIn: $keepSignedIn, restore: ${restoreMnemonic == null || restoreMnemonic!.isEmpty ? 'none' : 'set'}, backup: ${ncryptsec == null || ncryptsec!.isEmpty ? 'none' : 'set'}, backupPassword: ${ncryptsecPassword == null || ncryptsecPassword!.isEmpty ? 'empty' : 'set'}, passphrase: ${passphrase.isEmpty ? 'empty' : 'set'})';
}

/// The engine loaded and refused to boot.
///
/// Distinct from "the engine is missing": a missing library or a missing wasm
/// glue leaves nothing to ask, and the app keeps running on the mock engine
/// behind its banner (bootstrap.dart, ticket 35). Here the library answered
/// `hy_init` with a nonzero status, which means the node exists and cannot
/// start - a data directory it cannot open, a key it cannot read. That is not
/// a degraded mode to shrug at, so it is a separate type the UI can refuse to
/// treat as one (user-testing ticket 01).
///
/// [stage] is the engine's own word for which step failed ("identity",
/// "store", "engine"), and it is what the screen branches on to pick an
/// explanation a user can act on. [message] is the verbatim engine text: not
/// localizable, so it is shown as a detail rather than as the sentence, and
/// copied out verbatim for a bug report. Either can be empty when the loaded
/// library predates `hy_last_error_json`, which is why the screen has an
/// unknown-stage branch instead of a guess.
/// [reason] is the machine-readable half, and since user-testing ticket 05 it
/// is the half a screen branches on: "locked" and "no-account" are two
/// different screens and "wrong-passphrase" is the first one re-asked rather
/// than a dead end. Prose cannot be switched on — [message] is written for a
/// bug report — so a boot that refused for one of those reasons would otherwise
/// leave the app guessing from a sentence. The values are
/// backend/pkg/v3/account's, mirrored in AccountReasons. It is empty for a
/// library that predates the field, which is why the gate falls through to the
/// generic failure screen rather than assuming a state.
class EngineInitException implements Exception {
  const EngineInitException({
    required this.stage,
    required this.message,
    this.reason = '',
  });

  /// Parses the `hy_last_error_json` payload. Tolerant by construction: this
  /// runs on the path that reports a failure, so a malformed or absent
  /// payload must degrade to an empty stage, never throw here.
  factory EngineInitException.fromJson(String? json) {
    if (json == null || json.isEmpty) {
      return const EngineInitException(stage: '', message: '');
    }
    try {
      final Map<String, Object?> decoded = (jsonDecode(json) as Map)
          .cast<String, Object?>();
      return EngineInitException(
        stage: decoded['stage'] as String? ?? '',
        reason: decoded['reason'] as String? ?? '',
        message: decoded['message'] as String? ?? '',
      );
    } on Object {
      // Not JSON at all: an older engine returning a bare message string still
      // deserves to have that message shown.
      return EngineInitException(stage: '', message: json);
    }
  }

  final String stage;

  /// One of AccountReasons, or '' when the boot failed for a reason outside
  /// that vocabulary (a store it cannot open) or the engine predates the field.
  final String reason;
  final String message;

  @override
  String toString() =>
      'EngineInitException(stage: $stage, reason: ${reason.isEmpty ? '<none>' : reason}, message: ${message.isEmpty ? '<none>' : message})';
}
