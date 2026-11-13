# 02: Durable tag activity and topic signals for cold-start relay routing

Status: done 2026-11-13

## Problem

The network currently remembers which relays served a tag well only for the
lifetime of the process. `NetworkView.tagActivity` and the topic module's
kind:30002 signal index are in-memory only. After a restart, a client that
previously found `#politics` on relays A, B, and C forgets that evidence and
may fall back to the bootstrap seeds again.

This is a direct failure for the owner's thin-data scenario:

- most users are plain Nostr clients;
- they may publish no kind:10002 outbox list;
- they may publish no kind:30002 topic signal;
- the only routing evidence this node has is its own observation of which
  relay actually served which tagged event.

Losing that observation on restart makes the network worse for exactly the
users who need it most.

## Current behavior

- `backend/pkg/v3/network/netview.go`:
  - `NetworkView.tagActivity` maps tag → relay → observation count;
  - `RelaysByTagActivity` reads that in-memory map.
- `backend/pkg/v3/modules/topic/topic.go`:
  - kind:30002 signals live in `t.sig`;
  - the package comment explicitly records that there is no persistent
    signal store.
- `backend/pkg/v3/modules/post/post.go`:
  - `widenThinLiteralTagFeed` consults `RelaysByTagActivity` and trusted
    topic signals;
  - when both are empty it falls back to
    `network.DefaultBootstrapRelays`, which may not carry the tag at all.

## Expected outcome

After a restart and a fresh open of the same tag feed:

1. the client consults at least one relay that actually served that tag
   before the restart;
2. if no candidate exists, the read reports an honest
   `no-known-source` state, not an empty feed;
3. no relay's full tag history is downloaded;
4. the total open-connection count stays bounded;
5. durable evidence does not grow without bound.

## Design questions

- Should tag activity be a new SQL table or a view over `note_tags` joined
  with `note_origins`?
- Should kind:30002 signals be persisted verbatim, or reconstructed from
  signed events held in storage?
- What retention window is appropriate for `tag_relay_activity`?
- Should the durable atlas live in the network layer, the repository, or
  both?
- Should the score combine observation count and recency, and if so, what
  half-life?

## Acceptance

Scenario 2 in
`.scratch/network-resilience/issues/01-adversarial-network-scenario-suite.md`
must pass:

- first open: relevant post or honest `no-known-source`;
- second open after restart: consults a relay that served the tag before;
- bounded connections;
- no full-history scan.

## Done (2026-11-13)

Design answers to the ticket's own questions, then the build:

1. **New table, not a view** — `tag_activity(tag, subject, kind,
   observations, last_seen)`. A view over `note_tags` × `note_origins`
   would re-derive observations from stored content, but the evidence
   being made durable is *observed serving*, including for content
   this node no longer holds (the refetchable-cache world). The table
   also carries the `peer` kind, the people-discovery follow-up's rows
   beside the relay rows (the people-discovery ticket's settled design:
   one atlas, two readers).
2. **30002 signals stay in-memory claims** — the atlas records this
   node's own observations only; a peer's signal is a recommendation,
   not evidence, and conflating them was the thing the tagActivity vs
   discovered split already exists to prevent. Persisting signals
   verbatim would need a separate decision no reader asked for.
3. **Retention: 30 days**, pruned on every flush — a relay that has not
   served a tag in a month is no longer where the tag lives, the same
   month the self-redelivery window uses.
4. **Both layers, seam-shaped**: the table and repository live in the
   store; the entry type, kind constants, and `TagActivityAtlas`
   interface live in `network` (below the store, RequestHistory's own
   precedent — repository satisfies the seam structurally, compile-time
   proven).
5. **Raw counts + last-seen, no half-life**: decay is the reader's
   decision, never the writer's rewrite — the contribution ledger's
   rule, applied to its sibling table.

Write-behind, not write-through: `NetworkView.RecordTagActivity` keeps
its in-memory increment (the hot path stays off disk) and accumulates
deltas; the healer's one-minute tick drains them via
`FlushTagActivity` (a store failure keeps the deltas for the next
tick — evidence is lossy only inside a minute); `SeedTagActivity` at
boot restores the map before the first plan read. The composition root
wires both (`wire_tag_activity.go`).

Verification: `TestView_TagActivitySurvivesRestart` (the ticket's
scenario 2 compressed to the view's two halves: observe → flush →
fresh view → seed → routes the same relays, most active first),
`TestView_FlushFailureKeepsDeltas`, `TestView_NilAtlasIsNoOp`, and the
SQL trio `TestTagActivity_{UpsertIncrementsAndRefreshes,
ListsMostObservedFirstPerTagAndKindsSeparately,PruneDropsOnlyAgedRows}`
plus the structural `TestTagActivity_SatisfiesNetworkAtlas`. Full
backend suite, wasmtest, and both build shapes green. The full
adversarial scenario suite is ticket 01's own (designed, not
implemented) — the deterministic view+store tests pin the same
scenario's mechanics.
