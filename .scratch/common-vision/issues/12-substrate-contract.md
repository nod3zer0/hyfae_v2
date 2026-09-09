# The substrate contract: what "common ground" must provide

Type: grilling
Status: open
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

Decide:

- The definitive list of substrate primitives, and the minimum each must do before the friendship slice starts.
- The **module contract** itself: what a module implements, what it is handed, and how lifecycle and subscription registration are expressed so that adding a module never means editing the engine.
- Where `Note` belongs — it is currently in `network`, which couples every module's core domain type to the transport package.
- Whether the signing layer follows ADR 0003's port shape, and whether `RemoteSigner`/NIP-46 is in or out for the least-viable product.
- How much `repository` must grow to support the friendship slice specifically — not all four modules at once.

Outcome defines the substrate section of `VISION.md` and rewrites ADR 0003.
