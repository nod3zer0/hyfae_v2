# 03: Browser - slot storage in IndexedDB and a per-account OPFS database

Type: task
Status: resolved 2026-10-30
Blocked by: 02 (the selector contract this codes against)
ADR: 0037, 0040

## Resolution

- **Records keyed by pubkey** (`web/hyfae_bridge.js`). The kv store's two
  singletons became `slot:<pubkey8>` records of the 02 shape
  (`pubkey8/pubkey/mode/displayName/avatarUrl/envelope`), written through one
  merge helper so a partial patch (a profile refresh, a re-seal) never blanks
  the halves it did not bring. A marker slot is a record with no envelope and
  mode `extension`. Listing answers the public halves only (`slots()`); the
  envelope crosses exactly once per boot (the init preload) or per write (the
  sealed packet).
- **OPFS DB per account** (`web/hyfae_worker.js`): `hyfae_v3-<pubkey8>.db`
  plus journal/wal, opened after the account is known. That ordering is the
  ticket's one real design point: the name needs the pubkey8, a create's
  pubkey8 is unknowable before the engine runs, and OPFS sync handles cannot
  be opened lazily from inside Go's synchronous VFS. So the boot is now two
  stages. A new js-only export `hy_prepare_account`
  (`backend/cmd/hyfae_ffi/identity_js.go`, `main_js.go`) runs the account half
  (unlock, create, adopt) and names the account; the worker then pre-opens
  THAT account's handles, sets `dbDsn`, and calls `hy_init`, whose accountFor
  consumes the staged answer rather than resolving again — the Argon2 open is
  paid exactly once. A prepare refusal never opened a store, so the failed
  boot has nothing to clean up.
- **The model artifact stayed shared**: `static-embedding.hyfm` untouched.
- **The Dart seam** carries the pubkey its callers already knew:
  `BootRequest.accountPubkey` → `bridge.init`'s sixth argument;
  `adoptSealedKey(pubkey, blob)` and `lastBootKeyPersisted(pubkey)` through
  `account_store_seam/web/none`, with the passphrase-change form and the
  recovery screen naming their account. The bridge's `keyPersisted` getter
  became a per-slot map read through `keyPersistedFor` (an unknown name
  answers null, so the recovery screen's pre-identify call degrades to
  "question does not arise").
- **Profile cache**: the engine's self-profile hook publishes a public
  `{pubkey, displayName, avatarUrl}` global; the worker relays it
  (`slotProfile` message, flushed after each send and on every pump beat) and
  the bridge merges it into the record — the picker rows 04 renders can show
  names without opening anything.
- **Gap safety**: a stale bridge that sends only a blob gets one synthesized
  anonymous slot (empty pubkey8, mode local), which the 02 policy opens
  unasked; wasm and bridge ship from one build, so this is a courtesy, not
  the contract. `sealedKeyGlobal` widened from the bare blob to the slot
  packet in the same change that taught the bridge to read it.
- Verified: `GOOS=js GOARCH=wasm go build -tags nop2p` and the native build,
  `go test ./cmd/hyfae_ffi`, `node --check` on both web files, `flutter
  analyze` (clean on touched files), `flutter test` (all green). Ticket 02's
  `config.slots` field is now consumed on this tier; the native tier still
  ignores it as documented.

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
