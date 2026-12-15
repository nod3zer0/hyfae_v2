# Topic-Centric Knowledge Graph — Analysis & Roadmap (historical)

> **Historical design study.** The wiki, community and bazaar packages named
> here no longer exist, and the generic edge table/Graph Gateway was not
> implemented. Do not use this as an implementation guide. Current tag and
> comment behavior is documented in [`../architecture.md`](../architecture.md) and
> the ADRs; the current product scope is in [`../../VISION.md`](../../VISION.md).

## Goal

Today the tag/topic concept is split across three silos: Twitter-style `t`-tags,
wiki `d`-tag slugs, and hardcoded Reddit "communities." This document proposes
making **topic a first-class node** that stream posts, wiki articles, and market
listings all attach to, so a single `#topic` becomes the anchor a user's client
compiles a local, WoT-filtered knowledge graph around — Obsidian-style, but
sourced from the P2P content graph instead of local files.

This is a direct extension of [product-vision.md](product-vision.md)'s "three
surfaces, one content graph" thesis, not a competing idea: it names the graph
substrate that thesis has always implied but never made explicit, and gives
`market`/`bazaar` the same substrate needed to close the "trust as portable
infrastructure" gap already flagged there.

## Current state vs. vision (gap analysis)

**Tag/topic is a silo, not an anchor.** Stream hashtags live in `pkg/v3/modules/post`
(the pre-v3 `pkg/twitter` and its `tag`/`post_tag` tables were retired —
ADR 0040; the silo shape survived the port). Wiki articles are
keyed by a `d`-tag slug (`pkg/v3/modules/wiki/wiki.go`, `NormalizeSlug`),
independent of the `tag` table. Reddit "communities" are a separate hardcoded
string set (`pkg/v3/modules/community`; pre-v3 `pkg/reddit` had
`communitiesList` returning `["hyfae_dev"]`).
None of the three identifiers point at a shared entity today.

**Wiki fork/merge is already close to the target shape — reuse it, don't
rebuild it.** `WikiArticle.ForkOf`/`DeferOf` are built from paired `e`/`a` tags
with `"fork"`/`"defer"` markers (now `pkg/v3/modules/wiki`; pre-v3
`pkg/wiki/events.go` retired), and
`WikiMergeRequest` carries `BaseEventID`/`ProposedEventID` as a real revision
edge, resolved via NIP-25 reactions. This is exactly the
FORK/REVISE edge shape the graph model needs — it's isolated from the
stream/market graph, not architecturally wrong.

**Reply model exists twice, both usable.** `pkg/v3/modules/comment` is a generic NIP-22
annotate-any-event primitive (root `E/K/P` + parent `e/p`),
reusable for both stream and wiki discussion. `pkg/v3/network.Note.ReplyTo`
(`note.go:15-19`) is a second, network-layer-local shape. No `CITES` relation
exists anywhere yet — needed for the refinement/debate tier.

**Market/bazaar were stubs with no cross-links** (pre-v3 `bazaar.go` returned hardcoded
dummy JSON and `market.go`'s `orderComplete` returned `nil, nil`; both were
retired with the pre-v3 tree — ADR 0040 — and `pkg/v3/modules/bazaar` is the
surface this gap analysis now applies to). Neither
references `wiki_article`, `post`, or `tag`. Already flagged in
product-vision.md as using an "ad hoc hardcoded" trust label disconnected from
the real WoT/wiki engine — this is the same root cause.

**Storage has no unified graph substrate.** The v3 schema
(`pkg/v3/repository/sql/schema.sql`) is still feature-specific tables; the
only generic edge-like table is `follow_edges` (node-to-node — the pre-v3
`relationship` table's v3 form). `post_wiki_context` already links
post→wiki and is the closest existing precedent for a generalized edge table.

**WoT scores nodes per-tag, not edges/content — this is the actual missing
piece, not the WoT engine itself.** `pkg/v3/wot/wot.go` computes
`trust[tag][targetID]` (`wot.go:8-13,187-224`): who is trustworthy within a
tag. That answers "whose replies rank higher in #kratom" but not "which fork
of this wiki article should render as default" — the latter needs a layer
that projects node trust onto graph edge/version selection. That projection
layer doesn't exist yet.

**Standalone vs. node-backed has a real seam, but at the wrong layer.** The
`//go:build !nop2p` / `nop2p` split (`pkg/v3/network/p2p/swarm/gateway.go` vs.
`service_stub.go`) is a compile-time toggle producing a lighter or fuller binary —
not a client↔daemon network API. `pkg/v3/network/background.go`'s
`BackgroundService` set (Subscriber, Healer, Fulfiller, Backfill, Signaler)
is exactly the daemon-only workload, but nothing today lets a thin mobile
client call a remote instance of it over the network.

## Data model

One `Edge` shape replaces the ad hoc `ForkOf`/`DeferOf`/`ReplyTo`/
`post_wiki_context` pattern, with topic promoted to a node instead of a
column:

```jsonc
// Node — anything addressable: post, wiki revision, topic, listing, actor
{
  "node_id": "a:30818:<pubkey>:<d-tag>",   // NIP-33 coordinate, or "e:<event-id>" for immutable events
  "node_type": "wiki_article" | "post" | "topic" | "listing" | "actor",
  "topic_tags": ["#kratom", "#supplements"]  // co-occurrence edges derive from this
}

// Edge — generic; replaces ForkOf/DeferOf/ReplyTo/post_wiki_context
{
  "edge_kind": "REPLY_TO" | "CITES" | "FORK" | "REVISE" | "TAGGED",
  "from": "e:<event-id-A>",
  "to":   "a:30818:<pubkey>:<d-tag-B>",
  "created_at": 1234567890,
  "author": "<pubkey signing the edge>",   // edges are signed like content — same integrity guarantee
  "meta": {
    "marker": "root" | "reply",            // REPLY_TO
    "basis":  "supports" | "disputes",     // CITES — argument for/against
    "revision_of": "e:<base-event-id>"     // REVISE / FORK
  }
}
```

Wire formats don't change — `WikiArticle.ForkOf` and `WikiMergeRequest` stay
NIP-54-compatible. The edge table is a **derived projection** built at
ingest time from existing events (wiki fork tags, comment replies, post tags),
not a new wire protocol. `CITES` is the one genuinely new edge, needed for the
refinement/debate tier's argument graph (`basis: supports|disputes`).

## Roadmap

1. **Unify topic as a node.** Add a `topic` table/node; rewrite `post_tag`,
   wiki `d`-tag, and Reddit "community" references as `TAGGED` edges into it.
   No wire-format changes — this is purely how the engine interprets tags
   already present in events. Highest leverage, lowest risk; unlocks
   everything below.
2. **Add a derived `edge` table alongside existing tables, not instead of
   them.** Keep `post_reply`, `post_wiki_context`, etc. as fast
   feature-specific indexes; populate a new generic `edge(from, to, kind,
   meta)` table from them at ingest. Additive and reversible.
3. **Local graph-compilation layer.** SQLite + the `edge` table is enough at
   client scale (no embedded graph DB needed). Query shape: "N-hop
   neighborhood of node X, edges filtered by the edge author's WoT score
   above a threshold" — reuses `WoT.isSenderTrusted` as an **edge filter**
   rather than a feed-ranking input. This is the missing projection layer
   from the gap analysis; the WoT engine itself doesn't change.
4. **Node-backed/standalone as a network seam, not just a build tag.** Define
   a small "Graph Gateway" API (`GetSubgraph(topic, hops, min_trust)`,
   `GetFeed(topic, wot_ranked)`) that a daemon (e.g. Raspberry Pi) exposes to
   a thin mobile client. Standalone mode calls the same API locally over a
   trimmed index; node-backed mode calls it remotely over the full index.
   `pkg/v3/network`'s existing `BackgroundService` set is what runs behind
   this API on the daemon side — it doesn't need rewriting, just fronting.
5. **Market/bazaar last**, since there's nothing to link to before steps 1–2
   land. Once `topic`/`edge` exist, a listing gets a `TAGGED` edge to its
   topic, and "informed commerce" becomes a query — wiki article + top-N
   trusted stream posts for that topic node — with no WoT logic embedded in
   `market`/`bazaar` itself.

## Related

- [product-vision.md](product-vision.md) — the "three surfaces, one content
  graph" thesis this document gives a concrete graph substrate to.
- `pkg/v3/modules/wiki/wiki.go` — existing FORK/REVISE edge shapes to generalize, not
  replace.
- `pkg/v3/wot/wot.go` — the per-tag trust engine this reuses as an edge
  filter.
- `pkg/v3/network/background.go` — the daemon-side workload the Graph Gateway
  (step 4) would front.
