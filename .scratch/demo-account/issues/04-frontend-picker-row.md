# 04 — frontend: Demo row in the account picker

Type: task
Status: resolved (2026-11-03)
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

## Answer

Done 2026-11-03. The seam chain, bottom to top: hyfae_bindings gained the
defensive `hy_demo_seed` lookup (`demoSeedOffered` + `demoSeed(json)`,
the hy_slots_json idiom — an older `.so` hides the row instead of failing
the engine load); `DemoSeedOutcome` lives in account_slot.dart beside
`AccountSlot` (both seam tiers parse it, and neither may import the seam
that selects them); the seam exposes `kDemoPassphrase`, and two
assignable-over variables in the takeResumeNote idiom —
`demoAccountAvailable` (native: the library's own answer; web: not
offered) and `seedDemoAccount({force})` (native: documents directory +
the FFI call; web: null, never reachable). `AccountSlot.isDemo` reads the
mode literal, never the display name.

The picker: `_DemoAccountRow` beside the extension row (before the add
row, which stays last), shown only when the tier offers the seam AND no
demo slot is listed (the extension row's gap rule). First tap seeds with
the row's own note line as the busy sentence (the note is replaced, not
appended — the seed is genuinely seconds of engine work) and the tap goes
null while it runs (the disabled rule). A listed demo slot's tap boots
directly like the extension marker — its passphrase is a published
constant, so a form asking for it would be theater — and its long-press
is the reset ask: an AlertDialog whose confirm button wears red with the
theme's own onError pairing, and only the confirm reseeds with
`force: true`. Failure is the `_extensionRefused` shape: one sentence
where a form error would show, no boot sent, row re-enabled, cleared by
the reader's next move.

l10n: the ticket's five keys became seven — a reset confirm needs a
title, a body, and an action, and one key cannot be all three. En + cs
both written (cs had been untranslated for the whole picker batch; the
demo keys land translated). Doctrine held: tokens only, no new
`fontSize:`, no emoji, no em-dash in the new copy, both guards green.

Tests (account_picker_gate_demo_test.dart, five scenarios): seed-then-
boot (completer-staged busy state, then the BootRequest shape — constant
passphrase, seeded pubkey, `createAccount == false`, `keepSignedIn ==
false`), failed seed (sentence + no boot + retry works), listed demo
slot (tap-to-open, no form, no seed call), long-press reset (cancel does
nothing, confirm forces + boots), and the unoffered tier (row absent).

Verification: the five new tests, the 80 gate/picker/extension
neighbors, and both doctrine guards green; analyze clean on every
touched file. Full suite: 734 passed / 1 failed — the failure is
secret_store_io_test's keyring write refusing under parallel load,
unrelated to this diff and green in isolation (a second full run was
stopped by the harness for host memory pressure, not by any test). Not
performed here: the manual `flutter run` click-through against a real
`.so` (needs a device); the screenshot-harness pass is ticket 05's
optional reuse.
