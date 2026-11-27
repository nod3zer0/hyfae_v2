# 12 — Search by URL substring/host

`Type: task` `Status: resolved`

Search module: URL substring/host matching over `r` tags of held notes;
search screen surfaces matching posts. Tests.

## Answer

Done. `SearchPostsByURL` (raw pool query, LIKE-escaped fragment over
the note_urls junction, kind-scoped, discovered excluded), unioned
into the search module's posts section with the FTS results (URL hits
never outrank FTS relevance), PostHit carries `urls` and the row
subtitle names the matched hosts. Tests:
`sql/objects_test.go` (TestObjects_SearchPostsByURL).
