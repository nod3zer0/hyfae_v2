# 11: Save the account key into a passkey's largeBlob (browser tier)

Type: task
Status: landed
ADR: 0040 (amended 2026-12-19)

## Problem

The browser tier's only way to keep the account-key export was a file download.
A browser profile cleanup — "clear site data", an evicted origin, a new
profile — takes the sealed envelope, the slot records and the resume wraps in
one sweep, and the downloaded file only helps if the reader kept it somewhere
and still has it. A page cannot reach an OS keyring, so ticket 02's vault
answer stopped at the download.

## Deliverable (as implemented)

- The WebAuthn passkey `largeBlob` extension is the browser tier's keyring: the
  `ncryptsec` from `identity.exportEncrypted` is written into a discoverable
  passkey's blob, gated by the platform's own user-verification prompt, and
  rides passkey sync. Only the account key goes in; the startup passphrase
  never does (`passkeyVaultTakes` gates on `VaultEntry.accountKey`; guard test
  holds it).
- Ceremony lives in `web/hyfae_passkey.js`, loaded by every page host beside
  the bridge; the Dart side reaches it through `hyfae_bridge.js`
  (`passkeySaveToVault`, `passkeyLoadFromVault`, `passkeyVaultAvailable`) and
  the existing secret-store seam. Native tiers answer false/null as tier
  facts.
- Recovery cannot name the credential (its ID lived in the wiped storage), so
  the load runs with an empty `allowCredentials` list and relies on
  discoverable credentials; the blob is self-identifying. One credential per
  npub; never overwritten by another account's save.
- The recovery screen offers the passkey save where the capability probe says
  yes (passkey first, keyring second, download third; a dismissed prompt is a
  refusal that files nothing anywhere). The account gate's import form gains a
  fill row that reads the vault into the existing paste field — the passwords
  and the boot stay the reader's.
- Firefox (no largeBlob) sees no row and keeps the download, the
  absent-rather-than-disabled rule.

## Verification

- `frontend/test/secret_store_guard_test.dart`: entry gate, bridge-ride,
  never-saves-unasked (now split: writes are the recovery screen's alone; the
  gate reads and never writes), page hosts load the module.
- `frontend/test/recovery_vault_test.dart`: row presence per probe answer,
  the ciphertext (never the phrase) filed under the account, refused-prompt
  files nothing anywhere, mid-save unavailability falls through to the
  keyring.
- `tool/e2e` flow `passkey_vault`: virtual authenticator (resident, UV,
  largeBlob) → export → save → blob asserted via CDP `getCredentials` →
  OPFS+IndexedDB+caches wiped → reload answers `locked` → blob read back →
  import boot → same pubkey.

## Known limits (recorded in the ADR amendment)

Not a second factor. Origin-bound (RP ID) and dies with the passkey: an
origin move or a deleted passkey loses the copy, so paper and download stay
on the screen regardless.
