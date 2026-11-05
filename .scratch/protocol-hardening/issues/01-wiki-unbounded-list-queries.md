# 01: paginate wiki's unbounded list queries

Type: task
Status: open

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
