# 03: The browser extension is a login option on the gate

Type: task
Status: resolved
Blocked by: 01 (resolved 2026-11-02)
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

## Resolution

Shipped 2026-11-02.

- The gate asks. `BootRequest` gained `extensionAccount`, WasmHyfaeEngine
  passes it to the glue as `init`'s seventh argument (`useExtension`), and the
  glue resolves `window.nostr.getPublicKey()` before hy_init exactly as it
  always did - the async-to-sync boundary did not move, only who asks. A
  `BootRequest` field rather than a stored mode, because the identity belongs
  to the account being opened.
- Offered in two places, one verb each. The picker gets a row of its own ("Add
  the account in your browser extension") above the add row, and the create form
  gets a fourth link beside the recovery-phrase and backup ones - the picker
  because an account belongs in a list of accounts, the create form because that
  is the screen a cold device opens on and a reader who came to install an
  extension wants it immediately. The picker's row is absent once a marker slot
  is listed, so the same verb never appears twice on one screen; its note is the
  marker slot's existing custody sentence.
- Absent, not greyed out, when no provider is present. Read through
  `nip07AvailableProvider` (a provider, so a widget test can hold either answer;
  the native tiers answer false and the row simply is not there).
- **The Settings toggle is retired outright, not demoted.** The ticket expected
  it to become "a per-account fact the account screen shows" - that fact already
  exists (`account_screen.dart` shows `accountCustodyExtension` /
  `accountCustodyLocal` under the npub, and already hides the change-passphrase
  section for an extension account), so keeping the toggle would have meant
  offering the same choice with different words in two places for no added
  knowledge. Deleted: the tile, its four `settingsIdentityMode*` keys in both
  .arb files, `readIdentityMode`/`writeIdentityMode` from the seam, the
  `identityMode`/`setIdentityMode` RPCs on the bridge, and
  `identity_mode_types.dart` (nothing was left to name the constants). The
  restart snackbar went with it: the choice is no longer something applied to a
  running engine, it *is* the boot.
- The stored `identityMode` stopped being a control and became a record. It is
  now written by the bridge after a boot that **succeeded**, naming the identity
  that actually opened, and is read by one kind of boot alone: one that carries
  no credentials and no verb (a reload, the app's own probe). Three bugs lived
  in the old "apply to whichever launch comes next" reading: a stale pointer
  outvoted a passphrase typed at the gate, it outvoted a create, and a browser
  whose extension was later uninstalled could not boot at all - the loud refusal
  the bridge owes a chosen extension fired on a boot nobody chose.
- Two smaller things the same path needed. A boot that opens the extension's key
  now sends the engine no envelope even when the single-account preload settled
  on a local slot (handing both would let hy_init open the key the reader did
  not pick). And a boot that *rejected* is no longer memoized: the handshake
  rejection never reaches hy_init, so there was no engine to tear down and
  nothing dropped the cached refusal - the second tap on the new row would have
  returned the first refusal forever, which is the exact failure this file's
  status-path comment warns about, on the path that had no test yet.
- `useExtension` counts as an answer to ticket 01's hold. That closes the gap
  ticket 01 named as still owned here: a browser that set the mode from the
  toggle and never completed a boot has no marker row to tap, its held
  credential-less boot reads `no-account`, and the create form's new link is the
  one tap that gets it back in.
- **The refusal is the gate's own sentence, not a reason.** A provider that is
  absent mid-session or that the reader refused at its own prompt rejects before
  the engine exists: there is no account-state refusal, and `AccountReasons` is
  the app's mirror of `backend/pkg/v3/account` - inventing a value for it would
  put a non-engine string in the list `account_gate_test` reads as "everything
  the engine can answer with". So `onBoot` answers whether an account opened (the
  one fact the caller cannot reconstruct: a refusal with an empty reason looks,
  from the gate, like the success that unmounted it) and the gate holds
  `_extensionRefused`, ranked under every field sentence so a mistake the reader
  can fix in a box always wins. Without that sentence the tap is invisible - the
  complaint this whole batch started with, in a new place.
- Scope note, corrected: this ticket's first bullet ("the picker's row for an
  extension-mode slot answers with the extension") was already true - multi-account
  ticket 04 made a marker row boot on the tap alone, and that tap names the
  account, which clears the hold. Nothing changed there beyond the refusal
  sentence it now shares with the new row.

Verified: `node --check web/hyfae_bridge.js`; `flutter analyze` at its 4-info
baseline; full frontend suite 672 green, including `gate_extension_test.dart`
(6 tests: the verb offered when a provider exists, absent when it does not, one
picker row not two when the account is already listed, the refusal shown with the
form unchanged beneath it, and the field sentence outranking it) and a boot-shape
test that the flag never reaches a Go engine. The three gate suites' `onBoot` stubs
now answer a bool; two of them answer "an account opened" and say so, so nobody
reads a stub's refusal as a tested one.

Not verified: the bridge, by the standard this repo already holds for that file -
`node --check` plus the Dart seams, because there is no JS harness to add a case
to. So the `useExtension` branch, the pointer write and the rejection reset are
read, not run; and no live NIP-07 round trip has ever been driven in this repo
(nip07-extension-identity 02 recorded the same gap on 2026-10-14, and it is still
the open half of that feature). Nothing here was looked at in a browser either, so
how the new row and the fourth link *read* on a real screen is unverified - the
render gates cannot run in this environment. The owner's check with nos2x
installed: cold browser → the gate offers the extension's account → the extension
asks to connect → allow, and the app comes up under that key; deny, and the
sentence appears under the same screen; log out, and the gate stays (ticket 01);
tap the row again, and back in.

For ticket 02: the resume path must still refuse while the hold is set (01's
note), and an extension account can never have a resume - there is no envelope to
unwrap, which is also why this ticket's row is the only way in for those
accounts. The `identityMode` record is the thing per-account resume replaces:
once a resume names an account, nothing needs to ask what this browser last
opened.
