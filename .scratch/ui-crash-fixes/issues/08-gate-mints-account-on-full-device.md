# 08 — "all subscriptions gone": the gate minted a fresh account on a full device

Date: 2026-12-10 21:38. Build `lqvmruzm+b54241a5` (the backfill fix in).

## Report

"Once again all subscriptions gone." The log shows the boot probe
answering `EngineInitException(reason: choose-account, 12 accounts)`
and then — inside the same second — a second boot with
`createAccount:true` from `_AccountGateState._submitCreate`
(account_gate.dart:452, Enter in a password field at :1351), producing
db `hyfae_v3-14dcb838.db`, identity `14dcb838`. A fresh account has no
subscriptions by construction.

## Diagnosis

Not data loss. The picker held twelve rows (they are in the boot
config), but the reader ended up in the **create form** and an Enter in
its autofocused passphrase field submitted it with no confirmation. The
path: picker → add-account row (last row, below the twelve) → create
form with autofocus → Enter → `createAccount:true` → fresh empty
account. The 21:31 log's duplicate `wtest6` (two slots, same display
name) is the same shape from the previous session.

Two stacked defects made the trap easy:

1. The add flows' passphrase field **autofocuses**, so an Enter aimed at
   nothing (a reader scrolling the list, or reaching for the search box)
   becomes the form's submit in the instant the keyboard handles it.
2. An explicit create/restore/import on a device that already lists
   accounts lands **silently** — the engine's own guard
   (`ReasonAccountExists`) only fires when the *new* key collides with
   an existing pubkey, never for "you asked to mint on a full device".

## Fixes (frontend/lib/src/app/account_gate.dart)

- `_confirmExplicitCreate`: the create/restore/backup submits open a
  confirm dialog when `_addingToList` (the device lists accounts),
  naming the count and the empty start; cancel returns with typed text
  intact. Cold-device create (reason `no-account`) skips the dialog.
- The add flows' passphrase field no longer autofocuses
  (`autofocus: _mode != backup && !(_addingToList && _choosingPassphrase)`);
  the cold-device create keeps focus.

l10n keys `accountGateCreateConfirm{Title,Body,Action}` (en + cs),
plural-aware count in the body.

## Recovery for the owner

Nothing was deleted. The twelve accounts are intact under their slots
(1413d13e, 230ae7fc wtest1, 3815db42 wtest5, 66ca80f3 wtest6,
820306c0 wtest11, 84f61ba1 wtest6, 8f473357 s1, cea695a7 wtest2,
d6ed0a67 est1, da2d2f79 t1, e0f9bdba test1, e2ac4e83 g1). The stray
13th (`14dcb838`) can be removed in Settings; the subscriptions live in
whichever slot the reader actually used (wtest6/66ca80f3 in the 21:31
session).

## Verification

`flutter analyze` 0 errors; gate suites green (account_gate_test 26,
account_picker_gate_test updated to pin both the cancel and confirm
paths, gate_extension_test); full `flutter test` +891 passed, 5 skips;
bundle rebuilt, `web/hyfae.wasm` synced with build/web-e2e.
