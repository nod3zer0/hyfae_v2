# Local account deletion

## Scope

Delete an account from this device through the locked account picker or the active Account screen.

Deletion removes only the selected account's local artifacts: sealed key/slot record, account database and SQLite siblings, cached local content, and saved sign-in. Other accounts and legacy plaintext remain untouched. Published Nostr events and keys held by a browser extension are not deleted or retracted.

## Required behavior

- A destructive confirmation names the account and the local-only consequences.
- Active-account deletion holds/revokes the session, shuts down the engine/worker, deletes storage, then opens a fresh picker.
- Inactive deletion preserves every other account.
- Native validates the full pubkey before removing its 8-hex slot directory and refuses a live account.
- Web shuts down the resident worker before removing OPFS files and IndexedDB slot/resume records.
- Failure surfaces a retryable error; it never reports success.
- Native, widget, rendered, and real-WASM coverage exercise the operation.
