# 02 — Objects census: post.trendingObjects

`Type: task` `Status: resolved`

Mirror `post.trendingTags` (48h window, busiest first, blocked struck):
counts per held note of `r` tags and imeta SHA256s. Response rows carry a
kind (`url` / `sha256`), the normalized value, and the held-post count.
Repository query + module operation + tests.

## Answer

Done. `CountPostsPerURLSince` + `CountPostsPerSHA256Since` (sqlc,
`queries/objects.sql`), merged Go-side in `sqlNoteRepo.TrendingObjects`
(busiest-first, blocked flagged), op `post.trendingObjects`. Tests:
`sql/objects_test.go` (TestObjects_CensusSliceAndBlocks),
`post/objects_test.go` (TestObjects_CensusSliceBlock).
