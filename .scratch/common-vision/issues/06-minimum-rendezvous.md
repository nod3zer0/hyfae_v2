# Minimum rendezvous: relay convergence and gossip

Type: grilling
Status: resolved
Blocked by: 03

## Question

What is the minimum rendezvous layer for the least-viable product?

Named as broken or missing in the live tree:

- no mechanism to exchange or calculate which relays to converge on;
- no gossip about where tags and users live;
- no temp-relay spawning.

Decide, for roughly 10 friends on mobile and desktop:

- Which of these are actually required at that scale, and which are deferred.
- How relay convergence is computed, on what input, and how often it is re-evaluated.
- What the gossip payload contains, who it goes to, and how it is scoped (this depends on what a tag is — hence the block).
- Whether temp relays are needed at all at this scale, or are a post-LVP optimization.

**Prior art is settled** — see [Prior art: topic communities and topic-scoped relay discovery on Nostr](05-prior-art-topic-communities.md). Topic→relay discovery is one of only two things Hyfae must genuinely invent: NIP-65 is person-keyed by design, welshman has no topic route, and NIP-11's relay `tags` field was deleted in Feb 2026 as unused. The recommended construction is WoT-aggregated `kind:30002` relay sets, requiring **zero new kinds**. This ticket decides whether to adopt that construction and what the minimum viable form of it is.

Outcome revisits ADRs 0007 (two-tier relay model) and 0008 (trust-scoped routing gossip).

## Answer

**Real, working discovery is required for the LVP — not a hardcoded shared relay list.** This was explicitly rejected: relay resilience is one of Hyfae's key distinguishing features, and a fixed manually-configured relay set is "a LAN party," not a demonstration of the product.

### What already exists and is kept

- **Relay-to-connect-to selection**: the greedy set-cover already live and wired in production (`pkg/rendezvous/selector.go`'s `SelectRelays`/`IncrementalReselect`, driven by `Evaluator` on a 60s ticker) over NIP-65 outbox lists — already implemented, not a stub. v3's `NetworkView.SelectByCoverage` generalizes the same algorithm with weighting. **Ported as a concept, not rebuilt.**
- **Dynamic, active relay improvement — this is the differentiator versus other Nostr clients.** By default the client actively watches which relays friends use and switches to better-coverage relays as it learns, rather than sitting on a static list. A user may pin a static inbox/outbox relay to opt out of this if they want stability over coverage.

### What was actually missing (corrected diagnosis)

Not "no selection algorithm" — **no bootstrap, and no way to learn *which* relay to ask beyond your own connections.**

- **Cold start**: there is no default/seed relay anywhere in the codebase, and `relay.bootstrap` is a no-op stub. A fresh install has zero relays and nothing for the set-cover to select over.
- **Topic→relay discovery**: nothing tells a client which relay carries a given tag beyond relays it's already on.

### The fix: reuse Nostr's own indexing; invent only relay-set signaling

Content discovery needs **no new protocol** — any relay, Hyfae-aware or not, already answers `REQ {"#t":["biology"]}` per NIP-12. The one genuinely new mechanic is **topic→relay discovery**, via `kind:30002` WoT-aggregated relay-set events (confirmed free/unused in [Prior art: topic communities and topic-scoped relay discovery on Nostr](05-prior-art-topic-communities.md)):

- **Mechanism, minimal for the LVP**: signaling, not scored aggregation. A client can mark that it finds a given relay useful for a given tag; readers filter and adopt those signals through their own WoT, the same social-correction pattern already used for tag-repair and tag aliasing rather than a bespoke scoring algorithm.
- **Bootstrap**: the app ships with a small hardcoded seed of 1-2 well-known public relays, purely as day-zero ignition. Real discovery (NIP-65 + `kind:30002`) takes over from there and can route a client away from the seed entirely. Users may add relays manually; native/desktop clients spawning relays for friends (`EmbeddedRelay`) is real future direction, not LVP scope.
- **Explicitly deferred, not part of this decision**: exchanging this relay-quality data directly between friends (richer, faster peer-to-peer relay-map gossip, versus reading it back off public relays) is named as a real future addition, not needed now.

### Explicitly out of this ticket's scope

Finding a person's **direct P2P address** (Yggdrasil persistent device address, used for friend-finding and future P2P media) is [P2P layer scope](09-p2p-scope.md)'s decision, not this one — this ticket covers relay-level discovery only (content location and a person's Nostr outbox via NIP-65). Temp-relay spawning (ADR 0007's ephemeral tier) is deferred entirely; persistent bootstrap + discovered relays suffice at LVP scale.

### Consequences

- `relay.bootstrap` needs a real seed list — currently a no-op stub returning success with no effect.
- Publishing remains broadcast-to-all for the LVP (unchanged from the earlier draft answer) — targeted publish depends on health/congestion signal that needs a live Dialer, and at 10 friends on a handful of relays, broadcast costs nothing.
- A live WSS `Dialer` is required for this ticket's scope regardless of the P2P ticket's outcome — relay-level discovery cannot function without one, and none exists in production today (only test fakes).
