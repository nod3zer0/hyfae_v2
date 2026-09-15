# 11: Unify discussion onto comments

**What to build:** One comment primitive for discussing or arguing about anything — a post, a wiki article, or another comment — replacing every other ad hoc reply mechanism. A comment is freeform at write time: no required stance field, no mandatory source/citation. Comments become a first-class tag-credit target exactly like posts: rating a comment updates the commenter's per-tag trust the same way rating a post does (ticket 08's mechanism extends to reach comments, not a second parallel mechanism).

**Blocked by:** 08

**Status:** done

- [x] A comment can be created on a post, on a wiki article, and on another comment, using the same mechanism in all three cases.
- [x] No separate, bespoke reply mechanism remains for posts specifically — any old post-only reply path is removed, not kept alongside the unified one.
- [x] A comment can be rated the same way a post can, and rating it updates the commenter's per-tag trust.
- [x] Nothing about the comment-creation flow requires a stance, source, or citation field.

## Done

Built `pkg/v3/modules/comment`, the one primitive for discussing or arguing about anything (a post, a wiki article, or another comment). It never learns what kind of thing its root is — `CreateRequest.RootID` is opaque to it, so wiki articles get comment support for free the moment they're stored as `network.Note`s, with no comment-side change needed.

**Wire format.** Reused the pre-v3 `pkg/comment`'s own NIP-22 (kind 1111) shape rather than inventing a new one: uppercase `E`/`K`/`P` tag the thread root (event id, kind, author), lowercase `e`/`k`/`p` tag the immediate parent. Fixed one real bug during the port: the old code always set lowercase `k` to the *root's* kind even for a nested reply; `handleCreate` now resolves the actual parent's kind by looking the parent up when it differs from the root.

**Rating integration required zero changes to `rating.go`.** A comment copies its root's tags verbatim at creation and at ingestion, so `rating.rate(postID=<comment's ID>)` already works — the rating module only ever needed a `network.Note`'s `Author` and `Tags`, and never knew or needed to know whether the note it's rating is a post or a comment. `TestComment_CanBeRatedExactlyLikeAPostWithNoChangesToRating` proves this end to end.

**Storage.** `network.Note.ReplyTo` existed since ticket 07 but was never persisted. Added `root_id`/`parent_id`/`parent_author` columns to `notes`, a `ListByRoot` query/repository method (oldest-first — the natural reading order for a discussion, unlike every other `List*` here), and wired `Save`/`Get` to round-trip `ReplyTo`.

**Criterion 2 (no bespoke post-reply path) was already satisfied going in:** `post.go` never had its own reply mechanism — posts were always top-level-only — so there was nothing to remove.

**Self-caught before review:** tag inheritance meant a comment now carries its root's tags, so `post.feed`'s tag lookup (`ListByTag`) would have surfaced comments alongside posts sharing a tag. Caught this while implementing and added a regression test before it ever reached code review.

**Code review findings, all fixed with regression tests:**
1. `handleCreate` never validated that `ParentID` actually belonged to the thread rooted at `RootID` — a caller could point two unrelated threads at each other, producing a wire event with a false "replying to X" attribution. Now rejects a parent whose own `ReplyTo.Root` doesn't match the requested root.
2. `ingestComment` treated every error from `Notes().Get` (not just "not found") as "root unknown" and silently dropped the comment — a transient storage error would permanently and silently lose a legitimate comment. Now only swallows `repository.ErrNotFound`; any other error propagates so the engine logs it.
3. `schema.sql`'s `CREATE TABLE IF NOT EXISTS notes` is a no-op against a database file created before this ticket, and the new `CREATE INDEX ON notes(root_id)` that follows it would then fail outright against that pre-existing table. Added `ensureNoteThreadColumns` (the same `PRAGMA table_info` + `ALTER TABLE ADD COLUMN` convention `pkg/store`'s own `ensureRawEventColumn` uses), run before schema application.
4. The comments-in-the-tag-feed bug was patched per-consumer in `post.go` rather than at the repository layer that actually produces the mixed-kind result, so any future `ListByTag` consumer would silently reproduce it. Moved the fix to the source: `ListByTag` now takes a `kind` parameter and filters in SQL; `post.go`'s manual post-hoc filter loop was removed as redundant.
5. `ingestComment` resolved `E`/`e`/`p` tags via `Tags.Find` (first occurrence), while the ported `ParseComment` this was based on resolved the same tags via a full loop (last occurrence wins) — a behavioral drift for any third-party NIP-22 client that emits duplicate context tags. Switched to the same last-match-wins loop.

All new/changed code covered by tests; full `pkg/v3/...` suite plus a whole-backend `go build`/`go vet`/`go test` pass green, with `-race` clean across every changed package tree (`comment`, `post`, `repository/sql`, `standard`).
