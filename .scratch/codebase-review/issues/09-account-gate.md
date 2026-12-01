# 09 — frontend account gate: import submit, restore gaps, demo race, legacy decision

Type: task
Status: open
Priority: P0
Source: review P0 #10, M13, M14, finding 26

- Import form keyboard submit fires create-account: `account_gate.dart:996-1001` hardcodes `onSubmitted: _submitCreate` — use `_mode == AccountGateMode.backup ? _submitBackup : _submitCreate`.
- `_submitRestore` with empty paste boots as plain unlock (`:483-489` — add the local check `_submitBackup` has at `:193-198`); restore excluded from `_choosingPassphrase` (`:927-928`); extension-account tap ignores `_boot` refusal bool (`:527-530`).
- `_resolveDemoOffered` races the listing (`:275-277`) — gate on `_listingLoaded`.
- Legacy-plaintext migration path (`:226-230,377-382,685-700`, `AccountGateMode.legacy`, `readLegacyMnemonic`): KEEP until owner confirms no installed browser holds a pre-ticket-05 key — ask before deleting.

Acceptance: widget test for backup-mode submit + restore validation.

## Comments
