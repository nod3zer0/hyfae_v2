# 08: Transfer encrypted account keys by QR

Type: task
Status: open
Blocked by: 06, 07
ADR: 0040

## Prerequisite

The owner approved password-encrypted NIP-49 QR transfer, never plaintext
mnemonic/nsec QR transfer. Fresh recovery authentication and correct imported-
account re-export are prerequisites; do not bypass them to simplify QR work.

## Deliverable

- Generate a standards-based QR code from the exact NIP-49 `ncryptsec` produced
  by the existing freshly authorized export flow. Never generate a QR containing
  a raw private key or mnemonic. Do not send the artifact to an external QR or
  image service.
- Add QR scanning to the account gate's existing encrypted-backup import flow.
  Require the NIP-49 export password, validate/decrypt through the existing Go
  path, and show the normal account-confirmation consequences before changing
  boot state. A cancel, bad scan, or wrong password changes nothing.
- Support multiple accounts without overwriting an existing slot. Preserve
  manual paste/file import wherever camera access is unavailable, denied, or
  unsupported; report that state honestly rather than presenting a dead button.
- Keep scanned and displayed secrets out of logs, screenshots designed for broad
  sharing, analytics, and persistent UI providers. Dispose of camera resources
  and temporary plaintext promptly.
- Add accessible, localized instructions that the QR is encrypted but anyone who
  obtains both it and its export password can control the identity.

## Verification

Test generated QR contents by decoding them back to the exact ciphertext and
opening the result with the existing NIP-49 implementation. Cover scanning,
malformed/non-NIP-49 QR inputs, denied permission, wrong passwords, cancellation,
multiple accounts, and manual fallback at the public account-gate boundary.
Widget tests may use injected frame sources; they do not establish camera/device
or browser acceptance. Inspect real rendering at narrow widths and document any
platform acceptance still owed.
