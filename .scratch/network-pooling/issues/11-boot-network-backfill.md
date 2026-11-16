# 11 — Day-zero network-map backfill (one boot query on the seeds)

Status: open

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
