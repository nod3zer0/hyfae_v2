# 03 — FFI ABI: //export hy_demo_seed

Type: task
Status: open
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
