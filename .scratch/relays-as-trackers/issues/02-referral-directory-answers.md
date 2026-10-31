# 02: Referral directory answers ("does anyone know where X is?")

Status: open
Blocked by: ticket 01 (referrals are only credible once everyone
publishes own lists; the hook can be built behind the same wiring)

## Problem

The want-list answers only from holdings: a peer that doesn't hold
author X's content stays silent (fulfiller.go discovery phase, ids
only), so no *location* information flows on a miss. Meanwhile every
node persists exactly that location knowledge — the `nodeRelays` table
of peers' NIP-65 lists, plus SeenOn provenance on held events. Turning
misses into referrals makes the want-list a gossip directory: "hey, does
anyone know where user X is these days?" is answered by the trusted
neighborhood in one relay round, the founding design idea.

## Design (agreed 2026-10-31 — decisions 1, 2, 7 of the spec)

1. A directory want is an ordinary 21000 want whose filter names
   authors (already supported — Gap.Authors). New behaviour is on the
   responder side only.
2. **Carrier: a new coordination kind `21007 Referral`** — not a Have
   variant. 21000-21006 are taken (21006 is the WebRTC signaling kind);
   21007 verified free in `pkg/v3/network/events.go`. Rationale: a
   referral grants no bytes and must not overload "I hold" with "I don't
   hold" — the ambiguity Bitswap had to split back into HAVE/DONT_HAVE —
   and it needs its own dampening budget and conformance parser.
   Payload mirrors `NotHeldError.Suggest` (`directfetch.go:22,108`) so
   relay-plane and peer-plane referrals stay interchangeable:
   `{author, relays[], seen_at (the 10002's updated_at), ttl}`.
3. New fulfiller hook (same shape as `SetNameSearcher`/`SetDTagSearcher`
   — engine.go:1898-1931 shows the wiring pattern), e.g.
   `SetRelayReferrer`: when the fulfiller cannot answer an author-shaped
   want with ids, it consults its `nodeRelays` table (and freshest
   SeenOn of held items) and emits the 21007. Untrusted-but-verifiable
   by construction: the referral carries the 10002's timestamp; a lying
   peer can only waste one query round, never poison content
   (BitTorrent/PEX's lesson, minus PEX's unauthenticated-data).
4. **Who may answer: trust-positive answerers only, and no more than 3
   per want.** The responder consults ticket 05's `ServePolicy` before
   referring (decision 9: one policy decides "what may I say to this
   pubkey"), and the requester accepts ≤`BudgetReferralsPerWant` hints.
   An unauthenticated stranger must not be able to steer our queries at
   all — that is PEX's poison vector with a signature on it.
   Degradation is graceful: no referral from strangers simply falls back
   to today's behaviour (our own `relayList.fetch` +
   `FallbackToBootstrap`).
5. **Freshness floor: 7 days, flat**, measured against
   `node_relay_lists.updated_at` (the column exists; the versions table
   can give churn later if a per-author shorter TTL is ever wanted).
   Older knowledge → silence, not a hint.
6. Requester side (Backfill): on referral, merge hinted relays into the
   want's RelayHints for the follow-up fetch — the existing
   Filter.RelayHints/SeenOn machinery (backfill.go Gap.toFilter) already
   carries hints to the query planner.
7. **Loop guard**: an author already asked-about in this request's chain
   is never re-asked, and the chain is capped by the existing `MaxHops`
   (3). Referrals are answers, never forwards — there is no code path
   that re-gossips a received 21007, and a test asserts none appears.
8. Referrals reuse the discovery-phase `AnswerTTL` (no new timer): a
   re-asked gap inside the window is answered once.

## Where

- `pkg/v3/network/referral.go` (**new file** — Code shape rule 1: the
  kind constant, builder, parser and dampening live here, not in
  `fulfiller.go`'s switch) with `referral.go`'s own test file.
- `pkg/v3/network/events.go` — the `KindReferral = 21007` registration.
- `pkg/v3/network/budgets.go` — `BudgetReferralsPerWant = 3`,
  `ReferralFreshnessFloor = 7 * 24h`.
- `pkg/v3/network/fulfiller.go` — the hook + emission call only; reuse
  the delta-suppression/AnswerTTL memory so repeats suppress (doctrine 3).
- `pkg/v3/modules/rendezvous/rendezvous.go` — read side of nodeRelays
  already exists for `coverage.get`; expose the freshest-per-author row
  (with `updated_at`, since the floor is measured against it).
- `pkg/v3/network/backfill.go` — referral intake into RelayHints, with
  the loop guard's asked-set.
- `pkg/v3/network/netstate.go` — referrals emitted/accepted/ignored-stale
  counters (ticket 08).

## Acceptance

- A want for an author the answerer never served returns a signed 21007
  naming the relays of that author's latest known kind-10002, with
  `seen_at` and TTL.
- The requester then fetches those relays without new round trips
  through bootstrap.
- A referral older than 7 days is never emitted; a referral from a
  below-trust peer is never emitted **and never trusted on intake**
  (both directions gated); duplicate wants inside AnswerTTL are answered
  once; more than 3 hints for one want are not consumed.

## Tests

- Wire test (doctrine 1): two fake-fabric neighborhoods on disjoint
  relays plus one bridge peer holding X's 10002 — assert the want gets a
  referral, then the requester queries exactly the hinted relays.
- Conformance (doctrine 2): referral note is signed, carries source
  proof fields, and parsing a forged referral can only affect query
  targeting (assert content verification still gates ingestion).
- Amplification (doctrine 3): K simultaneous wants for the same unknown
  author from K requesters → answer count bounded by the existing
  jitter/marker discipline; no referral is ever re-gossiped (assert no
  second-hop emission exists — referrals are answers, not forwards).
