# 24: `rendezvous` module — coverage visibility and wantlist broadcast

**What to build:** A thin v3 module over internals that already exist, making
the product's stated differentiator visible. Relay convergence (CONTEXT.md: the
thing that distinguishes Hyfae from clients sitting on a fixed relay list)
currently has no UI signal at all: the Node Status "Relay Intelligence" card
calls `rendezvous.coverage.get`, gets `unknown module`, and `coverage_provider.dart`
swallows the timeout into "0 follows / 0% coverage" — indistinguishable from a
genuinely uncovered network. The backfill wantlist broadcast (`rendezvous.wantlist.broadcast`,
called from four sites in `backfill_status_provider.dart`) is equally dead, which
means archive-mode backfill — infinite-scroll tag backfill, the DAG inspector's
ghost-node fetch — never fires. Both capabilities are built and tested inside
`pkg/v3/network` (Rendezvous, coverage selection, `backfill.go`); neither has a
module wrapper.

**Blocked by:** None (can start immediately; the Dart side wants 22 first)

**Status:** open

- [ ] `rendezvous` module registered, exposing `coverage.get` and
      `wantlist.broadcast` via `module.Op[Req,Resp]`.
- [ ] `coverage.get` returns the shape the Dart provider already reads:
      `totalFollows`, `reachableFollows`, `coverageRatio`, `perRelay[]` with
      `relayUrl`/`coveredCount`/`uniqueCount`.
- [ ] `wantlist.broadcast` accepts the four payload variants the four call sites
      send (`tag-range`, `author-range`, `event`, `d-tag`) and reaches the
      existing wantlist machinery — note the machinery is *not yet wired*:
      `Backfill` is instantiated nowhere in `cmd/hyfae_ffi/engine.go`, so this
      box includes wiring the backfill into the engine build, not just wrapping
      a live instance.
- [ ] `API.md` regenerated; freshness test green.
- [ ] Dart: `coverage_provider.dart` and `backfill_status_provider.dart` cut over
      (on 22's EngineHelper base); the coverage card distinguishes "no data /
      engine error" from "0% coverage" instead of rendering zeros for both.
- [ ] `BackfillStatusBar` still cannot light up — its trigger is a
      `backfill_status` **push** which no v3 code emits. Out of scope here; it
      lifts with ticket 32. Note the gap in the provider, don't fake it.
- [ ] Live round-trip test: after following a test peer with a known outbox,
      `coverage.get` returns nonzero coverage; `wantlist.broadcast` of a tag-range
      is accepted (ack) and observable on the wantlist.

## Comments
