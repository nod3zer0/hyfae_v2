# 03: The browser extension is a login option on the gate

Type: task
Status: open
Blocked by: 01
ADR: 0027

## Why

Owner report 2026-11-01: "NIP addon login should be option to login in
the login/register screen as the key saved there is the account - its
not additional login to some other account." Today the NIP-07 identity
is a `SwitchListTile` inside Settings
(`settings_screen.dart` ~550-588): you boot some local account first,
then flip a mode switch and restart, and the snackbar even says a
restart is needed. That framing treats the extension as a layer over
whatever account is open, when in fact `window.nostr`'s key IS the
account. The gate (`account_gate.dart`, modes picker/create/restore/
backup/unlock/legacy) is where identities are chosen, and the
extension is absent from it.

## Scope

- The picker's row for an extension-mode slot answers with the
  extension (clear 01's hold, `getPublicKey`, boot) - not the
  passphrase form `_pick` currently narrows to for every slot. The
  row itself says which key it opens.
- The add path offers "use the browser extension''s key" beside create/
  restore/backup, producing an extension-mode slot. The engine already
  accepts the mode at boot (`identityMode` in the init config); this
  is the UI truth catching up. Availability comes from
  `nip07Available()` - no extension, no row (a disabled row with the
  reason is acceptable; an enabled lie is not).
- What Settings' toggle becomes once the gate owns the choice is
  decided here: most likely it retires to a per-account fact the
  account screen shows, not a device-wide mode switch. Whatever is
  kept must not re-offer the same choice with different words in two
  places (the doctrine's one-rule-one-place lesson).
- l10n: new gate copy in `app_en.arb`, recorded English-only in
  `untranslated.json` + `_knownCsGaps` until the Czech pass.

## Boundaries

- Non-extractable persistence is ticket 02, not this one.
- ADR 0027's shape (capabilities, never key material) is settled; no
  new signer surface.
