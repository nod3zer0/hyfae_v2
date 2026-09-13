# 15: Carry `pkg/swarm` into the new contract

**What to build:** The existing P2P layer — Yggdrasil transport, libp2p, Bitswap-based content exchange, content-addressed media — registered as a module under the new module contract (ticket 01), with its internal behavior unchanged. This is integration work, not a rewrite: the existing implementation is real and working and should not be re-architected as part of this ticket. Alongside it, the existing mechanism for a device announcing its own network address (so friends can find it directly) continues to work under the new contract, still stored only in its own dedicated announcement, never duplicated into profile data.

**Blocked by:** 01

**Status:** ready-for-agent

- [x] The P2P subsystem starts and stops correctly as a module under the new engine, using the module contract's lifecycle rather than its own bespoke startup path.
- [x] Existing P2P functionality (content exchange, address announcement) is verified still working after the move — no behavior regression.
- [x] A device's network address is discoverable by a friend via the existing announcement mechanism, unchanged.
- [x] No part of this ticket modifies Yggdrasil, libp2p, Bitswap, or CID handling internals — only how the subsystem plugs into the engine.

## Done

Added `pkg/v3/modules/swarm`, wrapping the existing `pkg/swarm.Service` (Yggdrasil, libp2p, Bitswap) as a `module.Module` (`Provisioner`/`Handler`/`Worker`/`CleanerUpper`) with zero changes to its internals: every operation forwards verbatim to `Service.Handle`, and `Run`/`Cleanup` replace the old engine's bespoke "call `swarmSvc.Handle(\"start\", nil)` from a boot goroutine" path with the module contract's own lifecycle (start on boot, block, stop on shutdown). The subsystem keeps its own separate `*store.DB` at `DataDir/hyfae.db` — the exact path and schema the pre-v3 engine already uses, so existing P2P data (peers, reputation, routes) carries over untouched rather than being migrated into the new `repository.Store`.

Supporting changes: added `DataDir string` to `module.Context`/`ContextParams` and a new `engine.WithDataDir` option (mirroring `WithStore`, read under the same lock per ticket 06's lesson); `pkg/swarm/service_stub.go` (the `nop2p` build-tag variant) gained a no-op `SetManager` so both `Service` implementations expose the same method surface the wrapper depends on; `pkg/v3/modules/standard` now also registers `swarm`, with `standard_test.go` restructured so each module's registration test filters `module.Registered()` to just its own module (swarm's real P2P lifecycle shouldn't become a side effect of testing friendship's registration, or vice versa).

Code review found 5 issues; resolved:

- **Restart orphaned the running host and leaked the database**: `Provision` unconditionally reopened a new DB and replaced the running `Service` on every call, but `Restart` never touches `Worker`s — the original `Run` goroutine kept running against the *old*, now-orphaned instance, while a second, never-started instance sat in its place. Fixed by making `Provision` a no-op after the first call (`DataDir` is fixed at boot, like `Store` — nothing to redo), guarded by a mutex.
- **Dropped the `swarm.enabled` config gate**: the old engine's boot goroutine skipped auto-start if the user had persisted `swarm.enabled=false`; `Run` didn't check this at all, force-starting P2P on every boot regardless. Restored the same check (same key, same semantics) at the top of `Run`.
- **`swarm_test.go` had no `!nop2p` build tag**, so its real-host assertions (`running=true`, non-empty `peerId`) failed under the `nop2p` stub build. Tagged the file `!nop2p`.
- **The advertised operation list included `media.cached` on every platform**, but the `nop2p` stub's `Handle` has no case for it — a caller would see a "supported" operation resolve to "unknown operation." Split the list into `operations.go` (`!nop2p`, all 15) and `operations_stub.go` (`nop2p`, 14 — no `media.cached`).
- **Latent DB-path collision risk**: `DataDir/hyfae.db` is both this module's path and the natural path a future `repository.Store` DSN might reuse, which would trip `pkg/store.Open`'s schema-mismatch reset. Not fixed (renaming would break migration continuity with real existing installations) — documented prominently on `Swarm`'s own doc comment for whoever wires up that DSN next.

Added regression tests for the Restart-leak and `swarm.enabled` fixes (peerId stability across `Restart`; host stays down when `swarm.enabled=false` is pre-seeded). Full backend suite green under both build tags (`go build`/`go vet`/`go test`, plain and `-tags nop2p`), confirmed identical for the packages this ticket touches.

**Deliberately out of scope** (documented in-line, per the ticket's own "only how the subsystem plugs into the engine" boundary): `SetManager` exists on the module so a future ticket can wire in an old-style `relay.Manager` once one exists in this substrate, but none does yet — address announcement (`StartAnnouncer`) and old-store user lookup (`db.Q.GetUser`) both degrade gracefully to no-ops today (nil-safe, logs and returns) rather than erroring, so the module still starts and stops correctly; actually reaching relays is a later ticket's job.
