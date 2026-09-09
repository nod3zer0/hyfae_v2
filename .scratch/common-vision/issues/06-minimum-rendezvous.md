# Minimum rendezvous: relay convergence and gossip

Type: grilling
Status: open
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
