# Store-and-Forward Design

**Status: Historical, unimplemented design.** This document scopes a feature that was
never implemented. It also assumes the native Yggdrasil/libp2p swarm retired by
ADR 0051. Preserve it only as design rationale; do not use its paths, schema
sketches, or transport defaults as current implementation guidance.

## Motivation

Today, every peer only caches media its own user has actually viewed (reactive resolution) or
that the background prefetcher fetched on their behalf because it appeared in their feed
(`pkg/v3/network/p2p/swarm/prefetch.go`). There's no redundancy beyond that: if an author goes offline and none
of their viewers happened to cache their media, it becomes unreachable except via Blossom.

Store-and-forward lets willing peers proactively hold and serve content for their social graph —
similar in spirit to how mail relays or torrent seedboxes work — improving P2P availability
without leaning on Blossom as the only durable fallback.

## Roles: node vs leaf

- **Node** — an always-on, higher-resource peer (desktop app left running, or a server). Opts
  into proactively caching and serving content beyond what its own user has personally viewed.
- **Leaf** — a mobile/transient peer. Never proactively relays for others; only caches its own
  user's viewing activity, exactly like today's behavior. This protects battery, mobile data, and
  limited storage.

## Role determination

- Auto-detected by default from platform: `InitEngine` (`cmd/hyfae_ffi/engine.go`) gains a
  `platform` field (`"desktop"`, `"mobile"`, `"server"`) passed from Flutter at startup, alongside
  the existing `dataDir`.
- **Default is ON for qualifying platforms** — desktop/server peers act as nodes automatically,
  no opt-in required. Mobile peers default to leaf (never proactive relay).
- A settings toggle lets a user override in either direction (e.g. a desktop user on a metered
  connection opts out; a power user on a tablet opts in). This is an **opt-out** model for
  desktop/server, not opt-in. This proposed role default is distinct from the P2P transport
  default: `modules/swarm` now auto-starts Yggdrasil/libp2p only when `swarm.enabled` is
  explicitly `"true"`, and a future role policy must not silently turn that listener on.

## Schema sketch (future migration)

- `p2p_peer.role` (`pkg/v3/repository/sql/schema.sql`) already exists but is vestigial: free-text, no
  `CHECK` constraint, and hardcoded to the literal `"desktop"` in the one place that writes it
  (`storeSeederAnnouncement`, `pkg/v3/network/p2p/swarm/sync.go`). Add a real `CHECK(role IN ('node','leaf'))`
  and populate it honestly from the detected/configured role.
- `p2p_peer_addr` has no role column at all today. Add `device_role TEXT NOT NULL DEFAULT 'leaf'`
  so discovery queries (`GetCommonFollowsWithAddrs`, `GetPeerAddrIfOnline`, etc. in
  `pkg/v3/repository/sql/queries/p2p.sql`) can filter or prefer nodes over leaves.
- Carry role in the Kind 10094 `PeerAddress` gossip event: add a `device` tag to
  `BuildPeerAddress`/`ParsePeerAddress` (`pkg/v3/network/p2p/swarm/events.go`), and persist it in
  `storePeerAddress` (`pkg/v3/network/p2p/swarm/sync.go`) alongside the existing gateway/Ygg address fields.

## Storage & eviction policy (nodes only)

Leaves need no new eviction policy — their cache stays bounded by what their own user views.
Nodes need one, since they're proactively pulling in content beyond that:

- New `swarm.cache_max_bytes` config key (read/set the same way as other `swarm.*` keys in
  `pkg/v3/network/p2p/swarm/service.go` `configGet`/`configSet`).
- Add a `last_served_at INTEGER` column to `p2p_block` (`pkg/v3/repository/sql/schema.sql`) — the table
  already has an unused `pinned` column reserved for exactly this kind of retention logic
  (confirmed: currently written on insert but never read anywhere).
- A background eviction loop, same shape as the existing `routePruneLoop`/`seederPruneLoop` in
  `pkg/v3/network/p2p/swarm/sync.go`, that deletes least-recently-served, unpinned blocks once total size exceeds
  `swarm.cache_max_bytes`.

## What nodes replicate

Nodes should not blindly mirror the whole network — that risks becoming an open CDN for
strangers' content (bandwidth, storage, and legal exposure). Replication scope should be bounded
by the existing social graph: the `follow_edges` table
(`pkg/v3/repository/sql/schema.sql`) already captures "people I follow" and "contacts of contacts" — a node
helps carry content for people its own user is connected to, not arbitrary pubkeys.

This also ties into the previously planned WoT integration (feed ranking, relay selection,
discovery) — once WoT scores exist, replication priority can favor higher-trust
authors/content over low-trust ones, rather than treating every followed pubkey equally.

## Integration with the existing prefetcher

`pkg/v3/network/p2p/swarm/prefetch.go`'s `scorePeer()` already has an explicit extensibility comment for future
metrics (WoT, stability, device type). Once roles exist, node peers get a score bonus/multiplier
so item assignment naturally favors them over leaves during background fetch — no structural
change needed to the peer-batched assign/execute pipeline (Stages 3–5 of the tick), just a new
term in the scoring function.

The synchronous on-demand path (`swarm.ResolveBlock`, `pkg/v3/network/p2p/swarm/resolver.go`) stays untouched by
this. Nodes only ever get consulted by the background prefetcher, never in the interactive feed
request path — this keeps feed load times bounded (local → author → Blossom, ~2s worst case)
regardless of how large the store-and-forward layer eventually grows.

## Explicitly out of scope for this doc

No migrations, no eviction code, no gossip/event changes, no Flutter-side platform plumbing are
implemented as part of writing this document — it exists purely to scope a future implementation
session.
