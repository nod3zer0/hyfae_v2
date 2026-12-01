# 09 — frontend account gate: import submit, restore gaps, demo race, legacy decision

Type: task
Status: resolved
Priority: P0
Source: review P0 #10, M13, M14, finding 26

- Import form keyboard submit fires create-account: `account_gate.dart:996-1001` hardcodes `onSubmitted: _submitCreate` — use `_mode == AccountGateMode.backup ? _submitBackup : _submitCreate`.
- `_submitRestore` with empty paste boots as plain unlock (`:483-489` — add the local check `_submitBackup` has at `:193-198`); restore excluded from `_choosingPassphrase` (`:927-928`); extension-account tap ignores `_boot` refusal bool (`:527-530`).
- `_resolveDemoOffered` races the listing (`:275-277`) — gate on `_listingLoaded`.
- Legacy-plaintext migration path (`:226-230,377-382,685-700`, `AccountGateMode.legacy`, `readLegacyMnemonic`): KEEP until owner confirms no installed browser holds a pre-ticket-05 key — ask before deleting.

Acceptance: widget test for backup-mode submit + restore validation.

## Comments

## Answer (2026-12-01)
- Import form's confirm field now dispatches by mode (create→_submitCreate, backup→_submitBackup) — enter/done on an import form no longer creates a fresh empty account.
- _submitRestore gained the local checks: empty paste refuses with the engine's own badMnemonic sentence (a boot without words used to land as a plain unlock of nothing → picker/create), and the passphrase runs _passphraseFieldsFail locally.
- Restore joined _choosingPassphrase: its passphrase is a secret being chosen (seals the restored key), so it is confirmed like create and import — the weak-passphrase refusal now happens before the Argon2id round trip. The create-screen test pinned the old 2-field shape and is updated to the 3-field confirmed flow.
- _boot returns the opened bool; the picker's extension row routes through _bootExtension, which shows _extensionRefused on a refused tap (was: "tapped it and nothing happened").
- _resolveDemoOffered race: the locked case now waits for the listing (an in-flight listing makes empty _slots a lie — that was the rowless-picker race); the noAccount case keeps the probe's legitimate override of the settled create mode, and the build() settle point honors _demoOffered for the reverse race (probe after settle), which the old code could not do without re-pinning blindly.
- Legacy-plaintext migration path: KEPT pending owner confirmation (issue asks before deleting; owner-device exception may still be needed).
Verification: dart analyze clean; flutter test test/account_gate_test.dart + account_picker_gate_demo_test.dart — 33/33 green.
