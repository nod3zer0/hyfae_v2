# 01 — hyfsim relay fabric: real publisher path behind a config knob

Status: done

Blocked by: —

Compose each persona's production network stack (D3 of the spec) when the
run config says `net: relay`: N in-process `localrelay` hubs, per-persona
`Rendezvous`/`NetworkView`/`ConnectionManager` with the WSS dialer
registered, `FollowGraph`, `DeliveryQueue`, `Convergence`, and an
`EnginePublisher` as the engine's publisher — replacing FakeNetwork only
in that mode. Seed views with the persona's pinned localrelay URLs;
`DefaultBootstrapRelays` must never be consulted. Default `net: fake`
keeps today's behavior byte-for-byte: the suite's synchronous delivery
stays.

## Tests

- Scripted two-persona, two-relay run: alice pinned to relay A follows
  bob pinned to relay B; bob's scripted post reaches alice's feed
  through the sockets (poll with deadline, no FakeNetwork).
- The same shape proves non-delivery before the follow edge exists
  (rendezvous is doing the work, not a broadcast bus).
  Implemented as `TestRelayFabric_CrossRelayDelivery`
  (`pkg/hyfsim/relaynet_test.go`) — asserted at the store layer
  (`Notes().ListByAuthor`), not the feed, so it measures delivery.
- Whole existing hyfsim suite green on the default path. Verified
  2026-10-22.

## Done notes — two mechanisms the ticket body predated

- **The bootstrap fallback is pin-unconditional.** Every empty-plan
  fallback (`ConnectionManager` publish/query/Subscribe,
  `Convergence.targetRelaysFor`) *appends* `DefaultBootstrapRelays`
  alongside pins — pinning a localrelay limits the fallback to
  pinned+internet, never to pinned. Honoring "never consulted" therefore
  required swapping the package-level `network.DefaultBootstrapRelays`
  to nil for the relay world's lifetime (`neuterBootstrap`, restored in
  `World.Shutdown`) — safe because hyfsim is a standalone binary running
  one world at a time.
- **Outbox knowledge has a chicken-and-egg, and the harness resolves it
  by seeding the NIP-65 end-state.** The follow module never fetches
  relay lists; `OutboxRelays` is fed only by ingesting kind:10002 —
  which a follower cannot see until it is connected to the author's
  relay, which convergence does until it has outbox knowledge. So
  `seedFollows` calls `follower.seedOutbox(target)` (a direct
  `view.SetRelayList` + `convergence.Kick`) *before* the follow op, so
  the `OnFollowsChanged` pump replan plans onto the target's hub. That
  seeds the *fact* deterministically while leaving every mechanism the
  fact feeds — coverage selection, the authors-scoped REQ's relay plan,
  convergence's target set — real and under test. **Whether the 10002
  wire alone can replace this seed is ticket 03's question, not
  ticket 01's.**
- The sim pump mirrors the FFI pump's split (authors-scoped posts REQ +
  kinds-only control REQ, since=now−1min, shared bounded dedup,
  `DeliverEvent` on raw bytes) and its follow-replan, dropping only the
  app-only discovery REQ and SeenOn provenance recording. Consequence
  for ticket 02/03 measurements: non-post kinds (30007 attachments,
  community notes, wiki revisions) ride the kinds-only REQ, whose
  empty-plan fallback is the pinned home relay — so cross-relay
  attachment reach is a real measurement of a real gap-shaped hole,
  not an artifact of the sim.
