# Map: network-map-v2

## Notes

Reported by the user 2026-10-11, with a mid-session clarification:
"the graph was originally in profile screen."

The ask: "We need some way to visualize all the people we know. By
that I mean direct follows and people who we have some trust value
about. also to which relays are those users conected (have them as
inbox/outbox) and which are we. We could use the existing graph that
was disabled for moment and I would like to add some filter options
(aggredment, trust, tags, etc...) when you open it whole. Simmilar to
obsidian network view I imagine."

Decomposed against what actually exists (verified 2026-10-11):

- The old network graph lived on the profile screen, above the
  follows section. It was removed in ui-rework ticket 25 because it
  rendered hard-coded fake nodes read from a `network.graph.get` API
  that never existed (the pre-v3 `pkg/network` module, not wired
  into the v3 engine the frontend talks to).
- "People we know" has two honest sources today: direct follows
  (`follow.list`, `follow_edges` + `KnownFollowers` for the reverse
  index) and the WoT self vector (`wot_self`, tag -> target -> score
  — the set of people this node has *ever* expressed a trust value
  about, which is exactly the user's phrase "some trust value
  about"). Friendship status is a third (accepted friends).
- Agreement is a filter the user asked for but no bulk per-person
  aggregate exists: `ratings` stores each of self's own ratings with
  an agreement axis; `ListRatingsByRater` is per-person. One new
  GROUP BY query (avg agreement per author, over self's ratings)
  gives the filter. ADR 0009 constrains what it may mean: agreement
  is only ever self's own stated value — never aggregated from
  peers, never fed back into trust. A filter on it is a *display*
  filter, not a new trust computation.
- **The relay half is a real gap, not just a read**: the v3
  NetworkView's `relayLists` (NIP-65 inbox/outbox per pubkey) is
  populated only by tests and migration events. No v3 module
  subscribes to kind 10002. The pre-v3 `pkg/rendezvous/nip65.go`
  has the parse logic (r-tag, read/write marker) and the old
  `user_relay` table shape to port. Consequence: even the existing
  `rendezvous.coverage.get` reports zero reachable follows in
  production — this effort closes that too.
- The own relay list: `relay.list` returns the relays *this node*
  uses (connected + fallback + disabled), with `relayType`
  (general/inbox/outbox). "which are we" = the self node plus the
  relays we ourselves publish to / read from.
- Rendering: `graphview` 1.5.1 is already a dependency (the wiki
  local graph uses Sugiyama). The Obsidian-like layout is
  force-directed (FruchtermanReingoldAlgorithm in the same
  package); the profile-screen surface is a pushed route with
  InteractiveViewer pan/zoom, like the wiki graph screen.
- Node labels: `profile.get` per pubkey (nodes table, kind-0
  names); `nodes.Search` exists but a bulk list of pubkeys maps to
  N `profile.get` calls or one nodes-list read — the graph read
  should join names server-side (the ListRatingsByRater precedent:
  the join lives in the query so the UI doesn't do N+1).

## Decisions (user, 2026-10-11)

- Entry point: own profile screen, where the old graph used to
  live (the mid-session clarification pins this).
- Scope of "people we know": direct follows + anyone in the WoT
  self vector (trust targets). Not the whole nodes table.
- Filters wanted at minimum: agreement, trust, tags. The first
  ticket ships the graph unfiltered; the second adds the filter
  sheet.
- Visual reference: Obsidian network view (force-directed,
  pan/zoom, node labels).

## Tickets

- [01-trust-graph-api](issues/01-trust-graph-api.md) — the backend
  read: one `network.graph` op (self + follows + trust targets with
  names + per-tag trust + avg agreement) over real tables, plus the
  NIP-65 ingestion that makes relay lists exist at all.
- [02-network-map-screen](issues/02-network-map-screen.md) — the
  frontend: profile-screen entry, force-directed graph, relay
  nodes, self highlighting.
- [03-network-map-filters](issues/03-network-map-filters.md) — the
  filter sheet: agreement / trust / tag filters over the loaded
  graph.
- [04-relay-list-fetch](issues/04-relay-list-fetch.md) — the history
  leg: relayList.fetch op + boot backfill + follow-change hook (the
  live pump's since-cutoff never sees a kind-10002 published before
  the session started; the map shipped with relay edges that could
  never arrive).
- [05-map-names-backfill](issues/05-map-names-backfill.md) — the
  nameless-people fix: the profile backfill only covers follows, but
  the map's people set is follows ∪ trust targets — fetch kind-0s
  for the whole set (user report: "too much users without name").
