# Map: cold-tag-and-discovery-scroll

## Notes

Two follow-up runtime issues from the user's 2026-09-28 live test of
the trust-surfacing + implicit-endorsement stack: a freshly pinned
tag stays empty until the user or a friend posts under it, and the
Discovery feed's scroll shows no new posts. The fix pair is a
day-zero bootstrap fallback for cold tag reads (Publish's empty-plan
rule, applied to reads that opt in) and offset paging for the
discovery ring end to end (backend cursor, controller loadMore,
scroll trigger in the feed screen).

## Tickets

- [01-bootstrap-fallback-and-ring-paging](issues/01-bootstrap-fallback-and-ring-paging.md)
  — done 2026-09-28: Filter.FallbackToBootstrap + ConnectionManager.Query
  fallback + widenThinTagFeed opts in and reports the seeds;
  DiscoveryFeedRequest.Offset + controller loadMore/append-with-dedupe
  + the Discovery slice's scroll trigger. Ticket 20's cold-tag-dials-
  nothing rule overruled per the user's "benefit of the doubt" call,
  reasoning recorded in the ticket and in each updated test.
- [02-wantlist-timeout-tag-fetch-limit-filter-sheet](issues/02-wantlist-timeout-tag-fetch-limit-filter-sheet.md)
  — done 2026-09-28: wantlist.broadcast enqueues off the request path
  (unreachable relays were blowing the 4s UI timeout from inside the
  scroll handler), widenThinTagFeed's fetch bounded to maxFeedLimit
  (was ingesting the relay's whole tag history), and the filter sheet
  live-applies its dials (scrollable, no commit step, FAB shows the
  active state).
