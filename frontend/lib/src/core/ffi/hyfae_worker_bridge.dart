import 'dart:js_interop';

/// window.hyfaeWorkerBridge, or null when the glue is missing.
///
/// The glue contract (web/hyfae_bridge.js, loaded by index.html before
/// main.dart runs): it owns the hyfae Worker, the OPFS pre-open, and
/// the wasm bootstrap. See WasmHyfaeEngine for the Dart-side semantics
/// of each method.
@JS('hyfaeWorkerBridge')
external HyfaeWorkerBridge? get hyfaeWorkerBridge;

@JS()
extension type HyfaeWorkerBridge._(JSObject _) implements JSObject {
  /// Spawn (or reuse) the worker and run hy_init. The bridge supplies the
  /// config's storage half itself — the OPFS DSN, this browser's sealed
  /// envelope, and a legacy plaintext key if one is still sitting in
  /// IndexedDB — because the engine cannot read any of those synchronously.
  /// What comes from Dart is the account's other half: the passphrase, and
  /// whether this boot creates a new key or adopts something the reader brought
  /// (a typed phrase, or a NIP-49 backup with the password that opens it).
  ///
  /// Those last two travel together and mean nothing apart: an ncryptsec
  /// without its password is a scrypt derivation spent for nothing, and the
  /// engine refuses it before it judges the sealing passphrase at all.
  ///
  /// Since multi-account ticket 03 the bridge also needs [accountPubkey]:
  /// which of this browser's account records the boot opens ("" keeps the
  /// one-account habit — the picker is 04's, and a single-account browser
  /// must not need to know a pubkey to boot). The records themselves never
  /// cross from Dart: this glue reads IndexedDB itself.
  ///
  /// [useExtension] is auth-login ticket 03's fourth way in: this boot opens the
  /// key the browser extension holds rather than a key this browser stores, so
  /// the glue resolves `window.nostr.getPublicKey()` before hy_init (which is
  /// synchronous and cannot). It travels as a boot input rather than as a change
  /// to the stored mode because the identity belongs to the account being
  /// opened: a device-wide mode is what made an extension session outvote a
  /// passphrase typed at the gate.
  ///
  /// [keepSignedIn] is ADR 0044's ask, made beside the passphrase: this browser
  /// may keep that passphrase — wrapped under a key it cannot export — so the
  /// next load opens the account without asking. It travels with the boot that
  /// earned it rather than as a setting, and the glue acts on it only after the
  /// boot succeeds. The same glue also *reads* what an earlier yes left behind,
  /// for a boot that carries no credentials at all; nothing on the Dart side has
  /// to tell it when, because the boot that has nothing to say is the one the
  /// reader never typed at.
  ///
  /// Resolves once hy_init returned and the worker answered; a nonzero
  /// `InitResult.status` is a refused boot, not a rejected promise. A rejection
  /// means the boot never reached hy_init: the worker or the wasm module never
  /// got there, or the NIP-07 handshake this glue has to await first was absent
  /// or refused (WasmHyfaeEngine turns that case into an EngineInitException,
  /// which is what the gate's refusal sentence is built from).
  external JSPromise<InitResult> init(
    JSString password,
    bool createAccount,
    JSString restore,
    JSString ncryptsec,
    JSString ncryptsecPassword,
    JSString accountPubkey,
    bool useExtension,
    bool keepSignedIn,
    // Relay-less boot (demo-account ticket 07): pre-seed off-verdicts for the
    // bootstrap relays so the planner and fetch fallbacks never redial a
    // world that has none.
    bool disableBootstrapRelays,
    // Hermetic test boots (wasm-e2e): the HTTP fetch source's
    // public-address gate lifts for a boot that asks.
    bool mediaHttpAllowPrivate,
    bool anonymous,
  );

  /// The account records' public halves, for the locked gate's picker
  /// (multi-account ticket 03). The same answer shape as the native tier's
  /// `hy_slots_json`, so the gate reads one row across tiers. The envelope
  /// never appears here: a listing is for choosing, and choosing needs no keys.
  external JSPromise<JSAny?> slots();

  /// Deletes [pubkey]'s local database, sealed slot record and saved sign-in.
  /// The bridge holds the session and terminates the resident worker before
  /// removing OPFS files. Published events and an extension's own key remain.
  external JSPromise<JSBoolean> deleteAccount(JSString pubkey);

  /// Whether this build's web assets know the demo seed seam
  /// (demo-account ticket 06). Constant-true in the glue because
  /// hyfae_bridge.js and hyfae.wasm are one build — the web twin of
  /// `hy_demo_seed`'s defensive symbol lookup on native. The account
  /// gate's visibility probe.
  external bool get demoSeedAvailable;

  /// The web tier's demo seed: a dedicated one-shot worker runs the
  /// wasm seeder (two stages around the OPFS pre-open, mirroring
  /// hy_prepare_account/hy_init) and is terminated on the answer, so a
  /// boot spawned after this resolves opens its own handles. Resolves
  /// to the glue's wire outcome — `{ok, pubkey, pubkey8}` on success,
  /// `{ok: false, unavailable, error}` otherwise, where `unavailable`
  /// marks the mismatched-build case (this glue is newer than the wasm
  /// it loaded). Never the resident engine worker's business: no boot
  /// is running when the picker offers the row.
  external JSPromise<JSAny?> demoSeed(bool force);

  /// Writes a sealed envelope as the NAMED account's key, replacing the one it
  /// unlocks with. Used by a passphrase change, whose new envelope the engine
  /// hands back in its response rather than through a global (identity_js.go
  /// explains why). The caller names the account — an unlocked engine opens
  /// exactly one, so it cannot be wrong about whose key it changed. Rejects if
  /// IndexedDB refused — a change that did not land must be reported, not
  /// shown as done.
  ///
  /// [passphrase] is the new passphrase, so the same write can renew that
  /// account's saved sign-in (ADR 0044): a wrap holding the old one would fail
  /// on the next reload, and a reload that fails is one that asks again. Renewal
  /// only — the glue will not enrol an account this write did not already have a
  /// saved sign-in for, because a passphrase change is not the place somebody
  /// agrees to be remembered.
  external JSPromise<JSAny?> setSealedKey(
    JSString pubkey,
    JSString blob,
    JSString passphrase,
  );

  /// The pre-ticket-05 plaintext mnemonic in IndexedDB, or null when there is
  /// none. Read-only: the engine refuses to accept that key as a key, so this
  /// exists for the one screen that can do something about it — offering the
  /// words to the restore path, which adopts them as a typed phrase and seals
  /// them. Nothing deletes it behind the user's back.
  external JSPromise<JSString?> readLegacyMnemonic();

  /// Hands a text file to the browser as a download (ticket 02). Resolves true
  /// when the save was started, which is the whole of what this page can know:
  /// whether the person then kept the file has no answer here, which is why the
  /// copy that follows points at the downloads folder instead of claiming a save.
  ///
  /// It is here and not in the Dart caller because the caller runs in the engine
  /// Worker, and a Worker has no DOM to click an anchor with. Same reason
  /// [setSealedKey] is here: the main thread owns everything the engine cannot
  /// reach from inside itself.
  external JSPromise<JSBoolean> saveFile(JSString name, JSString contents);

  /// The passkey vault's write (ADR 0040 amendment): [secret] — the NIP-49
  /// `ncryptsec`, ciphertext already — into the WebAuthn largeBlob of a
  /// discoverable passkey this origin owns. [npub] names the account to the
  /// platform's credential picker and keys the credential one-per-account; the
  /// secret itself never travels anywhere but into the credential.
  ///
  /// The answer is the glue's wire outcome, crossed without JSON:
  /// `{ok: true, id}` or `{ok: false, unavailable?, error?}`. `unavailable`
  /// means this browser cannot carry a largeBlob passkey (Firefox, no platform
  /// passkey provider) — the state the download button already covers — and
  /// `error` means a ceremony that was possible did not land (the reader
  /// dismissed the prompt, the authenticator refused the blob). Resolves
  /// always: a refused ceremony is an answer, not a rejection.
  external JSPromise<JSAny?> passkeySaveToVault(JSString npub, JSString secret);

  /// The passkey vault's read: the reader answers the platform's prompt once,
  /// the blob inside the passkey they pick comes back as the ncryptsec string.
  /// No account argument on purpose — the credential ID a save produced lives
  /// in the storage that was just wiped, so recovery cannot name it; the
  /// allowCredentials list is empty and the blob IS the account.
  ///
  /// Same wire shape as [passkeySaveToVault], with one more error value:
  /// `no-credential`, the normal answer of a browser this account was never
  /// saved from (or whose passkey was deleted). The restore form's refusal
  /// sentence is built for it.
  external JSPromise<JSAny?> passkeyLoadFromVault();

  /// Whether this page could carry a passkey vault at all: the platform
  /// exposes PublicKeyCredential and reports the largeBlob capability. A
  /// promise getter (the capability answer is a browser round trip), memoized
  /// in the glue per page load — the same lifetime question
  /// `demoSeedAvailable` answers by build identity, this one by capability,
  /// because capabilities can differ between the browsers a build lands in.
  external JSPromise<JSBoolean> get passkeyVaultAvailable;

  /// One hy_send_json round trip into the worker.
  external JSPromise<JSNumber> send(JSString json);

  /// Cancels a queued or executing engine request. Resolves once the cancel
  /// message has been posted; it does not wait for the operation to unwind.
  external JSPromise<JSAny?> cancelRequest(int requestId);

  /// hy_read_blob inside the worker: the bytes behind a resolved media
  /// path, which on this tier names a key in the Go runtime's blobfile
  /// twin and nothing on any disk (ADR 0038). Resolves to a JS
  /// Uint8Array, or null when the blob is not held — evicted, or a row
  /// that outlived its in-RAM bytes across a reload. The engine's JSON
  /// envelope has no binary arm, which is why this is its own correlated
  /// message pair and not a media.get variant.
  external JSPromise<JSAny?> readBlob(JSString path);

  /// hy_shutdown inside the worker.
  external JSPromise<JSAny?> shutdown();

  /// Persists the tag-suggestion model artifact (OPFS write) and
  /// hands the bytes to the engine through suggesthost.storeModel.
  /// Resolves once the worker confirms both landed. The payload is a
  /// JS Uint8Array.
  external JSPromise<JSAny?> writeModel(JSAny bytes);

  /// Whether the model artifact already sits in OPFS — the download
  /// prompt's decision input.
  external JSPromise<JSBoolean> modelStatus();

  /// ADR 0027: whether a NIP-07 provider (nos2x et al.) is present on
  /// this page. Since auth-login ticket 03 the account gate's input for
  /// whether to offer the extension's key as a way in; read-only probe.
  ///
  /// There is no getter or setter for the stored mode any more: the glue
  /// writes it after a boot that succeeded, and reads it for a boot that asks
  /// for nothing. Which key opens this browser stopped being a setting a person
  /// flips once the gate could choose an account by name.
  external bool get nip07Available;

  /// auth-login ticket 01: log out asks this browser to hold the gate shut
  /// until an explicit answer, so a credential-less boot (this one's re-boot,
  /// or a later page load) does not reach for the stored identity. Cleared by
  /// the bridge itself on the next boot that carries an answer - which is why
  /// there is no matching `clearSessionHold`: an answered hold is not a thing
  /// Dart has to remember to do.
  ///
  /// Since ADR 0044 it also destroys this browser's saved sign-ins, so that
  /// "signed out" keeps meaning "the next load asks". Both halves in one call
  /// because they are one promise to the reader, and a log out that revoked the
  /// wrap but did not hold the gate (or the reverse) is the bug that promise
  /// exists to prevent.
  external JSPromise<JSAny?> holdSession();

  /// ADR 0044: whether this browser could hold a saved sign-in, which is the
  /// gate's input for offering the "keep me signed in" ask at all. Absent rather
  /// than disabled where false, the rule the extension's row set one ticket
  /// earlier. Not the same question as "does it already hold one" — this row is
  /// how the first one gets made.
  external bool get canKeepSignedIn;

  /// ADR 0044: read-once yes when this page load discarded a saved sign-in it
  /// could not open, so the gate can say that above the passphrase it is now
  /// asking for. Without the sentence a reader is told, in their own app, that
  /// the passphrase they did not type is needed again — which reads as the
  /// account being gone, when what stopped working is the browser's memory.
  external bool takeResumeNote();

  /// The event sink: called with one JSON string per event. Assignable
  /// from Dart (WasmHyfaeEngine assigns it in initialize()).
  external set onEvent(JSFunction fn);

  /// False when the most recent boot sealed a key for THIS account and
  /// IndexedDB would not take it; null when the boot produced no key to
  /// persist (the ordinary case) or the account was not the one sealed. The
  /// recovery screen's warning input, via account_store_seam — per account
  /// since ticket 03, because a browser holding several must be able to say
  /// which one it would forget on reload.
  external JSBoolean? keyPersistedFor(JSString pubkey);
}

@JS()
extension type InitResult._(JSObject _) implements JSObject {
  /// hy_init's return code (0 = success).
  external int get status;

  /// The engine's own `hy_last_error_json` payload when [status] is nonzero
  /// (`{"stage":"store","message":"…"}`), null on success or when the loaded
  /// wasm predates the symbol. The glue forwards it without reading it -
  /// interpreting it is WasmHyfaeEngine's job, not the transport's.
  external String? get error;

  /// The envelope the engine sealed during this boot, when it sealed one:
  /// `hyfaeNewSealedKey` after a create or a restore (identity_js.go). The
  /// bridge has already written it to IndexedDB by the time this resolves, so
  /// the field exists for tests and for a bug report, not as the delivery
  /// channel. It replaces `newMnemonic`, and the phrase it used to carry: what
  /// comes back from the engine now is the sealed blob, never the words
  /// (ADR 0037). Null on an unlock, which sealed nothing.
  external String? get newSealedKey;
}
