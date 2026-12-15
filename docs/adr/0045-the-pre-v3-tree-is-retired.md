# The pre-v3 tree is retired: one engine, one database

Date: 2026-10-30
Status: accepted
Number: 0045 — filed as 0040, renumbered 2026-11-04 when a code-quality
    review found the key-custody line had already claimed 0040 three days
    earlier. Earlier text citing "ADR 0040" about the pre-v3 retirement
    means this document; 0040 is key-backup-to-the-platform-vault now.

## Context

ADR 0001 set the migration route — v3 grows upward module by module and
the live tree is retired once everything it covered has been ported —
with one exception: `pkg/swarm` (Yggdrasil, libp2p, Bitswap, CID) was
excluded from supersession as real, working infrastructure with nothing
in v3 to replace it. By 2026-10 the four feature slices were all in v3
(`pkg/v3/modules/*`), and what remained outside was exactly the
exception and its storage: `pkg/{swarm,relay,yggdrasil}` plus
`pkg/store`, the second SQLite database (`hyfae.db`) they owned. The app
was running one engine but paying for two package worlds, with the FFI
surface split across both.

`pkg/store/db.go` documented why the split could not simply be
abandoned: `hyfae.db` holds the node's libp2p/Yggdrasil identity, the
peer address book and the learned block routes — dropping the file
re-keys every existing node (changing its PeerID and orphaning every
announced address) and throws away the routing topology the swarm spent
its uptime learning. So the choice was never "delete the old tree"; it
was "port it or keep it".

Also retired with the same change: `cmd/httpapi` and `cmd/testbench`,
the pre-v3 engine's two frontends, which ADR 0020 described as equally
thin frontends over one dispatch contract and which
`.scratch/common-vision/issues/13` confirmed would stay for dev/testing.

## Decision

**The exception is closed.** The libp2p stack moved inside the tree it
serves: `pkg/{swarm,relay,yggdrasil}` are now
`pkg/v3/network/p2p/{swarm,relay,yggdrasil}`, aliased `p2pswarm` etc. at
call sites. Their storage moved onto the v3 seam rather than beside it:
the eight surviving `p2p_*` tables live
in `pkg/v3/repository/sql/schema.sql` behind a `P2P()` accessor on
`repository.Store`, and `pkg/store` is deleted outright. ADR 0001's
exclusion is hereby discharged — the swarm was not superseded, it was
absorbed; the migration ADR's route is complete.

**One database.** The engine opens `hyfae_v3.db` and nothing else.
`MigrateLegacyP2P` reads the legacy `hyfae.db` exactly once, READ-ONLY,
on first boot: it adopts `p2p_identity` only when the v3 row is absent
(re-keying is the failure mode the whole port existed to avoid), adopts
the five user-intent settings keys (`ygg.ed25519_seed`,
`swarm.enabled`/`port`/`role`, `blossom.enabled`) only where unset, and
upserts six tables — blocks, peers, peer addrs, routes, seeders,
reputation. It is deliberately permanent: when the legacy file is
absent the migration is a millisecond no-op, so the copy step has no
sunset date, and `hyfae.db` itself is never deleted from a user's data
directory — it is the upgrade's only undo.

**The refused alternative — keeping `hyfae.db` beside `hyfae_v3.db` —
was rejected on three grounds.** (1) Two live databases meant two
schema migration paths and two ERDs for one engine; the swarm module
already opening its own `store.DB` was the shape that kept the split
alive. (2) The swarm plane's referents (peers, routes, seeders keyed by
pubkey) are the same social graph the v3 store owns, so the split
forced joins-by-hand across SQLite files — `FriendPeerAddrs` and the
common-follows route filter were already doing it — with no foreign
keys possible across the boundary. (3) Nothing about the swarm's
storage needs differed: the port touched thirty call sites and changed
zero query semantics, which is the strongest evidence the second
database was historical accident, not design.

**Row-level verdicts.** Most rows carry forward; one table does not.
`p2p_ledger` keeps its v3 schema and queries but the migration carries
zero rows — the legacy writer was never wired, so its contents were
zeros nothing had read; building the Bitswap accounting that would
write it is its own future ticket, and no data was lost by not moving
what was never observed. `wantlist_cache` and `p2p_upload` were dropped
outright: the first is rebuilt from live Bitswap state at runtime, and
the second tracked a per-upload concept that died with the pre-v3
storage split.

**The HTTP frontend is gone, not deferred.** `cmd/httpapi` died with
the pre-v3 engine it fronted, which moots two earlier statements: ADR
0020's "adding auth middleware later requires no change to its current
shape" and common-vision 13's "costs nothing extra to maintain … useful
for dev/testing without the Flutter app" were true of a living server;
authenticated remote/multi-device access remains a named future
direction, to be designed against the v3 engine if it returns, not
preserved through a dead binary. Both documents keep their original
reasoning with a pointer here.

## Consequences

- `find backend/pkg -maxdepth 1` shows one product tree (`pkg/v3`) plus
  the shared libraries every tier uses (`blobfile`, `chunking`, `rtc`,
  `sealedkey`) and the sim/doc tooling (`hyfsim`, `localrelay`,
  `erddoc`). Nothing in the tree imports a package the v3 engine does
  not construct.
- The browser tier still builds: the `nop2p` tag compiles stub twins of
  the moved packages, and the js/wasm build never imported the swarm
  plane to begin with.
- One ERD survives (`docs/ERD.mmd`, regenerated from the now-52-table
  schema); the ERD-swarm diagram, its notes and renders are deleted
  with the schema they described. The `pkg/erddoc` freshness gate and
  the Makefile's `erd`/`docs` targets collapsed to one diagram.
- `docs/archive/product-vision.md` and `docs/archive/topic-graph-architecture.md` now
  name v3 paths (or mark deleted ones as pre-v3 history) instead of
  pointing readers at `pkg/{wiki,network,rendezvous,twitter,reddit,comment}`.
- What a reader must not do: cite ADR 0001's "exception" as current
  intent, or follow `docs/adr/0012`'s "`pkg/swarm` is kept as-is" as a
  reason not to touch the swarm's new home. `pkg/v3/network/p2p/swarm`
  is ordinary v3 code now, subject to the same seam as everything else.
