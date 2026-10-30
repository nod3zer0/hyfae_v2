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

Future<void> adoptSealedKey(String pubkey, String hostBlob) async {
  // The envelope on this tier is whatever the engine already wrote to disk.
  // Nothing to adopt — and the boot request carries no blob for exactly this
  // reason, so no caller can be waiting on a write that did not happen.
}

Future<String?> readLegacyMnemonic() async => null;

bool? lastBootKeyPersisted(String pubkey) => null;
