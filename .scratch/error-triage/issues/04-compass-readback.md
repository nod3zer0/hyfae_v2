# 04: Compass rating loses left/right (agreement) on read-back

Status: resolved
Type: task

## Body

User report: "The compas rating seems that doesnt store precise
values. When I put it on top or down it remembers only that its top or
down. and left right is ignored"

## Diagnosis

Storage was never lossy — the live DB holds full-precision floats
(`0.756 / 0.159`, `-0.081 / 0.172`), the wire carries float64 JSON,
and `ratings` columns are REAL. The bug is entirely at read-back:

1. `toggleRatingPanel` (content_rating_mixin.dart) always reset
   `compassX = 0.0` on open, and seeded `compassY` from the
   *community* average (`wotScore`), not the user's own stored
   rating — so re-opening a compass showed X at center every time,
   which reads exactly as "left/right is ignored".
2. No surface anywhere displayed agreement for one's own ratings:
   the WotScoreBadge, the profile history rows, and the WoT history
   screen all render quality only (stars), so the stored agreement
   was invisible.

## Answer

- New `rating.get` op (backend): this node's own rating of a post at
  full precision, `rated=false` when absent.
- `toggleRatingPanel` now reads it via `RatingService.ownRating` and
  re-opens the compass at the exact stored (agreement, quality)
  position, both axes.
- Profile history rows and the WoT history screen now render the
  agreement axis alongside quality (arrow glyph + magnitude; '·' /
  'neutral' when near center).

## Comments

- The old Y seeding from the community average was also wrong for
  "remember what I rated" purposes — replaced wholesale by the
  own-rating read.
