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

## Design

1. A directory want is an ordinary 21000 want whose filter names
   authors (already supported — Gap.Authors). New behaviour is on the
   responder side only.
2. New fulfiller hook (same shape as `SetNameSearcher`/`SetDTagSearcher`
   — engine.go:1898-1931 shows the wiring pattern), e.g.
   `SetRelayReferrer`: when the fulfiller cannot answer an author-shaped
   want with ids, it consults its `nodeRelays` table (and freshest
   SeenOn of held items) and answers with a referral note: {author
   pubkey, relay URLs, source (signed-10002 timestamp or seen-on),
   referral TTL}. Untrusted-but-verifiable by construction: the referral
   carries the 10002's timestamp; a lying peer can only waste one query
   round, never poison content (BitTorrent/PEX's lesson, minus PEX's
   unauthenticated-data).
3. Requester side (Backfill): on referral, merge hinted relays into the
   want's RelayHints for the follow-up fetch — the existing
   Filter.RelayHints/SeenOn machinery (backfill.go Gap.toFilter) already
   carries hints to the query planner.
4. Freshness floor: stay silent instead of hinting when our newest
   knowledge of X is older than a configurable TTL floor (open question
   in spec).

## Where

- `pkg/v3/network/fulfiller.go` — hook + referral emission; reuse the
  delta-suppression/AnswerTTL memory so repeats suppress (doctrine 3).
- `pkg/v3/modules/rendezvous/rendezvous.go` — read side of nodeRelays
  already exists for `coverage.get`; expose the freshest-per-author row.
- `pkg/v3/network/backfill.go` — referral intake into RelayHints.

## Acceptance

- A want for an author the answerer never served returns a referral
  naming the relays of that author's latest known kind-10002, TTL-tagged.
- The requester then fetches those relays without new round trips
  through bootstrap.
- A referral older than TTL is never emitted; duplicate wants inside
  AnswerTTL are answered once.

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
