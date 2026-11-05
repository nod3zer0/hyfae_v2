# 01: FTS5 core — fix the build tag, add the schema, local search

Type: task
Status: resolved

## Context

See `../spec.md`. This is the backend-local half: a working, FTS5-backed
`search.query` for posts and wiki articles on one node, no network
component yet (that's ticket 02).

## Decision

1. **Fix the build-tag problem at its root**, rather than re-litigating the
   driver choice (already settled: keep `mattn/go-sqlite3` — a real
   benchmark check found switching to `ncruces/go-sqlite3` for driver unity
   costs ~20-50% local query/insert performance at realistic scale, not
   worth it just to drop a build tag):
   - Centralize `sqlite_fts5` in one place (a Makefile variable, or
     equivalent) that every build and test invocation inherits from —
     `backend/Makefile`, the FFI build steps, `cmd/apidocgen`, and the test
     runner all need to agree, not each remember independently.
   - Add a startup-time (migration-time) check: attempt
     `CREATE VIRTUAL TABLE ... USING fts5(...)` and fail the whole boot
     loudly with a clear, specific error if it's not available — a missed
     tag anywhere becomes an immediate, obvious failure, not a silent one.
2. **External-content FTS5 tables** for posts and wiki article revisions —
   index only, referencing the existing content-bearing rows by id, no
   duplicated text. Comments are explicitly NOT indexed.
3. **SQL triggers**, not app-level dual-writes, keep the FTS index in sync
   on insert/update/delete of the underlying post/revision rows.
4. **One dedicated, clearly-labeled file** for the hand-written FTS
   queries (sqlc can't parse FTS5 syntax) — e.g.
   `backend/pkg/v3/repository/sql/fts.go`, written directly against
   `database/sql`, with a comment marking it as the deliberate exception to
   "everything goes through sqlc."
5. **Plain bm25 ranking** — no trust-weighting in this ticket.
6. `backend/pkg/v3/modules/search/search.go`: add a real content-search
   scope (posts, articles) alongside the existing `people`/`tags`/`articles`
   (name-only) scopes — or extend `articles` to use the new FTS index
   instead of its current `LIKE` query, and add a new `posts` scope that
   didn't exist before.

## Out of scope

- Any network/want-list component (ticket 02).
- Any consent-gate/UI work (ticket 03).
- Comments, semantic/embedding search, trust-weighted ranking.
- Switching the native SQLite driver.

## Testing

A missing `sqlite_fts5` build tag fails the build loudly at startup/migration
time, not silently at first use. A post or wiki article containing a given
phrase is found by `search.query`'s content scope; one that doesn't contain
it is not. Editing/deleting a post or publishing a new wiki revision updates
the FTS index without an explicit application-level write (proving the
trigger, not app code, keeps it in sync). Results are ordered by bm25
relevance.

## Closeout

- Added shared `backend/go.mk` configuration, inherited by the root and
  backend Makefiles, so native builds, tests, FFI builds, and generators all
  receive `sqlite_fts5`. `NewStore` now initializes and probes both FTS5
  tables, failing startup with a specific build-tag diagnostic if FTS5 is
  unavailable.
- Added external-content post and wiki revision indexes with trigger-owned
  insert/update/delete maintenance and one-time backfill. Post indexing is
  restricted to kind 1, including direct kind transitions; comments are not
  indexed. Raw FTS SQL is isolated and documented in
  `backend/pkg/v3/repository/sql/fts.go`.
- Added literal whitespace-separated term queries, bm25 post ranking, and
  newest-matching-revision-per-article wiki results. The `search.query`
  module now has a `posts` scope and its existing articles scope uses FTS.
- Verified with
  `GOFLAGS=-tags=sqlite_fts5 go -C backend test ./pkg/v3/repository/sql ./pkg/v3/modules/search`,
  `make -C backend build`, browser-engine WASM compilation, and API
  documentation regeneration. Tests include direct-SQL insert/update/delete,
  kind transitions, trigger maintenance, migration backfill, literal FTS
  metacharacters, ranking, and response scopes.
- Deliberately running the repository FTS test with `GOFLAGS=` produced the
  expected startup error: `initialize full-text search: SQLite FTS5 is
  required for notes_fts; native Go builds must use the sqlite_fts5 build tag
  (use the repository Makefiles): no such module: fts5`.
- Full `GOFLAGS=-tags=sqlite_fts5 go -C backend test ./...` passed all other
  listed packages but remains red in two pre-existing, unrelated ERD checks:
  `flag_votes` has no ERD group, and 51 entities are rendered for 52 schema
  tables. This ticket did not modify `schema.sql` or the ERD notes.
