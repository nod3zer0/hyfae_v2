# The substrate contract: what "common ground" must provide

Type: grilling
Status: resolved
Blocked by: 11

## Question

The migration route decision established that **no module ports until the substrate exists**. This ticket defines that gate precisely enough to know when it has been met.

"Common ground" was named as: network layer, signing layer, common objects — plus, from the inventory, a storage port, WoT, and an event/subscription primitive. Current state of each:

| Primitive | State |
|---|---|
| Network layer | Exists — `pkg/v3/network`, 3,564 LOC |
| Common domain objects | Thin — `pkg/v3/social` is 110 LOC: `Node`, `Contact`, `FollowGraph`; `Note` lives in `network` |
| Storage port | Exists as a port — `repository` interfaces + `WithTx` — but only 4 tables / 17 methods |
| WoT | Exists but regressed — in-memory, single scalar, never persisted |
| Event/subscription primitive | Missing — today it is free `RegisterSync` functions hardcoded in `engine.go` |
| Notifier | Missing entirely — see [Friend-bridge notifications: in or out?](08-friend-bridge-scope.md). Now in scope for the LVP: in-app only, author-aware (comment/reaction/friend-accept), no OS push. Registration shape belongs to this contract, not a bespoke mechanism. |
| Signing layer | **Missing from both trees** — v3 has no signer; live has `pkg/identity` doing dual-key generation; ADR 0003 specifies `Signer`/`LocalSigner`/`RemoteSigner`, unbuilt |
| Sealer / encryption boundary | **Missing** — see [What "Circles later" forbids today](10-circles-constraints.md). `pkg/friendship` hand-rolls its own encrypt/gift-wrap sequence instead of reusing the `messaging.PublishEncrypted` primitive that already exists for exactly this; ADR 0004's `Sealer` interface is specified but has zero implementation. Fix regardless of whether Circles ever ships. |

Decide:

- The definitive list of substrate primitives, and the minimum each must do before the friendship slice starts.
- The **module contract** itself: what a module implements, what it is handed, and how lifecycle and subscription registration are expressed so that adding a module never means editing the engine.
- Where `Note` belongs — it is currently in `network`, which couples every module's core domain type to the transport package.
- Whether the signing layer follows ADR 0003's port shape, and whether `RemoteSigner`/NIP-46 is in or out for the least-viable product.
- How much `repository` must grow to support the friendship slice specifically — not all four modules at once.

Outcome defines the substrate section of `VISION.md` and rewrites ADR 0003.

## Answer

### The friendship-slice minimum is nearly the whole substrate

Cross-referencing the substrate table against what friendship actually does — establish trust relationships, share trust data (Sealer), persist friend/request state (storage port), send/receive gift-wrapped events (network + signing), fire a friend-request-accepted notification (Notifier) — confirms **every substrate primitive except WoT** is required before the friendship slice can start. WoT isn't needed until the twitter slice, the first thing that ranks by it. This confirms rather than revises the reasoning behind choosing friendship first in [Migration route](01-migration-route.md): it was picked specifically because it's the smallest surface that still exercises the full stack, and it does.

### Module contract: the Caddy-shaped proposal is adopted as decided, not just recommended

One required `HyfaeModule() ModuleInfo{ID, New}` method; optional capability interfaces (`Provisioner`/`Validator`/`Handler`/`Subscriber`/`Worker`/`CleanerUpper`) with compile-time interface guards; a typed `Context`; generic `Op[Req,Resp]` for operations; subscriptions **returned as data**, with the host owning idempotency/recovery/restart rather than modules calling `go` themselves; `init()` registering into a pure catalogue via an import-only manifest, so adding a module never means editing the engine. Adopted as-is — it was derived from measuring actual duplication across the four in-scope modules (43% of their code), not designed speculatively, and there was no competing proposal to weigh against it.

### `Note` moves out of `network`

`Note` currently lives in the transport package, coupling every module's core domain type to transport and contradicting ADR 0001's pure-data/service split. **Resolved: move `Note` into `pkg/v3/social`** (the existing thin common-objects home — `Node`/`Contact`/`FollowGraph`, 110 LOC), rather than splitting it into a separate `content` package. A move, not a redesign; cheap now, before anything depends on its current location.

### Signing layer: `Signer`/`LocalSigner` now, `RemoteSigner` deferred

ADR 0003's full port (local key-holding plus remote delegation) is not built in full. `LocalSigner` ships with the friendship slice; `RemoteSigner`/NIP-46 delegation is deferred, consistent with [P2P layer scope](09-p2p-scope.md)'s existing deferral of cross-device signing (`DeviceLink`) as bigger than the LVP needs. Building remote delegation now would solve a problem already decided not to be in scope.

### `repository` grows narrowly, not wholesale

Confirmed: `repository` gains a small, purpose-built interface for friendship's request/relationship state and whatever minimal trust-sharing data it sends — not the live tree's 47-table schema, and not a generic edge table (already deferred in [What a tag is, globally](03-what-is-a-tag.md), superseding ADR 0017 for this horizon). The exact shape of that interface is implementation, correctly left undecided here.

### Consequence

This closes out the "no module ports until the substrate exists" gate from [Migration route](01-migration-route.md) with a concrete, checkable definition: network layer (exists), `social` including `Note` (moved), storage port (exists, grows narrowly per-slice), `LocalSigner` (new), Sealer (new, reusing `messaging.PublishEncrypted` rather than `pkg/friendship`'s hand-rolled version), event/subscription primitive and Notifier (new, per the module contract's subscriptions-as-data shape). WoT is the one substrate item not required until the second slice.
