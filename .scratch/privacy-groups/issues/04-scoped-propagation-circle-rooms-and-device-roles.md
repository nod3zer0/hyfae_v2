# 04: Scoped propagation, circle rooms, and device roles

Status: proposed
Type: design
Blocked by: 02, 03

## Goal

Preserve Hyfae's fast relay rooms and social-DHT availability while ensuring
that every derived request and cached artifact respects its audience scope.

## Required design

### Scoped propagation

- Propagate audience scope through wants, Haves, fetches, fulfillment,
  referrals, SeenOn/relay hints, subscriptions, backfill, media `who-has`,
  chunk requests, cache indexes, previews, and notifications.
- Define the serving invariant: requester must be inside the content's
  original audience, allowed by the node's resource-sharing policy, and
  authorized by the relevant membership epoch. Sharing policy may narrow but
  never widen access.
- Encrypt private media and distribute keys only to the intended audience.
  Possession or knowledge of a CID/hash must not authorize retrieval.
- Keep public rendezvous and public tag rooms unchanged for public content.
  Partition private rendezvous so referrals and inventory never cross scope.

### Encrypted circle rooms

- Provide one-to-many encrypted rooms on private/member-hosted relays so a
  member publishes once for many recipients. The host need not hold content
  decryption keys but may still observe connection/timing metadata.
- Support replication across authorized hubs and durable response mailboxes
  for intermittent members.
- Make any ordinary-public-relay encrypted-mailbox fallback an explicit
  circle policy with a weaker metadata warning, never a silent fallback.

### Device roles

- Select hosting/serving roles from measured uptime, reachability, storage,
  bandwidth, battery, and user consent rather than social rank alone.
- Phones and NATed nodes publish/fetch through outbound hub connections and
  must never be the only copy required for correctness.
- Stable public servers can host public rooms, circle hubs, media replicas,
  and rendezvous anchors. High-privacy members use protected connections and
  are not forced into direct WebRTC service.

## Acceptance

- Cross-scope tests show that private event IDs, wants, media hashes, relay
  hints, and notifications cannot appear in public rendezvous.
- A private room preserves one-to-many fan-out and offline retrieval with
  NATed/intermittent members.
- Unauthorized requesters cannot obtain private plaintext or audience keys
  through a second peer, media source, referral, or cache path; serving
  restrictions on ciphertext are stated separately from confidentiality.
- Availability and metadata tradeoffs are stated for member hubs, external
  private relays, and explicitly permitted public encrypted mailboxes.
