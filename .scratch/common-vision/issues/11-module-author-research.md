# What a module author needs

Type: research
Status: resolved

## Question

Before the substrate contract is fixed, find out what actually has to be abstracted so that writing a new module is easy. Requested explicitly during the migration-route decision: *"this part may need more research before implementation to find what needs to be abstracted so devs have easy developing modules."*

Two halves.

**Half 1 — what the existing modules actually do.** The live modules are the best available evidence, because whatever they repeat by hand is precisely what the substrate is missing. Audit friendship, twitter, comment and wiki for duplicated work: Nostr event construction and signing, tag handling, relay selection and publishing, subscription setup, `sql.Null*` marshalling, JSON request/response shaping, error mapping, UI event emission. Quantify the repetition — how many times each pattern is hand-rolled, and how much of each module's LOC is boilerplate rather than domain logic.

**Half 2 — prior art on plugin/module contracts.** How do comparable systems make module authorship cheap? Worth examining: Go's `http.Handler` + middleware, `database/sql` driver registration, Caddy's module/registry system, Terraform providers, and how other Nostr clients structure feature separation (if at all). For each: what the contract demands of an author, what the host provides, how lifecycle and background work are expressed, and how registration avoids editing a central file.

**Deliverable**: a concrete list of the primitives a module author should be handed, ranked by how much duplication each removes, plus a recommended shape for the contract — specifically how lifecycle and subscription registration should be expressed, given the current design leaks them as a type-asserted `SetManager` and a free `RegisterSync` function hardcoded in `engine.go`.

Findings go to `.scratch/common-vision/research/11-module-author-needs.md`.

## Answer

Full findings: [11-module-author-needs.md](../research/11-module-author-needs.md) (1,290 lines).

**Headline: 43% of executable lines in the four in-scope modules — 1,497 of 3,454 — are substrate plumbing, not domain logic.** The smallest module is the densest in boilerplate: comment 48%, twitter 46%, wiki 42%, friendship 35%. And 52% of the 42 operations are pure read-then-project. This quantifies the "no common ground" diagnosis: the modules are mostly repeated ritual.

**Primitives to provide, ranked by LOC they remove:**

1. **Typed operation dispatch** — 624 LOC (18% of all module code). 38 anonymous `var req struct` decls, 38 unmarshals, 77 `map[string]interface{}` literals, 4 hand-written switches.
2. **Domain-typed storage port** — 331 LOC. All four modules import `dbgen` directly; 318 lines are `dbgen.*Params` construction. Wiki writes to fields literally named `Column2`/`Column3`.
3. **Event codec + tag accessors** — 224 LOC. 14 hand-rolled tag scans; go-nostr's own `Tags.GetFirst`/`GetAll`/`Find` are used **zero** times.
4. **Publish pipeline** (signer + publisher + audience) — 154 LOC, plus 60 more. An identical 7-step ritual at 10 sites. Providing this also removes the `managerAware` type-assertion leak.
5. Projection helpers. 6. Error taxonomy (142 `fmt.Errorf`, zero typed errors). 7. Bound emitter (touched in 20 files). 8. Logger + context (110 LOC). 9. Relay selection — **all 14 publish sites call `PublishToAll`; nothing selects relays anywhere.**

**Recommended contract shape** — a Caddy-style skeleton:

- One required method: `HyfaeModule() ModuleInfo{ID, New}`.
- Optional capability interfaces — `Provisioner`, `Validator`, `Handler`, `Subscriber`, `Worker`, `CleanerUpper` — with compile-time interface guards and boot-time reporting of what each module implements.
- A typed `Context` embedding `context.Context`; no `any` anywhere except `ctx.Module(id)`.
- Generic `module.Op[Req, Resp]` for operations, replacing the JSON-blob dispatch.
- **Subscriptions returned as data**, not registered by side effect — the host then owns idempotency, recovery and restart. Plus a supervised `Worker` so no module ever calls `go` itself.
- `init()` registers into a *pure catalogue*, with an import-only manifest file — so adding a module never means editing the engine.

**Two live bugs surfaced incidentally** (implementation defects, not decisions): `wiki.RegisterSync` adds four duplicate subscriptions on every identity restore, and `rendezvous` is unroutable after `New()` returns. Both are artifacts of the side-effecting registration this contract replaces.
