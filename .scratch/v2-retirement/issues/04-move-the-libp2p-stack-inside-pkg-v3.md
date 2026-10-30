# 04: Move the libp2p stack inside `pkg/v3` and retire `hyfae.db`

Status: resolved (2026-10-30)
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

## Amendment (2026-10-30, execution)

**Move.** `pkg/swarm`, `pkg/relay`, `pkg/yggdrasil` are now
`pkg/v3/network/p2p/{swarm,relay,yggdrasil}` (jj recorded the renames, all
files content-identical). Every import in the tree was sed-rewritten, and the
`oldswarm` alias went with them: all six importers (modules/swarm/swarm.go,
livepeers.go, host_hook_test.go, cmd/hyfae_ffi/{wire_swarm,live_e2e_test},
cmd/mediaspike) now alias the package `p2pswarm`. `go build ./...` and
`go vet ./...` green after the move.

**Deletions.** `pkg/store` is gone outright (the grep-then-rm confirmation
showed only self-references), and so are all five ERD-swarm artifacts
(`docs/ERD-swarm-notes.md`, `ERD-swarm.mmd`, `ERD-swarm.svg`, `ERD-swarm.png`,
`ERD-swarm-white.png`). The Makefile's `erd`/`docs` targets emit one diagram
now, the `pkg/erddoc/freshness_test.go` case list dropped the legacy entry,
and `cmd/erddocgen`'s usage comment documents the one-database invocation.

**hyfae.db back-up decision (plan step 3).** The copy step stays permanently,
and `hyfae.db` itself is never deleted. `MigrateLegacyP2P` opens the legacy
file READ-ONLY and no-ops in milliseconds when it is absent, so there is no
cost to keeping the back-up path alive forever and no version of "clean" that
justifies removing a user's pre-upgrade data directory file from code. The
decision is written into `migrate_legacy.go`'s doc comment.

**Doc re-points.** `docs/route-discovery.mmd` and
`docs/p2p-routing-protocol.mmd` headers now cite
`pkg/v3/network/p2p/swarm/...` and the P2P-swarm group of `ERD.mmd`;
`docs/ERD-notes.md`'s header describes the two-database world in the past
tense (ERD.mmd regenerated with it); `docs/v3-class-diagrams.md` and the
forward-looking `docs/store-and-forward-design.md` (where the `relationship`
table mention became `follow_edges`) point at the new paths. Code comments
that keep `pkg/store` mentions do so only as provenance ("ported from",
"the same convention ... used") — history, not dangling references.

**Gates.** `go vet ./...`, `go build ./...`, `go build -tags nop2p ./...`,
the js/wasm build of `cmd/hyfae_ffi`, and the freshness gates
(`go test ./pkg/erddoc/ ./pkg/v3/ -run 'TestArchitectureDoc|TestERD'`) are
green; the full `go test -count=1 ./...` run is green as well (pipefail
guarded — the only non-`ok` lines are ten `no test files` packages).

## Acceptance

`find backend/pkg -maxdepth 1 -type d` lists only `v3` plus the four shared
libraries (`blobfile`, `chunking`, `rtc`, `sealedkey`) and `erddoc`. Nothing in
the tree imports a package that the v3 engine does not construct.

Deviation (2026-10-30): the listing also shows `hyfsim` and `localrelay` —
both entered the tree after this ticket was written (relay-testbench and
lvp-finishing work), neither is part of the retired stack, and the
no-stray-imports half of the criterion holds: `go list -deps` over the
ffi/v3/mediaspike binaries prints no `pkg/{store,swarm,relay,yggdrasil}`.
