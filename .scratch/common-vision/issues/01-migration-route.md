# Migration route: does v3 grow up, or does live swap under?

Type: grilling
Status: resolved

## Question

Does `pkg/v3` grow upward into its own engine/router/module layer with the frontend re-pointed at it, or does the live `pkg/engine` + `pkg/router` + 16-module surface stay and get its internals re-pointed at v3's `network`/`wot`/`repository`?

The original plan was the latter, and the router design is considered good — it makes new modules easy to add. But that module abstraction sits directly on the layer described as badly designed, so keeping it constrains v3 to fit a shape that may be part of the problem.

Resolve:

- Which route, and why the other was rejected.
- Which module boundaries survive verbatim, which are re-cut.
- What the first vertical slice is — one module working end-to-end on v3 — that proves the route before the rest follows.
- What happens to `pkg/store` when `pkg/v3/repository` arrives: coexist, or replace?

This is the highest-leverage decision on the map; several other tickets are blocked on it.

## Answer

**Route A, scoped: `pkg/v3` grows upward.** The live tree is not re-pointed; it is superseded module by module and kept intact as a working reference until its last in-scope module lands.

### Why

The deciding fact was not the code shapes but the stated reason v3 exists:

> "I needed common ground (network layer, signing layer, common objects, etc.) that other modules could use. The original design did not have these things."

That is an **absence of shared substrate**, not a broken-networking or bad-storage problem. Any route that keeps the live modules — each hand-rolling against `db.Q` with sqlc structs and `sql.NullString` in their signatures, ~105 call sites in twitter and wiki alone — preserves exactly the thing the rewrite exists to escape. A third option considered mid-ticket ("Route C: swap only the network layer, adapt v3's injected store to live storage") was **rejected for this reason**: it targets what is *broken* rather than what is *missing*, and was recommended on a false premise (that the FFI contract was a fixed point). Nothing is frozen.

Route A's cost is also far lower than the raw LOC suggests, once scope is applied:

- Out-of-scope modules are stubs and are dropped, not ported: reddit 148 L, market 61 L, stories 102 L.
- `pkg/network`, `pkg/relay`, `pkg/rendezvous`, `pkg/swarm` are not ported at all — `pkg/v3/network` (3,564 L) replaces them.
- The in-scope module surface is ~6,900 LOC, not 12,350: friendship 928, twitter 2,194, comment 410, wiki 2,681, identity 452, media 232.
- Engine + router is 388 LOC total, and rewriting it is considered easy.

The modules are bloated *because* there is no substrate — twitter and wiki are near-identical boilerplate around `db.Q`. On shared primitives they should shrink rather than transfer one-for-one.

### What survives, what is re-cut

- **The router *pattern* survives; its implementation moves.** The one-method contract `Handle(operation string, payload json.RawMessage) (json.RawMessage, error)` is good and is kept.
- **The module contract is re-cut to close two leaks.** Today `SetManager(*relay.Manager)` is a privately-declared optional interface type-asserted by the engine, and `RegisterSync(...)` is a *free function* the engine hardcodes a call to — so adding a module means editing `engine.go`. Lifecycle and subscription registration become part of the module contract instead of the engine's body.
- **`pkg/store` is not carried over.** v3's `repository` port (interfaces, `WithTx`, `ErrNotFound`) is the target shape; its 4-table schema must grow, but the live 47-table / 163-query model is not migrated wholesale.

### Slice order

**friendship → twitter → comment → wiki**, with identity and media pulled in as those require. Friendship is the smallest surface that still exercises the whole stack (identity, relays, gift-wrap, sync), and nothing else matters if two people cannot connect. Wiki is last of the four because it additionally depends on backfill, and pairing two unproven layers in one slice would confound the result.

### Module scope

- **Dropped**: reddit, market, stories — from the backend and from the app's nav.
- **Kept**: **bazaar**, deliberately. Not for the least-viable product, but as a live indicator of "what's to come" and a demonstration of the app's modularity. It doubles as the cheapest available test of the new module contract: if a showcase stub is not trivial to write against the substrate, the contract is wrong.

### Gate before the first module port

No module ports until the substrate exists. "Common ground" is: **network layer** (v3 has it), **common domain objects** (v3 `social` is thin at 110 LOC), **storage port**, **WoT**, **an event/subscription primitive**, and a **signing layer** — which currently exists in *neither* tree (v3 has no signer package; live has `pkg/identity` doing dual-key generation; ADR 0003 specifies `Signer`/`LocalSigner`/`RemoteSigner` but it is unbuilt).

The precise contract is deferred to [The substrate contract: what "common ground" must provide](12-substrate-contract.md), gated on [What a module author needs](11-module-author-research.md) — research requested explicitly, to find what must be abstracted so modules are easy to develop.

### Correction (from [P2P layer scope](09-p2p-scope.md))

**`pkg/swarm` is excluded from the "not ported" list above.** The blanket call that `pkg/network`/`pkg/relay`/`pkg/rendezvous`/`pkg/swarm` are all replaced by v3/network does not hold for `pkg/swarm`: it embeds real, working Yggdrasil-as-libp2p-transport, real Bitswap content exchange, and real CIDv1 content-addressing — none of it matching what was reported broken (rendezvous convergence, WoT computation), and v3 has zero P2P transport implementations to replace it with. `pkg/network`, `pkg/relay`, and `pkg/rendezvous` are still superseded by v3/network as originally decided; only `pkg/swarm` is kept, wired into the new engine/router substrate as a standalone module.

### Consequences

- The FFI contract and `frontend/BACKEND_API.md` are **not** fixed points; both may change. The ~153 operations are not a constraint.
- Two WoT implementations and two trees coexist during the transition, by design.
- ADR 0019 (FFI-only integration) is already falsified by `cmd/httpapi`; this decision supersedes it. A new ADR should record the transport-neutral engine core with thin frontends.
