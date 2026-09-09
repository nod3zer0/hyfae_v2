# The frontend contract after the rewrite

Type: grilling
Status: open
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
