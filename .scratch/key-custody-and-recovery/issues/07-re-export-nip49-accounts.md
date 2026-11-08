# 07: Re-export accounts imported from NIP-49

Type: task
Status: open
Blocked by: (none)
ADR: 0040

## Why

Importing NIP-49 adopts a raw account key but not the original mnemonic.
`accountCustody.Phrase` correctly reports no phrase, while its comment promises
that such an account can be exported again. `identity.exportEncrypted` currently
uses mnemonic presence as its export gate and contradicts that promise.
`identity.state` also needs to distinguish this custody mode from extension
identity rather than implying there is no locally held key.

## Deliverable

- Let `identity.exportEncrypted` create a new NIP-49 ciphertext directly from a
  valid locally held imported key. Do not require, reconstruct, or invent its
  original mnemonic. Keep the new export's password independent of the current
  account-sealing passphrase.
- Extend `identity.state` compatibly where practical so Account UI distinguishes
  local-key custody, original-seed revealability, and encrypted re-exportability.
  An extension identity must still refuse local reveal/export honestly.
- Offer encrypted backup for NIP-49-imported accounts in Account recovery while
  explaining why no original recovery phrase can be shown. Apply ticket 06's
  fresh-authentication gate when that dependency is complete.
- Preserve NIP-49 password validation, redaction, and all existing mnemonic,
  extension, and no-open-account behavior.

## Verification

At the public identity boundary, import a real NIP-49 fixture with no mnemonic,
inspect its state, re-export with a new password, and decrypt the result to the
same key in a fresh import. Verify extension and no-custody refusals cannot leak
a key. Cover changed Account UI through a fake public engine, including the
no-mnemonic explanation and re-export action. Regenerate API manifests if public
fields or responses change.
