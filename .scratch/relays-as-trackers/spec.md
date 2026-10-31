# Spec: relays-as-trackers network backbone

Status: proposed (drafted 2026-10-31)
Created: 2026-10-31
Blocked by: nothing — tickets can start in any order except where noted

## Decision

The network backbone is: **nostr relays as trackers and custodians for
events; Blossom servers as custodians for blobs; the want-list protocol
as the discovery fabric; trust-scoped clients as caches and indexers for
the people they trust; direct peer-to-peer (relay-signaled WebRTC) as an
accelerator on every rung.** The yggdrasil overlay is demoted from "the
p2p stack" to a build-tagged optional dialer, retained for a parked
future capability (ephemeral relays — see parked note). It is not
deleted.

This is the design the network was founded on, restated after the
yggdrasil detour, and it is already mostly in the tree:

| Design element | Status today (verified 2026-10-31) |
|---|---|
| Want-list discovery + fetch (21000/21003/21004/21005, NIP-HR) | Live in production, requester + fulfiller wired (`startBackfill`, engine.go:1855-1975), works on wasm |
| Clients as caches | `MultiSource` + `DispatchSink`; Fulfiller serves verbatim from merged store |
| Clients as relay-list indexers (who uses which relays) | `rendezvous` module ingests/persists NIP-65 kind-10002 (`nodeRelays`, `NetworkView.RelayLists`); consumes only — no referral answers, no own publish |
| Trust-scoped serving | Seam exists: `NewFulfiller(conn, store, self, trust TrustOracle, minTrust)`; production passes `nil, 0` (serve everyone) at engine.go:1894 |
| Media over direct p2p | WebRTC tier shipped (pkg/rtc, ADR 0038), relay-signaled kind 21006, browser↔desktop |
| Media custodian fallback | Ladder documented at media.go:69: cache → WebRTC → Bitswap → hinted mirror → Blossom; sha256-verified into the store |
| Direct event fetch | `DirectFetcher` implemented+tested (ADR 0017, backfill.go:567-660 direct-first) but never wired; no PeerDialer impl outside tests |
| NIP-65 consume | done (`relayList.fetch` op with `FallbackToBootstrap`); publish side missing |

## Rationale (research basis)

Full references: `.scratch/wasm-yggdrasil/research.md` (ygg-in-wasm
verdict) and the tracker-over-nostr research session (2026-10-31, in
memory; to be folded into `.scratch/` when the main checkout is free).

- Measured NAT reality (ProbeLab May 2026, 4.4M traversals): ~91% of
  peers NATed; hole-punch success 70% (±7.1), symmetric NAT 39.7%; ~36%
  of NATed peers never secure a relay reservation. Direct p2p therefore
  cannot be the backbone for a mobile-majority network — it is an
  accelerator; relays/Blossom are the custodians.
- BitTorrent needed tracker+DHT+PEX+UPnP+uTP+BEP55; IPFS needs
  DHT/IPNI/AutoNAT/CircuitRelay/DCUtR+QUIC. Our relay component replaces
  all of those for discovery, signaling, and capped fallback transport.
- Bitswap proves the want-list discipline: HAVE/DONT_HAVE liveness,
  session coalescing, anti-free-ride ledgers — all of which our protocol
  already mirrors (jitter+marker caps, AnswerTTL, contribution ledger).
- Convergent prior art: Trystero ships nostr-as-signaling + WebRTC; our
  pkg/rtc is the native twin.
- Structural argument: events have relays as always-on custodians, blobs
  have Blossom as always-on custodians, discovery has want-lists, p2p is
  swappable acceleration. No role requires a mesh.

## Testing doctrine (applies to every ticket)

Three classes of proof, per the explicit project requirement:

1. **Messages travel correctly**: end-to-end wire tests in
   pkg/v3/network (`e2e_test.go` style: real components, fake conn
   fabric) asserting want → Have → fetch → verbatim-delivery sequences
   byte-for-byte, including the relay-scoping invariant (answers only to
   relays the want was seen on).
2. **Clients answer correctly**: protocol-conformance tests for the
   fulfiller paths — held content answered, unheld authors answered with
   referral hints (ticket 02), answers signed, served events verified
   content-hash-true on the requester side (`DirectFetcher`'s contract
   generalised).
3. **It cannot overwhelm the network**: amplification budgets asserted
   by counting fakes (the `countingFeedConn` pattern from
   pump_restand_test.go): one want of N peers yields ≤ K answers; a
   re-asked gap is answered once per AnswerTTL; referrals carry TTL and
   never re-gossip; want broadcast fan-out is bounded per relay. Plus
   one sim-scale proof run (hyfsim world) per milestone, echoing the
   relay-scale run discipline, with message-count telemetry asserted,
   not eyeballed.

## Tickets

- `issues/01-publish-own-relay-list.md` — sign+publish own kind-10002 on
  relay-set change and on boot staleness.
- `issues/02-referral-directory-answers.md` — fulfiller hook answering
  "who is X / where is X" with signed-location referrals when it cannot
  serve the content itself.
- `issues/03-relay-usefulness-ranking.md` — wire measured usefulness
  (contribution-ledger attribution, canary verdicts, 10002 coverage)
  into the Convergence follow weight and `DefaultPeerScore` seams.
- `issues/04-webrtc-peer-dialer-events.md` — generalise pkg/rtc into a
  PeerDialer and wire DirectFetcher into production (ticket 16's
  dormant slot); works on wasm.
- `issues/05-trust-gated-serving.md` — engage the fulfiller's TrustOracle
  seam with wot.GetScore + contribution-ledger anchor.
- `issues/06-default-nop2p-retire-overlay-default.md` — make `nop2p` the
  default build everywhere; desktop/browser share one network stack;
  overlay stays behind the tag.
- `issues/07-amplification-budgets-and-sim-proof.md` — the standing test
  suite and sim-scale proof for doctrine point 3.

## Parked future capability

`parked-yggdrasil-ephemeral-relays.md` — headless/desktop clients
spinning up temporary relays over yggdrasil when hubs congest (needs
the static dialable address only an overlay provides). Do not implement
in this spec; the overlay survives for this.

## Open questions

- Referral TTL / freshness floor: how stale a 10002 referral may be
  before a fulfiller stays silent instead of hinting (ticket 02).
- minTrust default for serving (ticket 05): follows-only, or
  follows+positive-ledger?
- Fallback metric gate for ticket 06's full default flip: acceptable
  Blossom/relay-mule share of media fetches, measured after ticket 04.
