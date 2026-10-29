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
