# 03 — FFI ABI: //export hy_demo_seed

Type: task
Status: resolved (2026-11-03)
Blocked by: 01

## Body

`cmd/hyfae_ffi/demo_seed.go`, following the `hy_slots_json` precedent
(free-standing //export, works with no booted engine, errors inside the
JSON, defensive autoload on the Dart side).

- Request `{"dataDir": "/abs", "force": false}` → response
  `{"ok":true, "pubkey", "pubkey8", "reseeded", "counters":{...}}` or
  `{"error":"…"}`.
- Idempotency: existing `mode:"demo"` slot → `reseeded:false` and no
  work. `force:true` → refuse deleting any non-demo slot, delete the
  demo slot directory, re-seed.
- Seal the demo identity with the public constant passphrase
  `"demo-mushroom-grove"` (≥8 chars; threat-model note in spec and the
  const's comment). Write `slot.json` with `mode:"demo"` and
  displayName "Demo Explorer". Place DB at
  `<dataDir>/<pubkey8>/hyfae_v3.db` (the DSN both the frontend and
  engine default compute).
- Tests (cmd/hyfae_ffi/demo_seed_test.go, temp DataDir): seed →
  slotsJSON lists one `mode:"demo"` slot; InitEngine + constant
  passphrase unlocks; re-call → reseeded:false; force → re-seeds;
  force-delete refuses a non-demo slot.

NOT a module op: apidocgen / BACKEND_API.json untouched.

## Comments

## Answer

Done 2026-11-03. `cmd/hyfae_ffi/demo_seed.go` carries the seam
(hy_demo_seed //export in main.go, registered alongside the
hy_slots_json precedent: free-standing, no booted engine, errors
inside the JSON, never a C failure). Request/response exactly as
spec'd: `{dataDir, force}` → `{ok, pubkey, pubkey8, reseeded,
counters}` or `{error}`. Idempotent on `mode:"demo"` slots
(reseeded:false, counters nil, no work); `force:true` deletes only
proven demo slots — `findSlot` refuses prefix collisions and a
non-demo slot at the demo pubkey8 makes the delete refuse outright
(pinned by TestDemoSeedRefusesToTouchNonDemoSlots via a restore of
the demo mnemonic into a test-passphrase slot). demoseed gained
`DemoMnemonic()` (scenario.go) so the FFI layer seals the pinned
identity without re-deriving the cast. apidocgen / BACKEND_API.json
untouched — the freshness test stays green.

Two findings shaped the ticket beyond the plan:

- **Born-purged marker.** InitEngine's one-time firehose cleanup
  (engine.go purgeFirehose) deletes kind:1 notes from authors the
  node neither is nor follows — and the demo follows only art and
  fay, so cay's, dee's, and gus's posts were eaten at first boot
  (feedRows 4, want 7). The seed ran over a fake wire, so nothing
  was ever firehose-ingested; `markBornPurged` writes the cleanup's
  own settings marker (`firehose_purge_done`) into the fresh store,
  claiming the cleanup's postcondition without running it. A forced
  re-seed recreates the slot directory and the marker with it.

- **Same-second follow-edition reorder bug (production fix, follow
  module, its own jj change in the stack).** The flaky "trust shares
  never arrived from: fay" in the demoseed suite root-caused to a
  genuine follow-module bug: the scenario's two day-0 follow.adds
  commit within one Unix second, each edition publishes on its own
  goroutine, and the receiver's staleness guard is a strict
  less-than — so equal-stamp editions arriving out of order let the
  older list replace the newer one, silently dropping the demo→fay
  edge from fay's store. fay's later broadcast then found zero
  recipients and the day-0 trust share never reached the demo
  account. Fix: `Follow.commit` stamps a same-second successor one
  second past the stored version (strictly increasing, NIP-02
  created_at still within relay-tolerated skew). Regression test
  TestFollow_SameSecondEditionsSurviveReversedDelivery (follow_test)
  pins both halves — strictly-increasing stamps under a frozen
  clock, and reversed delivery leaving the newer list intact — and
  was mutation-checked (bump disabled → both assertions fail).

Verification: FFI tests green (boot with the constant passphrase
reads all 7 scripted posts, idempotency, force, refusal); demoseed
suite 25×-loop green after the fix (the flake previously reproduced
roughly 1-in-3 under instrumentation); follow + rating suites green;
gofmt + go vet clean on touched files.
