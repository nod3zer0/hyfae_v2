# Map: trust surfacing

## Notes

Reported by the user 2026-09-27 against the landed Compass stack: the
backend maintains per-tag author trust correctly, but no UI shows it —
post badges show only the post's own aggregate, the expertise chart
from the sketch doesn't exist (only a viewer-relative tag cloud on
other profiles), and the feed filter's trust axis ranks nothing.

## Decisions (user, 2026-09-27)

- Radar chart on other profiles: viewer's per-tag trust in the author.
- Own profile: friends' trust in me per tag — computable from the
  peer matrix (trust-share vectors), so it goes in; honest empty state
  when no friends.
- Star badge: stays the post's own total score.
- Post card tag chips: author's expertise in each tag next to the
  chip.

## Tickets

- [01-per-tag-trust-everywhere](issues/01-per-tag-trust-everywhere.md)
  — done 2026-09-28: rating.trustForPerson/friendTrustOf ops,
  PostWithEngagement.AuthorTrust in every feed, radar chart widget +
  Reputation-tab cards (other: viewer trust; own: friends' trust in
  me), TagChip expertise numbers, feed filter trust axis live,
  expertiseProvider invalidation after rating.
- [02-trust-breakdown-map](issues/02-trust-breakdown-map.md) — done
  2026-11-02: "Why this trust score" - wot.ExplainScore +
  rating.trustBreakdown (exact fan-in split), TrustBreakdownSheet with
  the you→peers→author map off the post card's author sheet; fixed the
  graphview relayout-wipe trap, the SelectionArea eats-the-open-tap
  card bug, and the fit-on-open stale-transform clip along the way.
