# 03: Give the P2P schema a home behind `repository.Store`

Status: open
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

## Acceptance

- `go list -deps ./cmd/hyfae_ffi ./pkg/v3/...` prints no `pkg/store`.
- The block store still finds a block written before the upgrade, and a peer
  that had routes before the upgrade still has them after (`p2p_route` rows
  carry the peer's learned topology; `wantlist_cache` is disposable).
- `go test ./...` green, plus the replacement e2e test from ticket 02's open
  question, written against v3.
