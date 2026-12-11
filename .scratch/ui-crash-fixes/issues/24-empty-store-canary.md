# 24 - the empty-store canary and the shared async screen contract

Date: 2026-12-11 ~22:10. The user's report: "saved posts now load
forever. Network map won't load. My evaluations is also broken.
When we fix something something else breaks. Is there some design
issue?"

## The answer: yes — three compounding debts

1. **The single-connection store with exclusive OPFS handles
   (structural, wasm-only).** Every worker (seed, boot, checkpoint)
   takes exclusive sync access handles on the same files; Chrome
   releases a dead worker's handles asynchronously, so any
   boot-after-seed loses the race and the VFS hands the engine a
   broken open.
2. **Silent degradation.** The losing boot falls back to an empty
   in-memory database (the mirror treats "snapshot unreadable" as
   first run). Every read then answers empty and every ingest fails
   `no such table: notes` once a second — forever. No boot failure,
   no verifier catch (the schema was correct when the store was
   handed over; the *connection* died later and database/sql
   replaced it with a fresh, empty `:memory:`). This is exactly the
   user's console: the ingest handlers' once-a-second error burst,
   and saved/map/evaluations "loading" against a store with nothing
   in it.
3. **Per-screen bespoke load/error plumbing.** ~20 read-backed
   screens each hand-roll (or omit) the failure surface. Fixing the
   thread screen's eternal spinner left saved/map/evaluations
   invisible until the user hit them — the whack-a-mole generator.

## What this change fixes

### 24a - the OPFS handle race (hyfae_worker.js)

`openOpfsHandles` retries each `createSyncAccessHandle` (20 x 50ms)
instead of losing the boot to a dying sibling's handles. Measured:
a force-reseed followed by an immediate boot reproduced the
`createSyncAccessHandle` error and a hung boot twice; with the
retry the same sequence boots the full seeded demo.

### 24b - the live-schema canary (backend)

`SQLStore.LiveSchemaHealthy()` — one sqlite_master read per core
table; the mirror beat calls it every tick (BEFORE the `due()` gate:
a schemaless store writes nothing, so due() would never fire and the
shape would go unnoticed forever). On failure
`RecoverLiveSchema(ctx)` re-runs the boot sequence — schema exec,
FTS init, verify — restores the last OPFS snapshot over the live
database (whose data is intact; only the connection died), and
rebuilds the materialized pools. A store that loses its schema now
heals to the last checkpoint within one beat instead of serving
emptiness forever. Native builds: js-only file, native no-ops.

### 24c - the shared async screen contract

`AsyncScreenView` (+ the riverpod adapter `toViewValue()`): one
loading/error+Retry/empty/data contract for read-backed screens.
The thread screen's error+Retry shape, generalized; the map's
timeout-vs-other distinction stays its own via copy. Adopted:
- saved posts screen (full adoption)
- network map screen (its bespoke branches already met the
  contract's intent; gained the discoverable Retry button beside
  pull-to-retry)
- profile evaluations section (error state gained Retry; the empty
  state deliberately carries none — nothing to retry)

New screens get the contract by construction; a screen cannot ship
the spinner-forever shape by omission.

## Verification

- Canary tests under Node (js build): healthy-store no-op,
  dropped-schema heal, nil-safety — 4/4 PASS; the mirror-contract
  suite stays green.
- `make wasmtest` all PASS; wasm rebuilt; e2e bundle pair
  byte-identical.
- flutter analyze 0 errors; targeted suites 20/20 + 13/13; full
  flutter suite at write time.
- Live: demo force-reseed + immediate boot with content, the three
  surfaces' ops answer in 2-4ms through the bridge.

## Open

- pin_bench's 300-note replay stalls (37/300 then silence) — the
  big-ingest stall family, own ticket.
- demoseed drain flake ("profiles never arrived for: dee" under
  parallel test load) — timing-sensitive, needs its own look.
- The remaining ~15 screens adopt AsyncScreenView incrementally as
  they are touched.

## 24d - the whole-tree sweep (2026-12-11 ~22:15)

"Adopt the rest incrementally" audited across every read-backed
screen. The inventory found the codebase in better shape than the
"~15 screens" framing suggested — the settings family already rides
StorageErrorPanel/_LoadErrorRow/_BreakdownError (all with retry),
and diagnostics, WoT history, hidden-content-log and
network-view meet the contract with complete bespoke branches. The
contract's rule is "no screen may lack error+retry", not "all
screens look identical", so those keep their shapes.

The real gaps, all closed:

- objects_screen — adopted AsyncScreenView (bare error sentence, no
  retry).
- data_saver_screen — adopted (error sentence in RED — the words
  carry the failure, not the hue; the icon keeps the color — and no
  retry).
- standing_requests_screen — adopted (bare `_Message`, no retry).
- relay_detail_screen — partial: red error words re-tiered to
  textPrimary (the map's measurement comment is the precedent) and
  the Retry button added beside pull-to-retry.

Verification: full flutter suite +898 all passed; analyze 0 errors
(the two unused-import warnings in the touched tests' files
predate this change and were not introduced by it); e2e bundle
rebuilt, engine wasm byte-identical.
