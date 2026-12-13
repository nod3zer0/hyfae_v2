# Implement local account deletion

Type: task
Status: resolved

Implement the behavior in `../spec.md` across native, browser, account picker, and active Account screen.

## Answer

Implemented local-only deletion through `hy_delete_account_json`, the browser bridge, and `deleteAccountSlot`. The picker and active Account screen both confirm before deleting. Active flows hold/revoke the session and stop the engine before touching storage; other accounts and published events remain unchanged.

Native tests cover selective deletion, active-account refusal, and prefix-collision refusal. Flutter tests cover confirmation, cancellation, selective row removal, and failure. Rendered scenarios cover both confirmation surfaces. The real-WASM `account_delete` flow deletes one of two accounts, preserves and reopens the survivor, then deletes the active account, including OPFS handle-release backoff.

## Comments
