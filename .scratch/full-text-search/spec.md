# Full-text search for posts and wiki articles

## Problem

No full-text search exists today. Wiki search is a plain SQL `LIKE
'%query%'` substring match; post search is tag-prefix matching only, with
no content search at all (`backend/pkg/v3/modules/search/search.go`'s own
comment: "posts-by-content is recorded fog on the map, not a scope").

FTS5 was already explicitly considered and rejected once
(`.scratch/lvp-implementation/issues/19-wiki-discovery-curation.md`,
`.scratch/feature-gap-analysis/discussion.md`), for two reasons: the native
build's driver (`mattn/go-sqlite3`) only compiles FTS5 behind a
`sqlite_fts5` build tag every consumer (tests, the FFI Makefile, the
API-doc generator) has to remember to set, with a missed tag silently
breaking it at runtime; and `sqlc` can't parse FTS5 syntax (`MATCH`,
`bm25()`, `rank`), so FTS queries can't go through the normal generated-
query pipeline.

A design-review grilling session (2026-11-05) re-examined this. A driver
unification (switching native to `ncruces/go-sqlite3`, already used by the
WASM build, which has FTS5 with no build tag) was considered and rejected
after checking real benchmark data: mattn is measurably faster at realistic
local-database scale (~53% faster inserts, ~21% faster queries at 200
users/20K articles/400K comments, per `cvilsmeier/go-sqlite-bench`). The
original rejection reason — a forgettable build tag — is fixable directly
without that cost.

## Decision

- Keep `mattn/go-sqlite3` for the native build. Fix the build-tag problem
  at its root: centralize `sqlite_fts5` in one place every build/test
  invocation inherits from, and add a startup-time check that fails loudly
  if FTS5 isn't actually compiled in, converting a silent miss into an
  immediate, obvious one.
- Full-text search covers posts and wiki article revisions. Comments are
  explicitly excluded — low value out of thread context, not worth the
  index space.
- External-content FTS5 table (index only, no content duplication), synced
  by SQL triggers, not app-level dual-writes.
- Hand-written FTS queries live in one dedicated, clearly-labeled file
  outside the sqlc-generated code.
- Plain bm25 ranking for v1; trust-weighted re-ranking is separate future
  work.
- Semantic/embedding-based search (Model2Vec, already used for tag
  suggestion) is explicitly out of scope — unvalidated for whole documents,
  no ANN index, a separate future-work idea.
- Full-text search extends to the want-list protocol the same way the
  existing profile-name search does: a content-search want, answered by
  peers running the query against their own local FTS index, is one more
  instance of the same two-phase discovery/fetch mechanism, not a new
  protocol.
- A one-time, explicit user consent gate covers *every* action that
  publishes a want-list (both this feature and the existing ID-based "ask
  network" buttons from relays-as-trackers ticket 21) — "this is public,
  send it?" — plus a general public-network disclosure added to the
  existing first-run onboarding tour.

## Consequences

Three tickets: `01` backend FTS5 core (driver/build-tag fix, schema,
local search), `02` want-list protocol extension (distributed/network
search), `03` frontend (consent gate across all want-list-publishing
actions, onboarding disclosure, search UI). `02` depends on `01`'s schema
existing; `03`'s consent-gate half is independent of both and could land
first.
