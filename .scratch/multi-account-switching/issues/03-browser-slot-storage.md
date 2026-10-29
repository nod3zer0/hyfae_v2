# 03: Browser - slot storage in IndexedDB and a per-account OPFS database

Type: task
Status: open
Blocked by: 02 (the selector contract this codes against)
ADR: 0037, 0040

## Why

The browser tier today has exactly one of everything: one `sealedKey` row and
one `identityMode` flag in IndexedDB `hyfae-identity` / store `kv`
(`web/hyfae_bridge.js`), one `hyfae_v3.db` in OPFS (`web/hyfae_worker.js`).
The 01 decisions need N of the first two and one-each of the third, keyed by
the same pubkey the Go slots (02) are keyed by.

## Scope

`frontend/web/hyfae_bridge.js`, `frontend/web/hyfae_worker.js`, and their Dart
call-sides in the account-store seam and the bridge client.

- **Records keyed by pubkey.** The kv store trades its two singleton keys for
  per-pubkey records (envelope, mode, cached display name + avatar URL - the
  same fields as the Go sidecar in 02, one shape on both tiers). A marker slot
  (NIP-07) is a record with no envelope, mode=extension.
- **OPFS DB per account**: `hyfae_v3-<pubkey8>.db` (+ its `-journal`/`-wal`).
  The worker derives the file name from the boot's slot selector the bridge
  now sends, mirroring the Go-side default DSN from 02.
- **The model artifact stays shared.** `static-embedding.hyfm` in OPFS is
  account-independent and hundreds of times larger than any slot file;
  duplicating it per account is the one copy this split must not make.
- **Listing for the picker.** A read path the locked gate can call for the
  slot list (public fields only), matching the Go listing op's answer shape.
- **The Dart seam.** `account_store_web.dart`'s write/read of `sealedKey`
  (including `lastBootKeyPersisted`) gains the pubkey its caller already
  knows, so the recovery screen's "this device kept it" sentence keeps being
  checkable per slot. The native seam is untouched (Go owns native slots).

## Boundaries

- No encryption changes: the envelope stays the only sealed thing; the slot
  record is public by design (01 decision 1) and must never grow a secret.
- The picker UI itself is 04; this ticket ends at storage plus the listing
  answer, with `node --check` and the bridge's existing test seams green.
