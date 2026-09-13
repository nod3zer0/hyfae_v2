# Module contract: registration, lifecycle, and dispatch

A module implements one required method, `HyfaeModule() ModuleInfo{ID, New}`, plus optional capability interfaces (`Provisioner`, `Validator`, `Handler`, `Subscriber`, `Worker`, `CleanerUpper`) satisfied via compile-time interface guards. Operations are generic (`Op[Req, Resp]`) rather than hand-unmarshaled JSON blobs. Subscriptions are returned as data rather than registered by side effect, so the host owns idempotency, recovery, and restart and no module ever calls `go` itself. `init()` registers into a pure catalogue via an import-only manifest, so adding a module never means editing the engine.

Derived from measuring actual duplication across the four in-scope live modules: 43% of their executable code (1,497 of 3,454 lines) is substrate plumbing — typed dispatch, storage-parameter construction, hand-rolled tag scanning, and a repeated seven-step publish ritual, not domain logic. This is the module contract's evidence base, not a speculative design.

Two live bugs the old design produced, both eliminated by this contract rather than patched individually: `wiki.RegisterSync` adding duplicate subscriptions on every identity restore, and `rendezvous` being unroutable immediately after `New()` returns — both artifacts of side-effecting registration.
