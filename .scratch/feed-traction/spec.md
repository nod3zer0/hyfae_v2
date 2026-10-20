# Feed traction: hot blend, resurfacing, and hyfsim reposts

Status: in progress (approved 2026-10-20)

## Problem

The fame5 overnight run showed the cost of a pure recency feed with a
read-once drop: every claim appeared in exactly one snapshot window and
then rotated out forever. Real people arrive at posts at various times
— some first, some much later — and a post with an active discussion
deserves slots after its recency moment passes.

## Requirements (owner, 2026-10-20)

1. A read post should not vanish forever.
2. The feed should prioritize both new posts (be there first) and
   high-engagement posts (see the discussion and its moderated state).
3. If the user interacted with a post and it gained traction in the
   meantime, push it back into the feed with some comments showing.
4. Surface reposts to hyfsim personas.

## Design (approved plan)

- **Hot weave**: the default (non-Rank) feed order in all three
  handleFeed branches becomes newest-first interleaved with a hot list
  (traction >= 2 within 72h: comments + ratings + reposts, grouped
  queries, not per-id loops), 2 fresh : 1 hot, deduped.
- **Resurfacing**: a read post with comments newer than its read_at
  re-enters the page (1 comment if the viewer interacted with it,
  2 otherwise; at most 2 slots, limit >= 6), card-flagged.
- **read_at becomes last attention**: MarkRead keeps counting new
  impressions via insert-or-ignore, but a re-reported id has its
  read_at touched, so resurfacing ends on re-read (amends ADR 0031's
  first-impression timestamp).
- **hyfsim**: repost example in the prompt, repost/new-comment fields
  in the observation, latest comments rendered for resurfaced posts,
  repost dedup, report counts.
- Engine's `post.repost` already exists (op, table, kind:6 wire) —
  hyfsim work is rendering and turn-saving only.
- ADR 0032 records the decision; frontend rendering of the new card
  fields is a follow-up frontend ticket.

## Issues

- 01 hot engagement reads + per-root comment counts (repository)
- 02 read_at records last attention (repository + post)
- 03 hot blend in the default feed order (post)
- 04 resurfacing read posts that gained comments (post)
- 05 hyfsim: reposts and resurfaced comments in the viewport
- 06 ADR 0032 + ADR 0031 amendment
