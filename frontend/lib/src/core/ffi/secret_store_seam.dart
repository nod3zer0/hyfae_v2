// The secret-store seam (user-testing ticket 02, ADR 0040): how a secret the user
// asked to keep outlives the screen that showed it, on the tiers that have
// somewhere to keep it.
//
// The real bodies live in secret_store_io.dart (a desktop keyring, reached through
// libsecret's own `secret-tool`), secret_store_web.dart (no vault at all, one
// download instead) and secret_store_none.dart (the default arm: there is nowhere,
// said plainly). Do not import the implementations directly - this file is the
// conditional import, the account_store and identity_mode pattern.
//
// Two things this seam exists to keep apart, which the file's shape is the whole
// argument for:
//
//   - Key custody stays with the composition root (ADR 0037:76-85). Nothing here
//     goes near the engine: the vault is where the *app* files a copy the human
//     asked for, and the node never learns a vault exists. A method on
//     HyfaeEngine would put a browser's keyring behind a Go call whose honest
//     answer on two of three tiers is "not applicable here" - the account_store
//     seam's argument again, one secret over.
//   - A tier that cannot do a thing says so instead of doing a weaker version of
//     it quietly. Hence a capability question next to each action rather than one
//     optimistic `save()` whose failure looks like a success on the tier where it
//     was never possible.
//
// The default arm is `none` rather than `io`, which is the reverse of
// engine_factory's choice, and deliberately: engine_factory's default must be a
// *working* engine or nothing boots, whereas a vault nobody thought of should
// land on "this device keeps nothing" - which still leaves the user the paper
// path and the text they can paste elsewhere - rather than on an untested call
// into a keyring.
import 'secret_store_none.dart'
    if (dart.library.js_interop) 'secret_store_web.dart'
    if (dart.library.io) 'secret_store_io.dart'
    as impl;
// Imported as well as exported: unlike identity_mode_seam.dart, this file names
// the shared types in its own signatures, and a re-export alone does not make a
// type visible to the file that re-exports it.
import 'secret_store_types.dart';

export 'package:frontend/src/core/ffi/secret_store_types.dart';

/// Whether this tier could have a vault at all, as a fact about the *build*.
///
/// Deliberately not "does this device have one right now", which is what a probe
/// would answer and what a screen would like to render. Three reasons not to ask:
/// the answer needs a keyring round trip on the way to showing a button, so a
/// widget test of the recovery screen would talk to the developer's own keyring;
/// the answer can be true at render time and false at write time anyway, so the
/// screen would still have to handle the refusal; and the refusal is where the
/// honest sentence lives regardless, so a button that turns out to have nowhere to
/// write costs one tap and reports itself, rather than the screen quietly offering
/// a different feature than the one the user read.
///
/// What it does decide is which *words* the button wears and whether the
/// device-passphrase action exists at all, neither of which can arrive later than
/// the frame that shows them.
bool vaultSupported() => impl.vaultSupported();

/// Puts [secret] in the vault under [entry], and reports whether it is *there*
/// rather than whether the call returned: the write is read back and compared
/// first, because a backup that was never written is the failure this whole
/// feature would be worst at reporting as a success.
///
/// [account] is the identity the entry belongs to (an npub), filed alongside it so
/// a second account on this device buys its own entry instead of quietly replacing
/// the first one's backup. Empty means the caller could not name the account; what
/// happens then is the tier's choice, and the desktop one's doc explains why it
/// files those under a literal no-npub-can-be rather than under no attribute.
/// [label] is the human-facing name a person sees in their own keyring UI, and is
/// never the secret.
Future<VaultWrite> saveVaultSecret({
  required VaultEntry entry,
  required String account,
  required String secret,
  required String label,
}) => impl.saveVaultSecret(
  entry: entry,
  account: account,
  secret: secret,
  label: label,
);

/// Whether this tier can hand the user a file. True on the browser tier, which has
/// no vault but does have a download; false where the file would have to land in a
/// directory the user did not choose.
bool vaultBackupDownloadable() => impl.vaultBackupDownloadable();

/// Hands [contents] to the browser as a file download named [filename].
///
/// The bool means "the browser accepted the hand-off", which is all this tier can
/// honestly know - whether the person then kept the file is a question with no
/// answer in this process, which is why the copy that follows it points at the
/// downloads folder instead of claiming a save. Only called when
/// [vaultBackupDownloadable] said true.
Future<bool> downloadVaultBackup({
  required String filename,
  required String contents,
}) => impl.downloadVaultBackup(filename: filename, contents: contents);

/// Whether this tier's passkey vault can take [entry] (ADR 0040 amendment,
/// 2026-12-19): the browser tier's third way to keep the account key, a
/// WebAuthn passkey's largeBlob, gated by the platform's own credential
/// prompt. The native tiers answer false — they have the keyring this ride
/// exists to give the browser.
///
/// Only the account key goes in. It is ciphertext (a NIP-49 `ncryptsec`) whose
/// password is chosen at export and held by the reader, so the copy survives
/// the loss of this browser's storage without weakening anything else: what a
/// leaked or synced blob reaches is what a leaked backup file reaches. The
/// startup passphrase does not — a plaintext passphrase sitting in a synced
/// credential store is the artifact ADR 0040's two-prompt rule exists to keep
/// apart, and no tier offers it here.
///
/// A Future rather than a compile-time bool because the honest answer is the
/// *platform's* (`PublicKeyCredential.getClientCapabilities()`), and that can
/// differ between browsers on one build — Firefox ships no largeBlob, and the
/// fallback it gets is the download that already exists. Asked once, before
/// the recovery screen renders, because the answer decides whether the button
/// exists at all.
Future<bool> passkeyVaultTakes(VaultEntry entry) =>
    entry == VaultEntry.accountKey
        ? impl.passkeyVaultTakesAccountKey()
        : Future<bool>.value(false);

/// Writes the account key into the passkey vault where the capability question
/// above said yes. Three answers, same grammar as [saveVaultSecret]'s: the
/// authenticator said written ([PasskeyWrite.kept] — the only one a screen may
/// call saved), this browser could not carry the ceremony at all
/// (`unavailable`, the state the download button covers), or a possible
/// ceremony did not land (`refused`).
///
/// Reached through [SecretVaultActions] by a widget; the tier bodies answer
/// this directly.
Future<PasskeyWrite> savePasskeyVaultSecret({
  required String account,
  required String secret,
}) => impl.savePasskeyVaultSecret(account: account, secret: secret);

/// Reads the account-key entry back out of the passkey vault, for the gate's
/// import form: the reader answers the platform's prompt once, and the blob
/// inside the passkey they pick arrives as the `ncryptsec` string, ready for
/// the same boot the pasted backup drives.
///
/// Null is the everyday "nothing here" — an unsupported browser, no passkey
/// this account was saved from, the reader dismissed the prompt. It is not an
/// error state and nothing about the account has changed: the paste field
/// stays on the screen, which is where the reader answers "then I'll paste it"
/// anyway.
Future<String?> passkeyVaultReadAccountKey() =>
    impl.passkeyVaultReadAccountKey();
