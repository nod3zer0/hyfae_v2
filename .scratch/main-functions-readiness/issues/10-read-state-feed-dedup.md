# 10: Read state — the feed never re-serves what you already read

Type: feature
Status: resolved

## Question

The user's report: "we should remove posts users have already read
from feed as it does not make sense for them to view it more than
once." Nothing records what a viewer has read, so every feed fetch
re-presents the same newest-first page — in the app a re-served
timeline, in hyfae-sim personas re-reading the same top-10 every turn
(the fame4-short run's crowding-out had this re-serving half: the
vote affordance renders on a flagged post's feed row, and the same
rows crowded out everything else).

Stakeholder decisions (2026-10-19, before planning):

- **Read = viewport impression.** The client reports what it actually
  rendered; feed delivery never implies read (the FFI boot warm-up
  reads a feed no human saw — delivery-side marking would poison
  every feed with a phantom first impression).
- **Drop, but fall back when fresh runs out.** Read posts leave the
  feed while unread posts can fill the page; when they cannot, read
  posts return behind the unread ones rather than the feed going
  empty. A starved feed was named the harder failure.

## Decision

ADR 0031 (`docs/adr/0031-read-state-is-viewer-local-and-impression-
reported.md`). Per-viewer local `post_reads` table (no FK, the
note_origins reasoning), explicit `post.markRead` op (idempotent,
first impression wins, empty list is a no-op), every feed branch
dropping read posts at ADR 0030's pre-cap seam with the fallback
re-admitting them stamped `Read`, `FeedRequest.IncludeRead` as the
profile-style opt-out, and hyfae-sim's observation reporting its
rendered ids (the prompt is the viewport) while snapshot/report/MCP
reads never mark.

## Implementation (2026-10-19)

- `post_reads` table in schema.sql; `queries/read_posts.sql`
  (`SavePostRead :execrows`, insert-or-ignore); adapter
  `sql/read_posts.go` with the per-id MarkRead loop and the raw
  `json_each` ReadSet batch query (notes.go's
  notesReferencingSQL precedent, empty-input guarded);
  `repository.PostReadRepository` + `Store.PostReads()`.
- `post.markRead` op (`MarkReadRequest{PostIDs}` →
  `MarkReadResponse{Marked}`); `FeedRequest.IncludeRead`;
  `PostWithEngagement.Read`; `dropRead` pre-cap pass in all three
  handleFeed branches (authors, All, tag — one call covering the
  builder and recency tag paths); `stampRead` beside `markBlurred`;
  `capFeed`'s limit normalization factored into `feedLimit` for the
  fallback threshold. Fail-open on store error (the isMuted
  precedent).
- apidoc + frontend manifest regenerated (`apidocgen -out
  ../frontend/BACKEND_API.md -ops-out ../frontend/BACKEND_API.json`
  and `-out pkg/v3/API.md`); Dart contract gains the `postMarkRead`
  constant. The Flutter viewport-impression wiring — which posts
  count as full-view — is the open frontend follow-up this ticket
  leaves to a frontend-scoped ticket.
- hyfae-sim `observe` reports rendered ids best-effort after the
  render loop; snapshot/report/MCP untouched by decision.

Tests: `pkg/v3/modules/post/read_test.go` (drop from all four feed
surfaces, fallback fills the page with Read stamps, IncludeRead
bypass, idempotent re-report, empty-list no-op, delivery-never-marks);
`pkg/v3/repository/sql` unchanged set green; hyfsim
`TestBrain_ObservationMarksReadAndRotatesTheFeed` (first observation
marks its ten, the direct metric read between observations still
sees the two it dropped — twice, proving plain reads never mark —
and the second observation rotates the page).
