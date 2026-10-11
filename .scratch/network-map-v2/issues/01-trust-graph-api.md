# 01: Trust-graph read API (network.graph) + NIP-65 relay-list ingestion

Status: done

## Problem

The network map (map.md) needs one read that answers "who do I know,
how much do I trust them, and where do they live on the network" —
and today no v3 op answers it. The pieces exist in storage (follow
edges, the WoT self vector, ratings, node names) but are scattered
across five modules' ops, each shaped for its own surface (a list of
pubkey strings, a radar chart's per-person read).

Worse, the relay half is absent entirely: `NetworkView.relayLists`
(pubkey -> inbox/outbox relays, NIP-65 kind 10002) is populated only
by tests and migration events — no v3 module subscribes to kind
10002, and the parse logic lives only in the pre-v3
`pkg/rendezvous/nip65.go` against a pre-v3 `user_relay` table. Even
`rendezvous.coverage.get` reports zero reachable follows in
production because of this.

The name `network.graph.get` is deliberately NOT reused: the old
frontend called that name against the pre-v3 `pkg/network` module
and rendered fake nodes when it failed. Same op, new module, new
name — the old name's failure mode stays dead.

## What exists (verified 2026-10-11)

- `follow.list` (follow module) — self's followed pubkeys.
- `FollowRepository.KnownFollowers` — every follower with stored
  edges (the reverse index, already seeded into the live FollowGraph
  by follow's Provision).
- `WoTRepository.LoadSelfVector` — `tag -> targetID -> score`: the
  set of people this node has expressed a trust value about, per
  tag. The empty tag ("") is overall trust; the moderation module
  reads it as `engine.GetScore("", pubkey)`.
- `NodeRepository.List` — all stored nodes (pubkey, name,
  avatar). A join shape, not a per-key read: the graph op should
  resolve labels server-side so the UI doesn't do N+1
  `profile.get` calls (the ListRatingsByRater precedent).
- `ratings` table + `ListRatingsByRater(rater, person, limit)` —
  self's own ratings; no per-person aggregate query exists.
  Agreement is ADR 0009 material: self's own stated value only,
  never aggregated from peers, never fed into trust. The graph op
  reports the average of SELF's own agreement ratings per author —
  a display datum, not a trust computation.
- `rendezvous` module — already the surface for network-shape reads
  (coverage.get, contribution); its Host gives it the NetworkView
  and the FollowGraph. It is the natural home for the new op.
- `NetworkView.SetRelayList(pubkey, relays)` / `InboxRelays` /
  `OutboxRelays` — the in-memory relay-list store, tests-only
  today. `network.Relay{ID, Addresses, Type}` with
  `RelayInbox`/`RelayOutbox`/`RelayGeneral`.
- `pkg/rendezvous/nip65.go` (pre-v3) — the parse to port: kind
  10002, `r` tags with `read`/`write` markers (NIP-65: read=inbox,
  write=outbox, absent marker=both), `nostr.IsValidRelayURL` +
  `NormalizeURL` validation, wholesale replace per pubkey
  (kind 10002 is replaceable).
- The follow module's subscription pattern (`Subscriptions()`
  returning `{Name, Filter, Handle}`) and its Provision
  graph-seeding pattern (seed in-memory state from the store at
  Provision, before the first op answers).

## Approach

One ticket, two halves, because the read is useless without the
ingestion (a graph of relay edges with no relay data is the old
fake-node graph again).

### A. Persistence + ingestion for NIP-65 relay lists

1. Schema: new `node_relay_lists` table —
   `pubkey TEXT, relay_id TEXT, role TEXT CHECK(role IN
   ('inbox','outbox','both')), updated_at INTEGER`, PK
   `(pubkey, relay_id)`, index on `pubkey`. One row per advertised
   relay; the whole list per pubkey is replaced on ingest (kind
   10002 is replaceable, the follow_lists guard shape: keep a
   version anchor so a stale replay cannot resurrect a removed
   relay).
   - `relay_id` is the URL-normalized relay identity (NIP-65 tags
     carry URLs; the old `user_relay` shape) — NOT a
     `network.Relay.ID` (those are composition-root identities).
     The graph op maps URL -> view Relay where one is known, and
     reports the bare URL where not — an advertised relay this
     node has never seen otherwise is still a real fact about the
     peer.
   - ASCII-only comments in the SQL file (sqlc lexer rule).
2. sqlc queries (`node_relay_lists.sql`):
   `ReplaceRelayList(pubkey, updated_at)` (delete-then-insert
   guarded by the version anchor, the follow ReplaceAll shape),
   `RelayListFor(pubkey)`, `AllRelayLists()` (for Provision
   seeding), `RelayListVersion(pubkey)`.
3. Repository: extend `repository.Store` with the new repo
   (`NodeRelayLists()`) — same optional-at-Provision convention as
   every other store-backed handle.
4. Ingestion, in the **rendezvous** module (it already owns
   network-shape ingest via the watermark subscription):
   - a `Subscriptions()` entry for kind 10002, porting the pre-v3
     parse (r-tag, read/write marker, URL validation,
     normalize). Self's own echoes are skipped (the follow
     module's own-echo rule: self's relay list has exactly one
     writer, the local relay config).
   - write-through: persisted table AND
     `view.SetRelayList(pubkey, ...)` so coverage.get,
     SelectByCoverage, and the graph read all see it live.
   - Provision seeds the view from the stored table (the follow
     module's seeding pattern: complete before the first op
     answers; skipped-not-fatal without a store).
   - Publishing self's own kind 10002 from the local relay config
     (the pre-v3 `PublishRelayList` role) is NOT in this ticket —
     record it as a follow-up; this ticket makes *reading* the
     network's relay topology real.

### B. The `network.graph` read op

New op on the **rendezvous** module (`rendezvous` already carries
coverage/contribution; a second network-shape read belongs beside
them — a new module for one read would be ceremony). Op name:
`graph` (module-qualified `rendezvous.graph`).

Response shape (all field names lowerCamelCase, Go structs with
json tags, the module convention):

```json
{
  "self": "<pubkey>",
  "people": [
    {
      "pubkey": "...",
      "name": "alice",          // resolved from nodes; "" when unknown
      "followed": true,          // self follows them
      "follower": false,        // they follow self (KnownFollowers)
      "friend": "accepted",     // friendship status or "" when none
      "trust": 0.62,            // overall (""-tag) score; 0 + absent flag when none
      "trustTags": {"rust": 0.8, "infosec": 0.4},  // per-tag scores from the self vector
      "agreement": 0.31         // avg of self's own agreement ratings of their posts; absent when never rated
    }
  ],
  "relays": [
    {
      "url": "wss://relay.example",
      "kind": "outbox",         // inbox|outbox per NIP-65 role
      "users": ["<pubkey>"]     // who advertises it
    }
  ],
  "selfRelays": [               // the relays this node itself uses
    {"url": "...", "kind": "inbox"}
  ]
}
```

- People set: follows (self's list) UNION trust targets (every key
  in the self vector, any tag). The union is the user's phrase
  "direct follows and people who we have some trust value about".
- Trust per person: the wot engine's materialized score under the
  empty tag (overall) + the per-tag scores from the raw self
  vector. Read through `wot.Rehydrate` (the friendTrustOf
  precedent: cold path, reflects revoked friendships on the next
  read) or the module's live engine — prefer Rehydrate for
  consistency with the topic module's candidates read.
- Agreement per person: one new sqlc query
  `AvgAgreementByAuthor` — `SELECT author_pubkey, AVG(agreement)
  FROM ratings WHERE rater_pubkey = ? GROUP BY author_pubkey`,
  joined into the response. Self's own ratings only (ADR 0009:
  agreement is never derived or propagated).
- Names: `nodes` join — either `NodeRepository.List` (small
  tables) or a targeted `NodesFor(pubkeys)` query; decide at
  implementation against the List implementation's cost. One
  query, not N.
- Relay edges: the persisted `node_relay_lists` (source of truth,
  survives restart) — NOT the in-memory view (whose population is
  now this ticket's ingest anyway). `users` per relay is the
  GROUP BY over the same table.
- selfRelays: read the relay module's own `relay.list` shape —
  but relay.list is a *module op*, not a repo read; the
  composition-root answer is the `relays` table
  (`RelayRepository.List`/`ListAll` + relay_type). Resolve at
  implementation: either the rendezvous module gains the store's
  `Relay()` handle (it has ctx.Store already) or the frontend
  merges its existing relay.list call client-side. Prefer
  server-side (one read, one truth).

### C. Conventions

- apiDoc regeneration: `go run ./cmd/apidocgen -out pkg/v3/API.md
  -ops-out ../frontend/BACKEND_API.json` (the freshness tests
  fail otherwise).
- Frontend `backend_endpoints.dart` contract constant +
  registration in the contract test's op list.
- Backend tests: ingestion (parse + replace + version guard +
  self-echo skip), the read (union set, trust join, agreement
  aggregate, names join, relay edges, empty-state honesty — zero
  people is a valid answer, not an error).

## Comments

Implemented 2026-10-11, one deviation and one scope call recorded:

- The op landed as `rendezvous.graph` on the rendezvous module (as
  planned), but the trust half reads the RAW self vector
  (LoadSelfVector), not the materialized engine scores via
  Rehydrate: the map shows what THIS node itself stated about each
  person — the user's "some trust value [we] have about" — rather
  than the peers' propagated blend. The ticket text had left this
  open ("prefer Rehydrate for consistency"); the raw vector is the
  honest floor and avoids a cold-path engine rebuild per read.
- People-set scope call: someone who follows self but is neither
  followed nor trusted (KnownFollowers minus the union) is NOT a
  person row — "the people we know" is follows ∪ trust targets,
  exactly the user's phrase. The Follower flag still renders for
  people inside the union (pinned by test: bob).
- The self-vector people half includes every self-vector target,
  including post/tag-shaped targets (the empty tag is person trust
  by convention; nonempty tags carry mixed targets). The nodes-table
  name join means only targets with a stored node row render a name;
  the rest render the pubkey fallback. A stricter person-only
  classification is follow-up material if the map shows noise.
- Publishing self's own kind 10002 from the local relay config
  (the pre-v3 PublishRelayList role) stays follow-up material, as
  planned.
