# 10: Tag rail

Type: task
Blocked by: 01, 02, 03

The sketched tag rail: a horizontal rail of tags with counts and follow
state. Backend support exists unwired: `topic.candidates` (relay-routing
tag candidates). The audit found a tags-UI gap in the current app — there
is no tag browsing surface at all today.

## Scope

- Tag rail per sketch: horizontal scroll, per-tag chip with count and
  follow/unfollow affordance.
- Data from `topic.candidates` for discovery plus the existing tag
  subscription/follow machinery (tag-scoped trust, ADRs 0008/0010's flat
  tags) for state.
- Placement: the sketch places it in the feed chrome (above/at the top of
  the feed) — final placement decided during implementation against the
  feed rework (03).
- Per the map's decision on tags in the ui-ux principles: the rail is
  entry into the idea space, not a moderation statement — the rail never
  implies endorsement, only counts.

## Done when

Rail renders tags with counts and follow state from live data, `topic.candidates`
wired for discovery, entry into tag-scoped feeds works, tokens from 01.
