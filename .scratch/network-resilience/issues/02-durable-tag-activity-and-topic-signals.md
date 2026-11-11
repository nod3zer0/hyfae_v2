# 02: Durable tag activity and topic signals for cold-start relay routing

Status: open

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
