# 04: Resurface read posts that gained comments

Type: task
Status: done
Blocked by: 02

The read pass grows a resurfacing shortlist: read posts whose
comments-since-read_at cross the threshold (1 if the viewer interacted
— own rating row or own comment on it — 2 otherwise), at most 2 per
page, only when limit >= 6, placed after the unread block and before
the plain read-fallback; tail slots reserved when unread alone fills
the page. Cards stamp Resurfaced/NewComments (Read stays true).
Interaction checks are shortlist point lookups only. IncludeRead keeps
the pre-0031 shape (no resurfacing).

Tests: returns a read post with new comments; threshold 2 without
interaction; interaction bias; ends after re-read; at most two slots.

Commit: `feat(post): resurface read posts that gained comments`
