# 13: Backfill and historical revision serving

**What to build:** The mechanism that recovers content a client is missing from peers it's already connected to (friends, relays in its convergence set) — not from arbitrary strangers on the open network. Two phases: a cheap, uncapped discovery step ("which events matching this do you hold?"), and a capped fetch step for the actual bytes once ids are known. Gap-detection runs automatically for anything the client is subscribed to (a followed article, thread, or tag) and on-demand — with a visible "still loading" state — when a user opens something cold, like an unfamiliar profile or article. This must specifically be able to serve a historical wiki revision by its own id, not just the current head of an article and not just ordinary posts — without it, old wiki revisions a client doesn't already hold locally are permanently unrecoverable.

**Blocked by:** 12, 04

**Status:** ready-for-agent

- [ ] A client missing recent replies to a thread it's subscribed to backfills them automatically, without user action.
- [ ] Opening a profile or article the client has stale or no data for triggers an on-demand fetch, with a visible loading/pending state.
- [ ] A specific historical wiki revision (not the current head) can be requested by id and served by a peer that holds it.
- [ ] Backfill only ever queries peers/relays already in the client's convergence set — it does not broadcast to the open network looking for strangers.
- [ ] No per-request budget, rate-limiting, or transport-tier machinery is introduced — that's explicitly deferred past this scope.
