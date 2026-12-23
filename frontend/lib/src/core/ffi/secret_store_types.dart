// Shared shape of the secret-store seam's implementations
// (secret_store_seam.dart's conditional import selects between them). The types
// are here rather than in the seam because putting them in the seam would make
// every implementation import the selector back, just to name what it returns -
// the conditional import would stop being one-directional.
library;

/// Which of the two secrets a vault operation is about.
///
/// Two entries because there are two secrets with two different jobs, and the
/// screen that offers them is deliberately two prompts: a single "save these
/// things" form is how a person ends up putting the startup passphrase in the
/// field meant for the backup, and then discovering the difference at the worst
/// possible moment (ticket 02, ADR 0040).
enum VaultEntry {
  /// The NIP-49 export of the account key. Recovers the account *anywhere*,
  /// sealed under a password of its own that never rotates underneath the
  /// person holding it. The entry whose absence is unrecoverable and whose leak
  /// is unrevokeable.
  accountKey('account-key'),

  /// The passphrase that opens this device's sealed key. Worth nothing on another
  /// machine - the key it unlocks lives here - so its loss locks one device rather
  /// than losing an identity. It closes the gap ADR 0037 admitted out loud: a lost
  /// passphrase used to have no way back.
  devicePassphrase('device-passphrase');

  const VaultEntry(this.attribute);

  /// The attribute value this entry is filed under, beside `service=hyfae` and
  /// the account it belongs to. Not user-facing and not to be renamed: it is what
  /// a saved entry is found by from whatever build is running next year.
  final String attribute;
}

/// What a vault write did - three states rather than a nullable bool, because the
/// call site has to say a *different sentence* for each of them, which is the same
/// distinction `lastBootKeyPersisted()` draws with `bool?` and a doc comment.
enum VaultWrite {
  /// Written, and read back identical. The only answer this app may call "saved"
  /// out loud.
  kept,

  /// The vault refused: no service, no permission, or a read-back that is not what
  /// it was handed. Nothing may be assumed to have been stored.
  refused,

  /// The write went in and the confirmation read could not be performed, so the
  /// item may or may not be there. Reported as unknown rather than rounded toward
  /// whichever neighbour reads better.
  unconfirmed,
}

/// What one passkey-vault save did (ADR 0040 amendment, 2026-12-19) - three
/// states rather than a bool, the same grammar [VaultWrite] draws, because the
/// screen owes a different sentence to "the browser cannot do this at all"
/// than to "the ceremony was possible and did not land".
enum PasskeyWrite {
  /// The authenticator reported the blob written. The platform's own
  /// confirmation - the same class of answer a keyring read-back is - and the
  /// only one the screen may call "saved" out loud.
  kept,

  /// This browser cannot carry a largeBlob passkey after all. No prompt was
  /// shown; the caller falls through to the hand-offs a passkey-less build
  /// offers (the download, the clipboard).
  unavailable,

  /// A ceremony was possible and did not land: the reader dismissed the
  /// platform prompt, or the authenticator refused the blob. Nothing was
  /// written.
  refused,
}
