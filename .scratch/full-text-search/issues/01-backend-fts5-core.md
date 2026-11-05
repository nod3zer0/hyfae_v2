# 01: FTS5 core — fix the build tag, add the schema, local search

Type: task
Status: open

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
