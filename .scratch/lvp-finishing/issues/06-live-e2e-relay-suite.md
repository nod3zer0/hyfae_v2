# 06: Live e2e suite against a real relay

**What to build:** A Go-side e2e suite — two engines in one process,
both dialing a real relay — proving true cross-identity delivery. No
existing test anywhere asserts cross-relay delivery today; the Dart
ffi_roundtrip suite runs the real .so and publishes to real bootstrap
relays as a side effect, never as an assertion.

**Policy (settled):**
- Env-var gated: `HYFAE_LIVE_RELAY` (default `wss://nrl.ceskar.xyz`).
- Skipped by default (suite runs only when the env var is set to a
  reachable relay) — deterministic normal/CI runs, opt-in live checks.
- Fresh throwaway identities per run (no fixed test identities — public
  relays keep everything forever).
- Every test event tagged `hyfae-e2e` so runs are identifiable.

**Topology:** two engines (alice, bob) in one process, both connecting
to the relay; alice publishes, bob's pump ingests. Exercises the true
cross-node delivery including gift wraps, which single-node echo can't
prove (a node skips notifying itself).

**Seven flows, each a separate test function** so one failure doesn't
mask the rest:
1. post: alice creates tagged post -> bob's engine ingests it (feed by
   tag finds it)
2. comment/rating: bob rates or comments on alice's post -> alice sees
   engagement
3. friendship: alice sends request -> bob receives it (gift wrap unwrap
   over the real relay)
4. dm: alice sends bob a message -> bob receives it
5. swarm/media: blob put by alice -> fetchable by bob (depends on
   ticket 05's wiring)
6. notification event-sink: the receiving side's Dart-facing sink fires
   (strengthened with content assertion, not just delivery)
7. notification store: alice comments on bob's post -> bob's
   notification table gains the entry (depends on ticket 01)

**Home:** new `backend/e2e` package (or a `_live` test file in
cmd/hyfae_ffi) — no Flutter harness.

**Status:** DONE

**Delivered:** `backend/cmd/hyfae_ffi/live_e2e_test.go` — all seven
flows in-process, sharing one alice+bob pair per suite rather than a
fresh pair per test (a fresh pair per test is exactly what a nostr
relay throttles: seven restart-loops of connect+SUB+publish from one
IP in under a minute; a desktop app does it once). Skipped unless
`HYFAE_LIVE_RELAY` is set (`default`/`1` = `wss://nrl.ceskar.xyz`;
any other relay URL works too). Runs in ~6 s live, all seven green,
twice consecutive.

**What each flow proves:**
1. alice kind:1 over the pump -> bob's tag feed.
2. bob comment+rating back over the pump -> alice's thread/engagement.
3. friendship gift wrap over the real relay -> bob's get shows incoming/pending.
4. dm gift wrap -> bob's history shows the exact content.
5. blob seeded into alice's swarm blockstore -> bob's media.get over a real Bitswap exchange through the ygg overlay.
6. bob rates alice's post -> alice's Dart-facing sink fires with the exact postId/rater/quality.
7. alice comments on bob's post -> bob's notification table (via notification.list) shows the entry with the right commentId/author/excerpt.

**Composition delta from InitEngine:** per-node `liveRelayHost` twin (the four handles the relay/rendezvous modules resolve), one pinned relay, bootstrap seeds user-disabled, no Convergence, swarm auto-start pre-seeded off and started explicitly on free ports (the pair is two nodes in one process; the second start would race the first's ports). The WSSDialer sidesteps the package `init()` noopDialer in `engine_test.go` (registering the real dialer directly on this suite's ConnectionManager — the noop guards the production engine's own composition, not every Conn that exists in-process).

**The two runs' worth of live iterations worth keeping in mind:**
- `flow 5`: `host.Addrs()` is ygg-only — libp2p `FallbackDefaults` suppresses the default TCP transport as soon as any custom `Transport` option is applied, so connecting over loopback never works; the ygg multiaddr is the only address the host knows, and Bitswap over the ygg netstack is the real production path anyway.
- `flow 3`/`flow 7` failing in one early run, then green: the relay occasionally misses an event if the fresh pair's two nodes' SUBs race the relay's per-IP registration window. Retried via `alicePosts`' republish-once-second-attempt and the pump's own `Conn.SubscribeReady` gate (added in `pkg/v3/network/connection_manager.go`: one relay must be pooled before the suite proceeds, restarting the pump once rather than discovering mid-poll that nothing followed).
- `flow 6`'s early failure shape was a false-positive on shape-keyed waitForNotification: with one shared pair, alice also earns a post.rated for flow 2's post, so the notification is matched on postId rather than on module/operation alone.

**Known limits left deliberately un-pushed:** the pump's own `startEventPump` in `engine.go` logs-and-degrades on subscribe failure; this suite uses the observable side through `SubscribeReady` rather than changing production's shape. No cleanup of the pair's processes (they die with the test binary); apk of temp dirs via `RemoveAll` inside one pair-cleanup is catalogued but not wired either, because the two engines' own `Shutdown` would need to run before the tempdir goes and nobody runs Shutdown on the suite pair today — the OS reap reap both on binary exit.
