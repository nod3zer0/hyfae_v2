# 01: Log out is a no-op in extension identity mode

Type: task
Status: open
Blocked by: (none; 03 builds on the same seam)
ADR: 0027 (signer capability), 0037 (boot-time passphrase)

## Why

Owner report 2026-11-01: "logout is not working" - after confirming
the dialog the app stays exactly where it was. The mechanism is in
`web/hyfae_bridge.js` (~402-472): at init, when the stored identity
mode is `extension`, the bridge calls `window.nostr.getPublicKey()`
and boots the node under the extension **regardless of what
credentials the boot was asked for**. `app.dart`'s `_logOut()` is
`_engine.shutdown()` + `_boot()` with `BootRequest.unlockExisting`
(empty passphrase) - on the web tier with extension mode stored, that
re-boot answers through the extension and the reader is back in the
feed they just asked to leave. The Log out button is a no-op by
construction for extension accounts.

## Scope

- Log out must produce a state that shows the gate and KEEPS showing
  it until an explicit act - across the re-boot AND across a later
  reload. The stored identity choice must not silently undo the
  reader's own "close this session".
- Mechanism to decide in the ticket (owner decision 3 in the spec
  shapes it): a hold flag in the bridge's storage that init consults
  next to the mode, cleared only by a gate answer (03's extension
  row). A boot that finds mode=extension + held boots credential-less
  and answers `locked`.
- Local-mode logout stays exactly as today (it already lands on the
  gate - this ticket must not touch it).
- The confirm dialog's wording stays honest for both tiers.

## Boundaries

- Not the reload-persistence design (ticket 02).
- Not moving the extension choice onto the gate (ticket 03) - 01 only
  has to make the hold real; 03 gives it a way back.
