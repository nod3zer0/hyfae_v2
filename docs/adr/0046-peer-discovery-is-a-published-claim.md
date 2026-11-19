# Peer discovery is a published claim, not a probe

Date: 2026-11-01
Status: retired by ADR 0051 (2026-11-07). This document records the historical
kind-11003 direct-event discovery design, not live behavior. Kind 11003 and
kind 21008 are retired and their numbers are reserved against silent reuse.
Number: 0046 — filed as 0041, renumbered 2026-11-04 when a code-quality
    review found the key-custody line had already claimed 0041 four days
    earlier. Earlier text citing "ADR 0041" about peer discovery/capability
    announcement means this document; 0041 is compromise-attestation now.

## Context

The direct-fetch tier (ADR 0017 as revisited by the relays-as-trackers
work) asks a peer for events over a WebRTC session opened by exchanging
kind 21008 signaling through relays both sides already read. That gives
the fetcher a question it had no way to answer: *is she listening
anywhere I publish?* Nothing on the wire says a pubkey runs hyfae.

Three candidate answers existed before this decision, and each was worse
than a published claim.

**Dial and find out.** A 21008 offer is `p`-tagged to exactly one
recipient (ADR 0023), so a node cannot overhear another pair's peer
plane: silence on that kind means either "not hyfae" or "not
interested in you", and the two are indistinguishable from the outside.
A wrong guess is not free — it costs one of `DirectFetcher.MaxHops` and
up to `Config.FetchCap` of waiting, per fetch, for information that does
not change between fetches. Probing turns a rare-peer network into one
where every fetch pays a stranger's timeout.

**Ask the network at large.** A rendezvous service, a DHT, a tracker
protocol: all answer the question and all add an operator or a lookup
protocol this tree does not have. The relay set it already reads *is*
the directory — that is relays-as-trackers' premise — so a discovery
mechanism beside it would be a second index of the same fact.

**Derive it from the social graph.** The follow graph says who to
prefer, and `budgets.go` already spends it that way
(`PeerTierServed` > `PeerTierFollows` > stranger, with
`UsefulnessCredit` reordering inside a tier and never across one). It
cannot say who is capable: a followed author on stock NIP-01 software is
not diallable, and a stranger two hops away running hyfae is the whole
reason the tier exists. Filtering eligibility on social proximity would
discard the minority the mechanism was built to reach.

## Decision

**Kind 11003 (`network.KindPeerCapability`) is the one way a pubkey says
it participates.** Content is `{"v":1,"listen":[…]}`: a shape version
and the relays the author reads 21008 on. It is replaceable (ADR 0023),
so discovery is a read of one stored row per author rather than a probe
of every peer — the peer set is unknown and potentially the whole nostr
network, and a discovery cost that grows with it is one that gets turned
off.

The claim is minimal by policy. What a peer holds, how much it serves,
whether it can be trusted: the requester *measures* those (PeerRanker,
ticket 03) and the responder *decides* them (the serve policy, ticket
05). An announcement that asserted them would be a reputation system
smuggled into a discovery packet, and the first thing a Sybil attacker
would forge.

Four properties follow, each with a file that enforces it:

- **`From` is the signer, never the payload.** `parseEvent` stamps it,
  as for every coordination kind. Nobody can announce on another key's
  behalf, which is what makes accepting this kind from a stranger safe
  at all (`peer_capability.go`).
- **`listen` is capped at `BudgetCapabilityRelays` (3) in both
  directions**, by one function (`NormalizeListen`) that the publisher
  and the parser share. These are relays a dialler may connect to;
  beyond three the list stops being information and becomes a routing
  instruction written by someone else (`budgets.go`).
- **What is announced is what the node would actually dial.** The
  listen set is `ConnectionManager.StandRelays` for the peer leg's own
  filter — the planner's answer including its day-zero fallback — so an
  announcement cannot name a relay this node does not read, and cannot
  name one it has no address for (`subscription_plan.go`).
- **Ingest is ungated, and that is deliberate.** `Subscriber` stores
  the claim without a trust check, unlike congestion and migration. It
  is the one fact in that switch only the author can attest, and gating
  discovery on already-trusting someone removes exactly the peers the
  kind exists to find. Who we *answer* is ticket 05's gate, on the other
  leg, and this path never reaches it (`netview.go`, `subscriber.go`).

**Discovery rides the subscription that already exists.** 11003 joins
`CoordinationKinds()`, which the ingestion pump subscribes kinds-only
with no authors and no graph scope; that filter plans nothing, so
`Subscribe` falls back to pins plus `DefaultBootstrapRelays`. Joining
the list therefore reaches bootstrap relays over a connection already
open, at the cost of one integer in a REQ — no new dial, and no new
amplification line beyond the one published event per author.

## Consequences

- **This is a public disclosure, and saying so is part of the
  decision.** A node running the peer plane publishes, to relays anyone
  may read, that *this pubkey runs hyfae and will accept direct
  fetches*. That is linkable: it groups the author's key with a client,
  a willingness to serve, and the relays in its plan. The mitigation is
  a switch of its own (`config.mediaWebrtc.peerPlane`, default on,
  beside the existing `mediaWebrtc` sub-flag), and the ADR is written
  before it lands: publishing this kind without the switch to
  withdraw it is not shippable, so the two arrive in the same ticket —
  the announcement's first publisher is wired only where the peer plane
  is stood, and a node that does not stand the plane publishes nothing.
- **A peer that stops republishing becomes undiallable after a week**
  (the same seven days that govern published knowledge of where someone
  is — the route-precedence rules make a list older than seven days an
  emergency fallback only). Hence a reconcile cadence rather than a
  boot-time publish, and hence the reuse: one number meaning "a week of
  someone moving without telling us", not two that will drift.
- **The claim can be false and the network survives.** A peer that
  announces and does not answer costs one dial and one fetch cap; the
  ranker records the non-answer, so the second fetch goes elsewhere. The
  serve gate is untouched — announcing is not permission to be served
  *from* us.
- **The order of future filters is recorded here, not invented later.**
  With few hyfae users, every announcement is accepted and dialled:
  supporting any request is what makes a small population useful, and
  the abuse that would justify filtering does not yet exist. Then
  misbehaviour gets filtered by what was measured (non-answers,
  over-budget asks — the ticket 05 ledger), and only under load does
  preference narrow to the follow graph and the WoT. That is the shape
  `budgets.go` already encodes as *ranking*, and it is why eligibility
  stays open while order does not: a filter applied at the address book
  cannot be relaxed when the load drops, and a ranking can.
- **The UI will differentiate a hyfae author from a stock one** off this
  claim (ticket 04d's UI seam). That makes the announcement a social
  signal, which is an argument for keeping its contents boring: a
  marker that says "runs hyfae" carries no promise about quality of
  service, and the wording is where that stays true.
- **Silence is a valid announcement; absence is not.** An empty
  `listen` set says "reach me where you already reach me", and on this
  transport the pubkey *is* the rendezvous, so it is diallable. A peer
  that never published is not known — and no code may infer the
  difference between the two from peer-plane silence, for the reason
  given in the Context.
- **Revocation is by expiry.** Turning the peer plane off stops
  republishing; the last edition ages out at the freshness floor rather
  than being retracted. The cost of that gap is one wasted dial per
  peer who still has us listed, which is cheaper than a tomb kind for a
  fact that self-heals in a week.
