# 03: Give the P2P schema a home behind `repository.Store`

Status: resolved (2026-10-30)
Blocked by: 02

## Question

`pkg/v3/modules/swarm` reaches outside the v3 seam for both its storage and its
transport: it imports `pkg/swarm` and opens its own `pkg/store.DB` at
`DataDir/hyfae.db`, because "the P2P schema has no equivalent in the new
`repository.Store` yet". What does closing that gap cost, and what breaks on the
way?

## The surface to move (measured 2026-10-29)

Ten tables in `pkg/store/sql/schema.sql` (521 lines, 40 tables total, schema
version 22):

    p2p_block  p2p_identity  p2p_peer  p2p_peer_addr  p2p_seeder
    p2p_ledger p2p_reputation p2p_upload p2p_route  wantlist_cache

Queries are sqlc-generated from `pkg/store/sql/queries/core.sql` into
`pkg/store/dbgen`. Called from live code (`pkg/swarm`, `pkg/relay`,
`pkg/yggdrasil`, `pkg/v3/modules/swarm`, `cmd/hyfae_ffi`) — 30 distinct methods,
the frequent ones:

    UpsertP2PRoute  UpsertP2PBlock  UpsertP2PReputation  GetP2PBlockBySHA256
    GetP2PBlock     UpsertPeerAddr  LinkPeers            GetRoutesForBlock
    ConnectPeers    LivePeerPubs    GetP2PIdentity       UpsertP2PSeeder
    GetSeedersForCID  GetPendingP2PMedia  ListP2PLedgers  …

plus hand-written SQL beside them: `pkg/swarm/blockstore.go` writes `p2p_block`
directly, `pkg/swarm/prefetch.go` reads `p2p_peer_addr`.

`wantlist_cache` is the odd one: created by `store.Open` at runtime, read by the
legacy `pkg/rendezvous` (deleted in ticket 02) — so check whether anything still
reads it before porting it at all.

## Plan

1. Add the tables to `pkg/v3/repository/sql/schema.sql` and the queries to
   `pkg/v3/repository/sql/queries/`, keeping every comment ASCII-only — an
   em-dash in those files silently truncates the generated SQL.
2. Add one accessor to `repository.Store` (the seam is 18 accessors plus
   `WithTx` and `Close`) returning a `P2P`-shaped interface, implemented in
   `pkg/v3/repository/sql`. Decide whether `newTxStore` should set `pool: nil`
   for it: seven repos do, and the choice decides whether a caller inside
   `WithTx` can use it.
3. Give the swarm module the store through `module.Context`/`Store` instead of
   `store.Open`, and repoint `cmd/hyfae_ffi/wire_swarm.go`'s `bitswapSource` and
   `mediaMod.SetOnPut` hooks at the new accessors.
4. **Copy `p2p_identity` forward.** It holds the libp2p private key and the
   Yggdrasil key. `pkg/store/db.go` refuses a schema reset for exactly this
   reason. A one-time migration on first v3 boot reads the old row out of
   `hyfae.db` if `p2p_identity` is empty in `hyfae_v3.db`; without it every
   existing node silently gets a new swarm identity.
5. Keep `-tags nop2p` building: `make wasm` compiles the stub twins
   (`pkg/swarm/service_stub.go`, `cmd/hyfae_ffi/wire_swarm_stub.go`), and
   `pkg/v3/archdoc_test.go` plus `apidoc_freshness_test.go` are gated on
   `!nop2p` because the stub is a different type.

## Amendment (2026-10-30, mid-execution)

The surface is bigger than "measured 2026-10-29" said. The live swarm stack
also calls dbgen methods over **non-p2p tables** whose writers died with the
v3 cutover, so the port is not nine-tables-verbatim; it is a table-by-table
verdict. Mapping so far (census of every call site running in parallel):

| legacy table / query | verdict |
|---|---|
| `config` kv (service.go, resolver.go) | map to `Settings()` — same kv shape, `GetConfigsByPrefix` needs a prefix-list query if any key family is ranged |
| `user`/`node`/`relationship` mini-graph | map to `Nodes()`/`Follows()`/`FollowGraph` — v3 `follow_edges` is the follow list at edition granularity (`kind` IN follow/know collapses to one edge type) |
| `relay`/`user_relay` | map to `Relay()`/`NodeRelayLists()` |
| `post`/`post_media` JOINs (`ListCachedMedia`, `GetPendingP2PMedia`) | pending census verdict — writers are dead post-cutover, delete or rewrite against v3 `media_blobs`/`notes` |
| `friend_request`/`relationship` JOINs (`GetFriendAddrs`, `GetCommonFollowsWithAddrs`) | pending — rewrite against `follow_edges` (mutual = friendship) or keep the p2p table and join v3's |
| `wantlist_cache` | pending — `pkg/rendezvous` (its only reader) died in ticket 02, so not ported unless the census finds a live reader |

**Done:** the nine p2p tables (`p2p_block`, `p2p_identity`, `p2p_peer`,
`p2p_seeder`, `p2p_ledger`, `p2p_reputation`, `p2p_upload`, `p2p_route`,
`p2p_peer_addr`) are appended verbatim to `pkg/v3/repository/sql/schema.sql`,
and their queries (minus the four JOIN queries above) live in
`pkg/v3/repository/sql/queries/p2p.sql` — `sqlc generate` exit 0, `go build
./pkg/v3/...` OK. Two deliberate non-merges recorded in the schema header:
`p2p_block` is per-block (DAG leaves are rows), `media_blobs` is per-file;
`p2p_ledger`/`p2p_reputation` are Bitswap byte accounting where
`contribution_ledger` is relay-plane note-fetch serving.

**Remaining:** the `P2PRepository` interface (domain types in the repository
package, house style), `sqlP2PRepo` + `P2()` wiring in store/newTxStore, the
`pkg/v3/modules/swarm` rewire off `store.Open`, the `p2p_identity` copy from
the old `hyfae.db` on first boot (acceptance #2 depends on copying routes and
peer tables too, not just the identity row), `nop2p` twin check, the deferred
JOIN verdicts, mediaspike's fate (only extra binary consuming
`pkg/store`+`pkg/swarm`+`pkg/yggdrasil` — port or delete), and the
replacement route-gossip/seeder-prune e2e test owed from ticket 02.

## Amendment (2026-10-30, execution complete)

Census verdicts are in, each re-grepped before recording; the port is
table-by-table, not verbatim:

**Dropped outright (zero live callers):** `p2p_upload` and `wantlist_cache`
never entered the v3 schema (wantlist's only reader, `pkg/rendezvous`, died in
ticket 02). Queries not carried: `UpsertP2PLedger`/`GetP2PLedger` (the ledger
is a read-only zombie — schema table kept for drop-compat, but nothing writes
or reads it and the migration deliberately does not carry its rows),
`SetYggPrivateKey` (`SaveIdentity`'s COALESCE clause covers it),
`DeleteSeeder`, `DeleteP2PPeer`, `GetUnpinnedP2PBlocks`, `ResolveBlock`
(test-only callers — `resolver_test.go` deleted with it), and
`relay.StartupSync` (legacy `pkg/relay/relay.go` deleted; `Manager` is now
`NewManager(ctx, pool)` with zero non-test callers, matching the module's
"not yet wired" design note).

**JOIN queries rewritten as Go joins** (v3 repositories never join across
domains): `GetFriendAddrs` → `FriendPeerAddrs` (`Friendship().ListByStatus`
accepted pubs ∩ `ListPeerAddrsLive`); `GetCommonFollowsWithAddrs` → a
`Follows().List` intersection ∩ `ListPeerAddrsLive` (the legacy `kind='know'`
edge died with the relationship table — v3 follow edges are kind-3 only,
and that is a real behavioural narrowing of the candidate set);
`ListCachedMedia` → new `ListCachedBlocks` query (`sha256 != ''`, created_at
DESC, LIMIT) + a Go filter through `Media().GetBySHA256`. The `media.cached`
payload therefore shrinks to `{cid, sha256, sizeBytes, pinned, createdAt}` —
`mimeType`/`url`/`authorPub` lived in `post_media`, which has no writers.
`GetPendingP2PMedia` → a dormant `pendingMedia()` returning nil: the
precache-candidate list moved to a per-host `pendingOverride` seam that the
convergence e2e injects through, and the media module's own precache design
fills the same slot when it lands. Prefetch intervals/timeouts/batch/blossom
flag now read from `Settings()` with the old constants as fallbacks.

**Other deltas:** `AllKeysChan` paginates `ListBlocksPage` at 5000 rows/page
instead of one unbounded select. Every signing call site takes
`identity.Signer`; the `EncryptedNostrPriv` path is gone from the swarm
stack. The register-sync gossip handler was ported with a dead-entry-point
comment (`RegisterSync` has no caller) so ticket 04 can decide its fate with
the relocation.

**Migration:** `sql.MigrateLegacyP2P` opens `hyfae.db` READ-ONLY, adopts
`p2p_identity` (plus the ygg key) only when the v3 row is empty, adopts five
config keys (`ygg.ed25519_seed`, `swarm.enabled`, `swarm.port`, `swarm.role`,
`blossom.enabled`) into `Settings()` only where unset, and upserts six
tables (blocks, peers, peer_addrs, routes, seeders, reputation) — idempotent
by construction. Caveat, documented in code: the v3 upserts restamp
`created_at`/`last_seen`/`updated_at`, so freshness clocks restart at
migration time. Wired best-effort from `cmd/hyfae_ffi/engine.go` boot.

**Consumers ported:** all of `pkg/swarm` (host, blockstore, routing,
signaling, sync, prefetch, resolver, gateway, service), `pkg/v3/modules/swarm`
+ `livepeers`, `pkg/hyfsim/world.go` preseed, `cmd/mediaspike`, and the whole
pkg/swarm test surface + media bitswap e2e onto `repository.Store`. Remaining
`pkg/store` importers after this ticket: `pkg/store` itself and its tests —
ticket 04 deletes them with the relocation.

**Closeout (2026-10-30, gates green):**

- The module's own tests were rewritten onto the new seam: the old
  `hyfae.db`-at-the-data-dir premise is replaced by
  `engine.WithStore`/`WithSigner` wiring (a `bootSwarm` helper), and the
  "module opens the database" test is now its inverse — a regression guard
  that Provision opens no database of its own. `pkg/swarm/service_stub.go`
  (the `nop2p` twin) also moved off `*store.DB` onto `repository.Store`, so
  `go build -tags nop2p ./...` and `make wasm` are green again; the module's
  own nop2p twin imports nothing from `pkg/swarm`, so the stub exists only
  to keep whole-tree nop2p builds honest.
- The eight p2p tables got their `@group` in `docs/ERD-notes.md` (with
  pubkey softrefs into `nodes`) and `docs/ERD.mmd` is regenerated; the
  notes header now describes the two-database world in the past tense.
- The `media.cached` payload shrink reached the frontend:
  `CachedMediaItem` dropped `mimeType`/`url`/`authorPub`, the cached-media
  screen stops rendering the MIME-driven icon and author tail (both were
  always empty post-cutover), and the two orphaned l10n keys went with
  them; `flutter analyze` + full `flutter test` green.
- Ticket 02's owed replacement e2e landed: route gossip learned from a
  peer is `TestRouteProtocol_GossipOnConnect` (ported), and seeder
  pruning is `TestSeederPruneLoop_RemovesExpiredAnnouncements` in
  `pkg/swarm/sync_test.go` — the 60 s loop's tick body asserted directly
  (waiting out the wall-clock ticker would be a slow, flaky gate), with a
  comment recording that `GetSeedersForCID`'s own `> unixepoch()` filter
  makes the `ExpiresAt=0` sentinel unobservable (it never arises: the
  announcer stamps a TTL on every write).
- Verified: `go vet ./...`, `go build ./...` (+ `-tags nop2p`, + wasm),
  `go test -count=1 ./...` green full-tree (one parallel-run flake in
  `TestInitDoesNotBlockOnPumpDials` reproduced nowhere in isolation — the
  shutdown-handshake race, not the port), `go list -deps ./cmd/hyfae_ffi
  ./pkg/v3/...` prints no `pkg/store`, migration tests green including
  idempotency, erddoc gate green after the regen.

## Acceptance

- `go list -deps ./cmd/hyfae_ffi ./pkg/v3/...` prints no `pkg/store`.
- The block store still finds a block written before the upgrade, and a peer
  that had routes before the upgrade still has them after (`p2p_route` rows
  carry the peer's learned topology; `wantlist_cache` is disposable).
- `go test ./...` green, plus the replacement e2e test from ticket 02's open
  question, written against v3.
