# 04: Move the libp2p stack inside `pkg/v3` and retire `hyfae.db`

Status: open
Blocked by: 03

## Question

Once the swarm module's storage goes through `repository.Store`, the remaining
reason `pkg/{swarm,relay,yggdrasil}` sit outside `pkg/v3` is history. Where do
they go, and what has to be regenerated when they move?

## Plan

1. `git`-visible move (jj records it as a rename) of `pkg/swarm`, `pkg/relay`,
   `pkg/yggdrasil` under `pkg/v3/` — suggested `pkg/v3/network/p2p/` with the
   three as subpackages, since `pkg/v3/network` already owns the relay plane and
   this is the second transport next to it. The `oldswarm` alias in
   `pkg/v3/modules/swarm/swarm.go` disappears with the move.
2. Delete `pkg/store` outright. `pkg/store/dbgen` has one outside reference
   left after ticket 02 (`pkg/testbench/e2e`, already gone) — re-run
   `grep -rn "pkg/store" --include="*.go" pkg cmd` to confirm before `rm`.
3. Retire `DataDir/hyfae.db`. `pkg/store.Open`'s schema-version reset disappears
   with it, so the identity copy from ticket 03 is the last thing that ever
   touches the file; say how long the copy step stays for back-up purposes.
4. Regenerate the diagrams. `pkg/erddoc` currently emits two targets from two
   DDLs — `docs/ERD.mmd` (v3) and `docs/ERD-swarm.mmd` (legacy
   `pkg/store/sql/schema.sql`). With the legacy DDL gone the second target and
   the `ERD-swarm.svg` asset go, and `docs/route-discovery.mmd` plus
   `docs/p2p-routing-protocol.mmd` need their provenance headers re-pointed at
   the new paths (both cite `pkg/swarm/…` file names today).
5. Re-check the gates that anchor to these paths:
   `pkg/v3/archdoc_test.go` (`docs/v3-class-diagrams.md`'s `%% @src` lines) and
   `pkg/erddoc/freshness_test.go`. Both fail by name, not silently.

## Acceptance

`find backend/pkg -maxdepth 1 -type d` lists only `v3` plus the four shared
libraries (`blobfile`, `chunking`, `rtc`, `sealedkey`) and `erddoc`. Nothing in
the tree imports a package that the v3 engine does not construct.
