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

**Status:** unstarted (blocked in practice by tickets 01 and 05 for
flows 5-7; flows 1-4 can be written as soon as they land order-wise)
