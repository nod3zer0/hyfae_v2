# The frontend contract after the rewrite

Type: grilling
Status: resolved
Blocked by: 12

## Question

Graduated from fog once the migration route was settled. Route A supersedes the live engine, and nothing is frozen — the FFI contract and `frontend/BACKEND_API.md` may both change. So what replaces them?

Context: `cmd/hyfae_ffi` and `cmd/httpapi` are thin wrappers over `engine.Handle`/`Subscribe`, exposing ~153 operations across 16 modules. Dropping reddit, market and stories removes some; bazaar is deliberately kept as a modularity showcase.

Decide:

- Does the `Handle(module, operation, payload)` JSON-over-FFI shape survive, or does the new module contract imply a different frontend surface?
- Does `frontend/BACKEND_API.md` remain the source of truth, and is it hand-written or generated from the module contract?
- Do FFI and HTTP both remain first-class, and is the HTTP frontend still justified as "proof the engine core is transport-neutral"?
- What happens to the Flutter side during the transition — does it point at old and new engines simultaneously, or switch once at the end?
- Which nav entries and screens are removed alongside the dropped modules.

Outcome replaces ADR 0019 (FFI-only integration), which is already falsified by the existence of `cmd/httpapi`.

## Answer

### The generic envelope survives, on architectural grounds

`Handle(module, operation, payload)` stays as the FFI/HTTP boundary shape. **Correction made mid-session**: the first pass justified this by compatibility with existing tester app builds — wrong reasoning, since nothing is deployed yet and there's no one to break. The real reason holds regardless: a single generic envelope is what lets modules be added without touching the frontend layer, mirroring [The substrate contract](12-substrate-contract.md)'s internal registry — the alternative (bespoke per-module FFI functions) reintroduces the exact "editing the engine to add a module" problem that contract exists to eliminate. JSON remains a reasonable, debuggable choice for a C ABI boundary independent of who consumes it.

### `frontend/BACKEND_API.md` becomes generated

Same file, same location, but generated from the module registry rather than hand-written — addresses real doc drift already observed once (the "Sorted by WoT" chip claiming behavior the code never had), independent of any compatibility concern.

### FFI and HTTP both stay; testbench is the third frontend

Confirmed — `cmd/httpapi` costs nothing extra to maintain (same `engine.Handle`/`Subscribe` underneath) and is genuinely useful for dev/testing without the Flutter app. *(Superseded 2026-10-30 by ADR 0040: `cmd/httpapi` was deleted with the pre-v3 engine it fronted. The reasoning above stays visible; dev/testing without Flutter is now `cmd/hyfsim` plus the module registry's test surface.)*

### New: remote and multi-device access is a named future direction, not built now

Raised while confirming Q1: future support for (a) the owner reaching their own device's API remotely, and (b) other people using a device remotely (both requiring auth). Neither is built for the LVP. Treated the same way Circles was: a constraint to keep in mind, not a build item — and it turns out to cost nothing to keep in mind, since `cmd/httpapi` is an ordinary HTTP server today with no auth layer, and adding auth middleware later doesn't require anything about its current shape to change. This connects to the multi-device (`DeviceLink`) and stable-node/`Gateway` concepts already deferred in [P2P layer scope](09-p2p-scope.md).

### No routing shim — hard cutover instead

Recomputed once the "protect live testers" premise was removed: **skip the shim.** Migrate all four slices (friendship → twitter → comment → wiki) on a branch; the app is unusable against that branch until done, then swap once. The shim existed solely to make an in-flight rollout safe for others — with no one else depending on the app mid-migration, building it would be solving a problem that doesn't exist yet.

### Confirmed unchanged

Reddit/market/stories nav entries and screens are removed; bazaar's screen stays as the modularity showcase — both restate decisions already made in [Migration route](01-migration-route.md).

### Consequence

ADR 0019 (FFI-only integration) is replaced, not merely corrected — the real decision is a transport-neutral engine core with FFI, HTTP, and testbench as equally thin frontends over one generic operation-dispatch contract.
