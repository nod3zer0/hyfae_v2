# 01: Hot engagement reads and per-root comment counts

Type: task
Status: done

Repository layer only. Three grouped "hot" queries (comments joined to
kind-1 roots, ratings, reposts — each windowed by since, floored by
minCount, bounded by limit), `TouchPostRead` (UPDATE read_at), the
`NewCommentsSinceRead` join (post_reads x comments, per-viewer-local),
`CommentCounts` (json_each grouped const, feed-path-only like ReadSet),
and `CountCommentsByRootAuthor`. Interfaces: NoteRepository.CommentCounts
+ HotCommented, RatingRepository.HotRated, RepostRepository.HotReposted,
PostReadRepository.ActivitySinceRead. Shared types EngagementCount and
ReadActivity.

Tests: mark-read touch semantics, activity-since-read counting only
newer comments, comment-count empty guard, hot floor/window, hot
reposted floor/window.

Commit: `feat(repository): hot engagement reads and per-root comment counts`
