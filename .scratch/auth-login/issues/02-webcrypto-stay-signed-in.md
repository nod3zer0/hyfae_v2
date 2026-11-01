# 02: Stay signed in on this browser (WebCrypto wrap)

Type: task
Status: open
Blocked by: 01
ADR: amends 0040 for the web tier; 0037's passphrase path stays

## Why

The Worker dies with the page, so on wasm every reload is a cold boot
and the reader types the sealing passphrase again - the owner's
"App logouts anyway on reload". The chosen fix is the one that stays
honest to ADR 0040: a **non-extractable** WebCrypto key held by
IndexedDB wraps the sealed envelope, so a reload unwraps without the
passphrase and without plaintext ever sitting in storage. The middle
option (passphrase in sessionStorage) was rejected: XSS-readable
secret for the tab's lifetime.

## Scope

- An ADR first (docs/adr/): what enroll promises ("this browser keeps
  you signed in"), what it costs (the wrapped blob + the wrap key live
  in the same IndexedDB origin; anyone with that profile unlocked and
  that origin can open the app - the threat model of "stay signed in"
  anywhere), and the revocation story (log out destroys the wrap or
  marks it held, so the next load needs the passphrase).
- `web/hyfae_bridge.js`: enroll (generate the AES-GCM key with
  `extractable: false`, wrap the envelope, store wrapped bytes),
  resume (unwrap at init when enrolled), revoke. The Dart seam
  (`secret_store_web.dart` / `account_store_web.dart`) reports
  capability so the UI can say what this tier can do.
- Enrollment is an explicit ask, never pre-ticked (ADR 0040's UI rule
  in new form): the gate's unlock answer offers "keep me signed in on
  this browser" as a checkbox beside the passphrase.
- The gate stays the fallback: an unwrap failure (different browser,
  cleared storage, revoked) lands on the passphrase form naming the
  reason.
- Log out (01's hold) revokes the resume for that account.

## Boundaries

- Extension-mode accounts are the extension's unlock story, not this
  ticket's wrap.
- No change to the backup blob or its password (ADR 0040 stays as
  written for the artifact the user carries away).
