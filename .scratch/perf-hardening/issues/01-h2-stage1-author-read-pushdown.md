# 01: H2 stage 1 — per-author read pushdown (kind, tag join, limit, cursor)

Type: task
Status: implemented (in this working copy), with stage 2's tag join pulled forward (a Go-side tag
filter starved the bounded page when the newest rows carried other tags —
the same-second shelf fixture proved it). Backend: four sqlc reads —
`ListNotesByAuthorKindLimited`, `ListNotesByAuthorTagLimited` (note_tags
join), and their `Before` cursor variants — replacing the per-author
unbounded `ListByAuthor` + Go filtering + truncation; the page bound is
`limit`+1 (the overflow row is what the cursor pagination reads, same
shape as the unbounded read gave the module); the merged sort keeps the
newest globally. Note: sqlc v1.30's SQLite analyzer corrupts generated
output when query comments carry multi-byte UTF-8 (an em-dash shifted its
byte offsets, inserting `C;` and truncating neighbors — diagnosed by
bisection, fixed by keeping all sqlc comments ASCII; recorded here for
every future comment). Tests: the bounded-read repository fixture
(kind/limit/author scope), the two shelf-cursor suites green, post +
moderation suites green.

Design: perf-hardening spec, audit H2 (staged pushdown).

## Verification

- `TestNotes_ListByAuthorKindLimitedBoundsAndScopes` (repository/sql).
- `TestPost_AuthorShelfOlderCursorKeepsSameSecondPosts`,
  `TestPost_AuthorShelfCursorIncludesAlreadyReadPosts` (cursor
  pagination through the bounded read).
- post + moderation suites green under `-tags sqlite_fts5`.
