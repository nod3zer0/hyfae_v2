# Spec: relays-as-trackers network backbone

Status: **agreed** (grilled to closure 2026-10-31; every open question
answered by the owner — see "Resolved decisions")
Created: 2026-10-31
Execution order: **01 → 08 → 02 → 03 → 05 → 04 → 07 (continuous) → 06
(deferred)** — 08 goes second because it is the instrument every later
ticket measures with, and 06's gate needs its tallies.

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

## Resolved decisions (from the grilling round, 2026-10-31)

Each was a real fork; the owner picked. Tickets carry the detail.

| # | Question | Decision |
|---|---|---|
| 1 | Referral carrier | **New coordination kind 21007 `Referral`** (21000–21006 are taken; 21007 verified free). Not a Have variant — a referral grants no bytes, only a verifiable hint, so it needs its own parser, dampening and conformance tests. Payload mirrors `NotHeldError.Suggest` (`directfetch.go:22,108`) so relay-plane and peer-plane referrals stay conceptually interchangeable. |
| 2 | Who may answer referrals, how fresh | **Trust-positive answerers only** (same seam as serving), **flat 7-day freshness floor** read from `node_relay_lists.updated_at`. Strangers receive no location hints. 24h-for-mobile refinement parked, not built. |
| 3 | Serving posture for strangers | **Strangers get referrals, never content bytes.** Follows + ledger-positive + WoT-above-floor get full service. Config escape hatch restores serve-everyone. |
| 4 | Direct-session geometry | **Fetch-only, requester-initiated**, sessions may linger idle-timed. Media unification (one session for events + blobs) and "friend lines" are consequence tickets, not this spec. |
| 5 | The `nop2p` default flip | **Deferred** (ticket 06): implement 01–05/07/08 first; flipping the desktop default before the replacement rungs exist in production is untestable in place. |
| 6 | Want-broadcast privacy | **Status quo, documented.** Wants stay visible to subscribed hub peers — this is a public social network today. Emission-scoping waits for the parked RetroShare-style circles (see parked note); no speculative wire fields meanwhile. |
| 7 | Amplification budgets | Fixed as named constants (ticket 07): ≤2 direct deliveries per fetch, ≤8 Have-answers per want per relay, ≤3 referrals per want (trust-positive only), ≤3 signaling offers per fetch, one answer per AnswerTTL. Sim proof: 25 personas, 2 shared hubs, 500+ turns, counters asserted post-run. |
| 8 | Cold start on the serving path | **Welcome allowance** for unknown-but-well-formed requesters (bounded items + bytes per pubkey per window), lifted by an incoming follow edge, ledger-positive, or WoT ≥ minTrust. The trust seam gains a **three-state verdict** — `trusted` / `unknown` / `distrusted` — because today `TrustOracle.Trust(pubkey) float64` (`netview.go:101`) collapses an absent node to 0.0, indistinguishable from a known griefer, while WoT itself keeps the distinction (`GetScore` returns `found`, `wot.go:618`; `GetOpinion` carries uncertainty `u`). |
| 9 | Where the serve decision lives | **New `pkg/v3/network/serve_policy.go`**: `ServePolicy` returning a `Decision{Verdict, Reason}`; composing follows ∪ ledger ∪ WoT ∪ allowance. The fulfiller makes one call; referral answering consults the same policy, so "what may I say to this pubkey" has exactly one author. |
| 10 | Observability | **New ticket 08**: one `CoordSnapshot` struct as the single source of truth, exported to slog, to hyfsim per turn (so ticket 07's counters and the human view cannot drift), read over FFI, and rendered under `Settings → Diagnostics → Network`. |
| 11 | Verbose diagnostics | **Attrs may ride — but only in a build that can't ship.** `hyfdebug` build tag compiles the passthrough plus a runtime `verboseLogging` switch (off at boot, always, including in dev builds); release builds contain no passthrough code at all. Hard walls in ticket 08 §Verbose. |
| 12 | Code shape | Adopted as a binding spec section (below). |
| 13 | Publishing the user's relay URLs | **Intended from the beginning; the silence was the bug** (owner, 2026-10-31, while ticket 01 was being built). A kind-10002 is public by construction — that is what makes a node findable — so no opt-in gate and no confirmation dialog was added. What the user should be able to see is *what is being advertised and how old it is*, which is ticket 08's Indexing panel, not a new prompt. |

## Code shape (binding; deviation needs a comment saying why)

This part of the tree will be edited a lot, so the shapes are fixed
ahead of the edits rather than discovered in review:

1. **One concern per file, one test file each.** New concerns land in
   their own files — `referral.go`, `budgets.go`, `serve_policy.go`,
   `relayrank.go`, `netstate.go` — not inside `fulfiller.go`'s existing
   kind switch or `engine.go`'s body.
2. **Seams are small interfaces declared inside `pkg/v3/network`.**
   House pattern, already stated at `netview.go:98-101`: "injected so the
   network layer never imports the WoT engine directly; the app adapts
   `wot.WoTEngine.GetScore` to this interface". Adapters live in one
   composition-root file, `cmd/hyfae_ffi/wire_coordination.go`, beside
   `wire_swarm.go` / `wire_webrtc.go`.
3. **Protocol constants exist once**, in `budgets.go`, exported, and
   tests reference the symbols — never literals. Any protocol change
   that moves an emission rate must move it there (ticket 07's ratchet).
4. **Tables over if-chains** for kind dispatch and role mapping.
5. **Decision paths return a reason**, not a bare bool
   (`Decision{Verdict, Reason}`), because ticket 08 renders that string.
6. **No speculative wire fields.** The parked circles idea changes
   nothing on the wire until it is unparked.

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

A fourth obligation falls out of decision 10: **counters are the
instrument, so they are produced once** (`netstate.go`) and consumed by
tests, the sim export, and the debug screen alike. A number a human can
see and a test can assert must not have two sources.

## Tickets

- `issues/01-publish-own-relay-list.md` — sign+publish own kind-10002 on
  relay-set change and on boot staleness. **First**: everything else
  assumes peers can find us.
- `issues/08-observability-snapshot-and-debug.md` — `CoordSnapshot`,
  slog + sim export, FFI read, `Settings → Diagnostics → Network`, and
  the `hyfdebug` verbose sink. **Second**: the instrument for the rest.
- `issues/02-referral-directory-answers.md` — kind 21007 referrals
  answering "who is X / where is X" from the `nodeRelays` index.
- `issues/03-relay-usefulness-ranking.md` — wire measured usefulness
  (contribution-ledger attribution, canary verdicts, 10002 coverage)
  into the Convergence follow weight and `DefaultPeerScore` seams.
- `issues/05-trust-gated-serving.md` — `ServePolicy`: three-state
  verdict, welcome allowance, referrals-not-bytes for strangers.
- `issues/04-webrtc-peer-dialer-events.md` — generalise pkg/rtc into a
  PeerDialer and wire DirectFetcher into production (ticket 16's
  dormant slot); works on wasm.
- `issues/07-amplification-budgets-and-sim-proof.md` — the standing test
  suite and sim-scale proof for doctrine point 3; runs alongside.
- `issues/06-default-nop2p-keep-overlay-tagged.md` — **deferred**:
  make `nop2p` the default build everywhere once 04 has shipped and 08's
  rung tallies exist.

## Parked future capability

`parked-yggdrasil-ephemeral-relays.md` — headless/desktop clients
spinning up temporary relays over yggdrasil when hubs congest (needs
the static dialable address only an overlay provides). Do not implement
in this spec; the overlay survives for this.

`parked-circles-emission-scoping.md` — RetroShare-style circles as the
mechanism that scopes *emission* (decision 6) and narrows the serving and
referral gates. Parked with the explicit instruction to add no
speculative wire fields for it in the meantime.

## Resolved questions

- **Referral TTL / freshness floor** (was open, ticket 02): flat 7 days
  from `node_relay_lists.updated_at`; below-trust answerers stay silent
  regardless.
- **minTrust default** (was open, ticket 05): serve if
  follows(requester) ∨ ledger-positive ∨ WoT ≥ minTrust; unknown gets
  the welcome allowance; distrusted gets nothing. `unknown` is no longer
  folded into "below floor".
- **Fallback metric gate** (still open, but by sequencing): the
  acceptable mirror/Blossom share of media fetches is a number ticket 06
  agrees once ticket 04 has run in staging and ticket 08 has the rung
  tallies. Not needed to start anything in this spec.
