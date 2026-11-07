# 01: paginate wiki's unbounded list queries

Type: task
Status: resolved 2026-11-07

## Context

A protocol-design review (2026-11-04) found that several of wiki's SQL list
queries (`backend/pkg/v3/repository/sql/db/wiki.sql.go`) have no `LIMIT`,
unlike `listWikiArticleTrending`, which does:

- `listWikiRevisionsByArticle`
- `listWikiEndorsementsByArticle`
- `listWikiForkDescendants`
- `listWikiMergeRequestsByProposer` / `ByTarget` / `TargetingAuthor`
- `listWikiResolutionsByArticle`

`handleDag`, `handleResolveCurrent`, and `handleListMergeRequests`/
`handleMergeInbox` (`backend/pkg/v3/modules/wiki/wiki.go`) all materialize
these in full on every call. A sybil swarm minting unlimited free pubkeys
can spam `KindEndorsement`/`KindResolution`/`KindMergeRequest` events at
near-zero cost — correctly zero-weighted in the trust tally (a stranger's
vote is not evidence), but every such event is still stored forever and
rescanned on every future resolve/DAG read. This is a genuine compute and
storage DoS vector, distinct from flood-control ticket 01's emission-rate
limiting (which caps how fast one pubkey can publish, not how large a
single already-ingested result set can grow or how expensive reading it is).

## Decision

Add `LIMIT` to every query listed above, with pagination (cursor or offset,
whichever this codebase's existing paginated queries already use — check
`listWikiArticleTrending`'s own caller for the established pattern) rather
than a silent hard truncation that could hide real data from a legitimate
heavy-use case (a genuinely large merge inbox, a long fork chain).

## Scope

- `backend/pkg/v3/repository/sql/queries/wiki.sql` (or wherever these are
  defined before `sqlc generate`): add `LIMIT`/`OFFSET` parameters to each
  listed query.
- `backend/pkg/v3/modules/wiki/wiki.go`: thread pagination parameters
  through `handleDag`, `handleResolveCurrent`, `handleListMergeRequests`,
  `handleMergeInbox`, and whatever else calls the now-paginated queries.
  `handleResolveCurrent` specifically needs care: it's a correctness-
  sensitive read (picks which revision to honor), not just a display list —
  confirm pagination doesn't silently change the resolution answer by
  excluding a revision/endorsement that should have been considered. If the
  resolution algorithm genuinely needs the full unbounded set to be correct,
  that's a reason to cap at ingestion/trust-filtering time instead of at
  read time — flag this distinction explicitly when implementing, don't
  just bolt a LIMIT onto a correctness-sensitive query.
- Frontend: wherever these lists render (merge inbox, DAG view, endorsement
  list), add whatever "load more" affordance this codebase's existing
  paginated lists already use.

## Testing

A wiki article with far more endorsements/revisions/merge-requests than one
page's worth returns a bounded result set, not the full unbounded list.
`resolveCurrent`'s answer is unchanged by pagination for a normal (non-spam)
article — a regression test comparing paginated vs. the old unbounded
behavior on a realistic small dataset.

## Resolution

All seven listed repository reads now accept bounded `LIMIT`/`OFFSET`
parameters, with `rowid` tie-breakers that preserve insertion order for
same-second events. Public list operations default to 50 rows, cap a page at
200, and use a one-row lookahead to return exact continuation flags:

- `listRevisions` and `listMergeRequests` return `hasMore`. Revision pages
  progress newest-to-oldest while rows within each page remain oldest-first.
- `dag` has independent revision, fork, and resolution offsets/flags plus
  source-row counts, so duplicate fork/self-revision nodes do not corrupt the
  next offset. Continuation pages also emit the implicit revision edge into
  the preceding page, preserving lineage across the boundary.
- `mergeInbox` pages incoming and outgoing independently.
- The alternate-revision sheet, DAG, and both merge-inbox directions have
  load-more controls. Providers retain loaded rows when continuation fails,
  deduplicate appended DAG rows, and still decode old fixtures without the new
  optional fields. English and Czech load-more resources are included.

`resolveCurrent` and merge-lineage validation are not silently truncated:
bounded helpers consume every revision/endorsement page before resolving, and
hyfsim's merge forcing likewise pages complete lineage. This bounds each
individual read but deliberately does **not** claim constant total resolver
work or storage: total adversarial evidence remains an ingestion-budget
concern, as the ticket anticipated. A regression with 205 revisions and 201
endorsements selects an oldest trusted revision reached only on later pages.

Verification:

- `go test -tags sqlite_fts5 ./pkg/v3/...`: all v3 packages passed, including
  generated API-document freshness checks.
- Focused wiki, SQL-repository, and wiki-related hyfsim tests passed.
- `flutter test`: 743 tests passed, including revision, DAG, merge-inbox,
  second-page payload/deduplication, and visible DAG continuation regressions.
- Focused Flutter analysis of `lib/modules/wiki` and the edited wiki tests: no
  issues.
- `backend/pkg/v3/API.md` and `frontend/BACKEND_API.md` regenerated;
  `frontend/BACKEND_API.json` was regenerated and unchanged because it lists
  operations rather than field schemas.
- A full `go test -tags sqlite_fts5 ./pkg/hyfsim` run was attempted twice and
  failed both times in unrelated `TestRelayBackfillHealsDanglingThread`:
  `bob holds the thread from the start — the topology failed to reproduce the
  dangling shape` (`relaybackfill_test.go:257`). The focused wiki simulator
  tests passed; this relay failure is not claimed green.
- Browser-based rendered, responsive, canvas-accessibility, and target-size
  review was unavailable and remains unmeasured; widget/provider tests are
  not presented as a visual review.
