# Boost missing from shelf; boost auto-rates with no opinion

Status: resolved
Type: task
Reported: 2026-12-05, live run (owner)

## Report

Two symptoms, one flow:

1. "When I boost something I don't see it in my shelf."
2. "It auto-rates the post with no opinion, which is weird."

## Root causes traced (2026-12-05)

### 1 — the shelf shows the AUTHOR's posts, not the reader's boosts

`handleShelf` (`backend/pkg/v3/modules/post/related.go:100`) lists
`ListByAuthor(author)` — the posts the author WROTE. The profile screen's
Posts tab reads `post.feed {authors: [pubkey]}` through
`AuthorPostsController._readPage` (`frontend/lib/modules/feed/friends_feed_provider.dart`),
which never asks about reposts either. The repost repository
(`backend/pkg/v3/repository/sql/queries/reposts.sql`) has Save / Get /
CountForPosts / RepostedBy / HotReposted — **no "list everything this
reposter boosted"** query exists. A boost is stored (post_reposts row +
published kind:6) but has no read path back to a surface.

Fix needs:
- a repo read (`ListByReposter(ctx, reposter)`, ids+timestamps), and
- a surface decision: a "Boosts" section/tab on the own profile (and
  probably the peer profile), joining repost rows back to held notes —
  mirroring how `HotReposted` joins ids back in feed_builder.

### 2 — the boost sheet rates 0.0 when the compass is open but untouched

`submitRepost` (`frontend/lib/shared/widgets/content_rating_mixin.dart:216`):
the quote path passes `intentX/intentY` only when `showIntent` is true;
the compass toggle defaults OFF, but when the user OPENS the toggle and
does not drag, `CompassGrid` reports x=0, y=0 (center) — non-null — and
the mixin then fires

```dart
if (intentX != null && intentY != null) {
  await RatingService.rate(..., agreement: intentX, quality: weightFromY(intentY));
}
```

`weightFromY(0.0) = 0.5` → a stored rating `agreement 0.0, quality 0.5`
the user never expressed ("rates the post with no opinion"). The plain
boost path (`submitRepost(null)`) never passes intents, so plain boosts
are clean.

Fix needs: a "did the user actually move the compass" condition (track
drag distance/first onPositionChanged since open), not null-or-not.

## Verification notes

- `backend/pkg/v3/modules/post/post.go:1377` `handleRepost` — boost store+publish path.
- `frontend/lib/shared/widgets/content_rating_mixin.dart:283` — the autorate gate.
- `frontend/lib/modules/trust/rating_service.dart:202` `rate()` — the write.
- The shelf-mentions track comment in `friends_feed_provider.dart:42` says
  the `post.shelf` op swap was planned; the op exists but lists authored
  posts only.

## Comments

## Answer (2026-12-05)

Both halves implemented.

1. Shelf: `ListRepostsByReposter`(+Before) in queries/reposts.sql, the
   repo methods on RepostRepository, and the `post.boosts` op
   (related.go, handleBoosts — over-fetch hasMore probe, dead-reference
   skip, engagement attached). Frontend: `boostsProvider`
   (profile/boosts_provider.dart) + `_BoostsSection` on the profile's
   Posts tab (own and peer), the same PostCard rendering. The section
   renders nothing when the act list is empty-and-loaded.
2. Autorate: the untouched compass no longer rates. The quote sheet
   tracks a first touch (`CompassGrid.onFirstTouch` — fires on the
   user's first pan or tap); both submit buttons pass intents only when
   `showIntent && intentTouched`. The plain Boost button now forwards
   the touched verdict too (it never did — the implicit rating only
   rode the quote path). Tests: boost_path_test.dart pins
   untouched=0 rates / touched=1 rate with the dragged coordinates;
   backend TestPost_Boosts* pins the read side (3 tests).

