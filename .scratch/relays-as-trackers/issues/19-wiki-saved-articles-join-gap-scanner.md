# 19: saved wiki articles join the proactive backfill gap-scanner

Type: task
Status: done

## Context

A design-review grilling session (2026-11-04) found `DetectGaps`
(`backend/pkg/v3/network/backfill.go:52-88`) only scans for dangling
reply/root references and per-author paging cursors — it never touches the
`DTag` field, even though `WantList`'s schema already supports a
parameterized-replaceable-event want for exactly this case. Wiki has a
saved/bookmarked concept (`SaveRequest`/`UnsaveRequest`/`ListLibrarySaved`,
`wiki.go:524-556,1133-1155`, and per ticket 15, saved articles are a
permanent local pin), but it's never fed into the proactive scanner.
Today, a missing revision for a saved article is only recovered
synchronously, on-read, via `widenThinArticle` (`wiki.go:883-915`) — a
direct bootstrap-widened query, not the two-phase want-list protocol real
posts/comments get, and only triggered by `handleListRevisions` finding
zero local revisions at read time.

## Decision

Feed saved articles into `DetectGaps` using the `DTag` field, gated on
actual staleness/absence — mirroring `widenThinArticle`'s existing "zero
local revisions" trigger condition — not unconditional re-asking of every
saved article on every sweep. Flood-control ticket 01 caps the damage of
over-asking, but shouldn't be relied on as the only throttle; gate on real
need.

## Scope

- `backend/pkg/v3/network/backfill.go`: extend `DetectGaps` to also scan
  the caller's saved-articles list (needs a read hook into
  `wiki.ListLibrarySaved` or equivalent — check whether `Backfill` already
  has a suitable interface seam into another module's data the way it
  reads post/comment state, or whether one needs adding, following this
  codebase's "resolved as sibling, no cross-module import" convention).
- For each saved article with zero or clearly-stale local revisions,
  construct a closed `WantList` (`DTag` populated) — this is a *closed*
  want per ticket 12's terminology (a specific named d-tag/revision is
  being asked for), so it participates in the retraction rule: once the
  revision is held, retract it, same as any other closed want.
- Do not change `widenThinArticle`'s on-read synchronous path — it stays as
  the immediate fallback for a cold read; this ticket adds the proactive
  background path alongside it, not instead of it.

## Out of scope

- Any change to how wiki resolution/endorsement/merge works.
- Non-saved articles — this is specifically about the pinned/saved set,
  consistent with ticket 15's "saved = permanent, protect it" tier.

## Testing

A saved article with zero local revisions gets picked up by the next
`DetectGaps` sweep and produces a closed want-list for its `DTag`. Once the
revision arrives, the want retracts (per ticket 12's closed-want rule). A
saved article that already has its revision held is not re-asked.

## Comments

Implemented. The cross-module read seam, per the ticket's own question:

**`network.SavedArticleSource`** (`backend/pkg/v3/network/backfill.go`) is
a new, narrow, primitive-typed interface — `ListSavedArticles(ctx)` plus
`HasRevision(ctx, author, dTag)` — resolved as an optional sibling via
`SetSavedArticles`, the exact shape `SetDirectFetcher`/`SetRelayRanker`
already use. `network` imports neither `wiki` nor `repository`; the
composition root (`cmd/hyfae_ffi/engine.go`'s new `savedArticleSource`
type) adapts `store.Wiki()` to it.

**A real design correction made mid-implementation, not anticipated by the
ticket**: the ticket assumed a d-tag's satisfaction could be checked
against `b.store` (Backfill's `ContentSource`), the same way an IDs want's
`unheld()` check already works. That's wrong — `Fulfiller.SetDTagSearcher`
(`cmd/hyfae_ffi/engine.go`) already documents that wiki revisions are
"excluded from the snapshot by design" and live only in `store.Wiki()`. A
`hasDTag` helper scanning `b.store.Snapshot()` would have silently never
matched anything, so a saved-article want would emit once and then never
retract, forever. Fixed by adding `HasRevision` to `SavedArticleSource`
itself (an I/O call into the wiki module's real store) and routing
`closedWantSatisfied`'s d-tag branch through it instead. This also
required restructuring `retractSatisfiedWants` to clone `closedWants`
and release `b.mu` before running satisfaction checks, since checking a
d-tag want is no longer a cheap in-memory read the way `unheld()` is —
holding the lock across a repository call would have serialized every
other Backfill operation behind it.

**`WantList.closed()`** (`events.go`) is extended from `len(w.IDs) > 0` to
`len(w.IDs) > 0 || w.DTag != ""` — a d-tag-only want is just as
satisfiable as an IDs want, by the same reasoning the ticket gives.
Checked all `WantList{...}` construction sites first (only the retraction
itself and `RequestReplies`'s RefEvents want exist today, neither sets
DTag) to confirm this widening has no effect on existing open-want
behavior.

**Dedup**: `fillSavedArticleGaps` checks `b.closedWants` for an
already-outstanding `(author, dTag)` pair before emitting, so a slow
answer doesn't get re-published every 2-minute sweep — tested explicitly.

**Not touched**: `widenThinArticle`'s on-read synchronous path, per the
ticket — this is a second, independent leg, not a replacement.

**Tests** (`backfill_test.go`): `TestBackfill_SavedArticleGapProducesClosedWant`
(emits once, not twice on a second sweep), `TestBackfill_SavedArticleWithRevisionNotReasked`
(a held revision is never asked for), `TestBackfill_SavedArticleWantRetractsOnceRevisionArrives`
(satisfaction via the wiki-store seam, not Backfill's own ContentSource).

**Verification**: `go build ./...`, `go vet ./...` clean across the whole
backend. `go test ./pkg/v3/network/... ./pkg/v3/modules/wiki/...` clean.
`go test ./cmd/hyfae_ffi/...` hit the already-documented pre-existing
port-contention flake (two test binaries racing for yggdrasil/libp2p port
4001, per ticket 13's report) on one run, passed clean on immediate
re-run — confirmed unrelated to this diff. Two sibling tickets (15, 18)
were mid-edit in the same working copy during this work and caused
transient whole-repo build breaks in unrelated packages (`modules/retention`,
`modules/rendezvous`); both resolved once those forks settled, confirmed
by isolating builds to this ticket's own packages throughout.
