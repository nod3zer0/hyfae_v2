# 11 — Day-zero network-map backfill (one boot query on the seeds)

Status: resolved

## Problem

Every network-knowledge ingest path is live-only-on-connected-relays: the control-plane REQ starts its watermark at "one minute ago", `relayList.fetch` covers only the people-set, and monitor/relay-list events are low-frequency kinds. A node whose follows publish no NIP-65 lists therefore stays on the five bootstrap seeds indefinitely — the exact observation that motivated this ticket: the network map showed only the seeded relays, with relay convergence ("autoconfigure best relays by mapping the nostr network") never bootstrapping.

## Design proposal

One-shot, at Run start (rendezvous leg), bounded, seeds-only:

1. `conn.Query(network.Filter{Kinds: [10002, 30166], Since: now-30d, Limit: 500, Mode: QueryRecent, FallbackToBootstrap: true})` — a single history query per seed, no standing subscription, no watermark interaction.
2. Each returned event goes through the engine's `DeliverEvent` — the ordinary module handlers ingest it (rendezvous's 10002 path, topic's 30166 monitor path), so no new ingest code and no module-boundary crossing.
3. The registry, monitor-fact store, and (through 30002-style adoption of monitor `t` tags) the discovered-relay surface all grow from strangers' published knowledge before any follow exists.

Bounds: one query per seed per boot; `Limit` capped; no re-query loop. The pump's own watermark discipline is untouched (this is a read, not a subscription).

## Acceptance

- A fresh node on the fixture net with zero follows and zero published relay lists grows its known-relay set beyond the seeds after boot.
- The query runs exactly once per boot (assert on a request counter).
- Day-zero map (`relay.map`) includes monitor-known relays (the union fix landed separately).

## Non-goals

- No connection growth from strangers' relays — coverage stays follows-derived; only topic-signal adoption and referrals connect new relays, as designed.
- No stranger relay-list *fetch by author* — that is `relayList.fetch`'s people-set business.

## Comments (grilled 2026-11-16, implemented same day)

Grilled decisions: composition-root placement (only the root can DeliverEvent into the engine — modules have no delivery seam); kind set = 10002 + 30166 + 30002 (the grilled Q2 addition: a fresh hyfae node inherits the pooled tag→relay map, the most direct expression of "autoconfigure best relays from other people"); bounds 30d/500/once-per-boot/seeds-only, best-effort throughout.

Implementation: cmd/hyfae_ffi/network_backfill.go — bootNetworkBackfill queries the fallback fleet (FallbackToBootstrap), dedups by event id (the fleet overlaps: the same event on several seeds delivers once), delivers through the engine so every module handler fires; called once from InitEngine's boot after the pump stands, async on purpose (boot never waits on the network). Tests: network_backfill_test.go — two real localrelays standing in for the fleet, the same three knowledge events seeded on both (10002 stranger's relay list, 30166 monitor report, 30002 topic signal); the fresh node (no follows, no pins) delivers exactly three deduped events through a real minimal engine (relayhost + rendezvous), and the stranger's outbox relay enters the view's registry through the module's own ingest path. FailureIsSilent pins the dead-fleet degrade. One test-writing lesson recorded: ingestRelayList normalizes relay URLs (trailing slash stripped), so registry lookups use the normalized key.
