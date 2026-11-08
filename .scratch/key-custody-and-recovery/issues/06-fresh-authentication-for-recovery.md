# 06: Require fresh authentication for recovery

Type: task
Status: open
Blocked by: (none)
ADR: 0040

## Prerequisite

The owner-approved contract is next-horizon ticket 07 and this effort's spec.
Existing `identity.reveal` and `identity.exportEncrypted` are available to an
already-unlocked session without fresh authentication; that is the gap.

## Deliverable

- Before a locally held key's mnemonic is revealed or its encrypted key is
  exported, require fresh device authentication where the platform supports it.
  On Linux and browser builds, and on native platforms without per-item device
  authentication, require the current account passphrase instead.
- Fail closed on cancellation, denial, timeout, unavailable authenticators, or
  a wrong passphrase. Never silently degrade to unlocked-session reveal/export.
  Extension identities remain outside the flow because this app holds no key.
- Cover both Account entry points and any QR/export UI that calls the same
  operations. Do not add another recovery route that bypasses this gate.
- Keep account secrets, current passphrases, export passwords, and recovered
  artifacts out of logs, durable providers, analytics, and plaintext storage.
  Preserve the distinction between the current account passphrase and the new
  NIP-49 export password.
- Use honest localized copy and disabled/busy/cancel states without implying an
  OS-authentication capability that the current build does not have.

## Verification

Test the public recovery/export entry points with injected device-authentication
and account-passphrase boundaries: success reaches the existing identity
operation; every refusal path does not. Exercise wrong passphrases, locked and
unavailable devices, extension identities, repeated attempts, and cancellation.
Backend tests must cover any new authorization contract without treating a UI
boolean as cryptographic proof. Do not store real credentials in tests.

Run affected Go tests, focused Flutter tests/analysis, localization generation,
and the full Flutter suite. Real OS biometric/device-auth and browser
interactions need separate platform acceptance; fakes do not establish them.
