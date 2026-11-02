# 04 — frontend: Demo row in the account picker

Type: task
Status: open
Blocked by: 03

## Body

- Defensive lookup of `hy_demo_seed` in `hyfae_bindings.dart` (pattern
  :100-103/:163 — row hidden on an old .so); native seam modelled on
  `account_store_none.dart`; web seam returns "unavailable" and the
  picker hides the row.
- `AccountSlot.isDemo` getter on the parsed `mode` literal — detection
  is never the display name.
- `_DemoAccountRow` beside `_AddAccountRow` (account_gate.dart ~1408):
  - No demo slot: "Try the demo" → seed with busy spinner + note (reuse
    the gate's busy contract) → auto-boot
    `BootRequest(passphrase: kDemoPassphrase, accountPubkey: pubkey)`.
  - Existing demo slot: "Demo" → boot directly with the same shape.
  - Long-press/overflow on the existing-demo row → confirm sheet →
    `force:true` reseed → boot. ("reset demo" affordance.)
- Boot skips recovery/name/tour automatically: `createAccount` stays
  false (`createdAccount` unset, bootstrap.dart:64).
- Failure: inline error under the row (the `_extensionRefused` surface),
  row re-enabled, NO BootRequest sent.
- l10n keys (en + cs): `accountGateDemoRow`, `accountGateDemoSeeding`,
  `accountGateDemoOpenNote`, `accountGateDemoFailed`,
  `accountGateDemoReset`. Doctrine: HyfaeTokens/HyfaeText, 11px floor,
  no emoji, hyphen not em-dash in new copy.
- Widget test `test/account_picker_gate_demo_test.dart` (modelled on
  account_picker_gate_test.dart): seed-then-boot happy path asserts the
  BootRequest shape incl. `createAccount == false`; failure path shows
  inline error and re-enables; existing demo slot boots directly; reset
  sends force:true.

## Comments
