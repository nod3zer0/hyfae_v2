# 01: Module contract + composition root skeleton

**What to build:** The new engine's module system — the seam every other ticket in this effort registers against. A module implements one required method exposing its identity and constructor, plus optional capabilities (handling operations, subscribing to events, running background work, being provisioned/validated/cleaned up), detected via interface satisfaction rather than a growing list of hardcoded hooks in the engine. Operations are dispatched through typed request/response pairs rather than hand-unmarshaled JSON blobs. A module that wants to listen for events returns its subscriptions as data when constructed, rather than spawning its own goroutines or calling a free-standing registration function — the engine owns starting, restarting, and cleanly stopping them. Adding a module to the running system never requires editing the engine's own code, only registering the new module in one place at startup.

Prove the shape works with a trivial demo module: it handles one operation (echoes its input), exposes one subscription (fires on a timer or a fake event), and sends one notification through whatever notification primitive this ticket establishes. Delete the demo once later tickets have a real module exercising the same paths.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [x] A module can be added to the running engine without any change to engine-level code — only a registration entry.
- [x] An operation call is dispatched to the correct module and handler with a typed request/response, not a raw JSON blob threaded through by hand.
- [x] A module's declared subscription starts when the module starts and stops cleanly when the engine shuts down, without the module spawning its own goroutine.
- [x] Restarting a module (e.g. after an identity restore) does not produce duplicate subscriptions — this was a real bug in the old design and must not reappear.
- [x] A demo module round-trips: handles its operation, its subscription fires, and it emits one notification, all observable through the new dispatch path.

## Done

Implemented as `backend/pkg/v3/module` (contract, registry, memory notifier), `backend/pkg/v3/engine` (composition root), and `backend/pkg/v3/modules/{demo,standard}` (the proof-of-shape module and its manifest). Code-reviewed; ten findings surfaced (including a cross-module-resolution race confirmed failing 19/20 runs) and all ten fixed — see the engine's phased boot (construct → provision → validate → collect → run, each phase applied to every module before the next begins), the sync.Once/channel-based Shutdown that always completes Cleanup even if a caller's context expires, and `Subscription.Handle` taking `module.Context` directly. Full backend suite green (`go build ./...`, `go vet ./...`, `go test ./...`), plus 25x stress runs under `-race` on the two previously-flaky behaviors.
