# 03: Ratings — refresh after rate + rating.history op + reputation wiring

**What to build:** Two root-caused symptoms.

**A. Compass stays unchanged after own rating — frontend refresh bug.**
The backend is correct (handleRate persists, SummaryForPosts is not
self-excluded, a re-query would show the new aggregate). But
`submitCompassRating` (content_rating_mixin.dart:46-63) awaits the rate
command and never re-queries: nothing invalidates the on-screen
`wotScore`. Fix: after a successful rating, refresh the post (re-run
post.get / invalidate the post+feed providers), so the badge/compass
re-renders from the new aggregate. Optionally surface the discarded
`UpdatedTrust` from the rate response.

**B. Profile shows no ratings — no history op exists.** Both
`_ReputationTab` (profile_screen.dart:626-710) and `WoTHistoryScreen`
are hardcoded empty states, and the rating module genuinely has no op
listing ratings by rater/ratee (only rate/setTrust/trust/dispute/
resolveDispute/friendAgreements/disputesFor). Fix: new `rating.history`
read op — this node's own ratings (post, agreement, quality, created)
with an optional per-person filter — plus per-tag trust profile reads
(`ratingsFor {person}` backed by GetScore per tag is the natural v2).
Wire the reputation tab + WoT history screen to it.

**Design note for the history op:** design payload with tags in mind —
the old radar chart's per-tag axes and friendAgreements' trust ordering
are the natural data sources (recorded by the investigation).

**Status:** done

**Implementation notes:**

- `rating.history` op: `HistoryRequest{person, limit}` (limit defaults
  100, capped 500) -> `HistoryResponse{ratings}` where each row is the
  `repository.Rating` embedded inline (flat JSON via `json:",inline"`)
  plus `excerpt` (post's first 140 chars) and `tags` (the post's tags)
  joined in the SQL query itself (new `ListRatingsByRater` in
  ratings.sql) — one list read renders the whole screen, no N+1 module
  round-trips from the UI. group_concat tag order is unordered by SQLite
  nature; tests compare as sets.
- Repo: `RatingRepository.ListByRater(ctx, rater, person, limit)` returns
  `[]RatingHistoryItem`; per-person filter is the top-level-bind pattern
  (`? = '' OR author_pubkey = ?`).
- Symptom A fix: `ContentRatingMixin.onRatedSelf` (VoidCallback, default
  null) fires after a successful compass rating; `TwitterPostCard`
  forwards it as the new `onRated` constructor param. Feed screen wires
  it to `twitterFeedProvider.notifier.refreshFeed()` (new public alias
  for the feed re-query); post screen wires it to
  `_fetchPostAndReplies` on both the root card and reply cards. The
  stale-wotScore bug was purely "nothing invalidated the old number" —
  backend was correct all along.
- Frontend: `RatingService.history()` + `RatingHistoryItem` model;
  `WoTHistoryScreen` now actually fetches (was a hardcoded empty state
  with a stale "v3 has no history query" comment); own-profile
  `_ReputationTab` shows the 5 most recent evaluations with tag chip +
  score, other-user profile keeps the honest empty state (history is
  first-person by nature).
- apidocgen regenerated (pkg/v3/API.md, frontend BACKEND_API.md +
  BACKEND_API.json); ratingHistory contract constant + moduleOps entry.
- Tests: repo `TestRatings_ListByRaterJoinsExcerptAndTagsNewestFirst`,
  module `TestRating_HistoryListsSelfRatingsNewestFirstWithFilterAndCap`
  (both rows tie on nostr.Now()'s second resolution, so ordering
  assertions are tie-safe: non-increasing createdAt + exact row set),
  Dart `test/rating_history_test.dart` (3 tests), FFI roundtrip extended
  with a history check inside the ticket-26 create->rate flow.
  libhyfae.so rebuilt. Full Go pkg/v3 suite + all 100 Flutter tests
  pass (swarm port-4002 clash is the known environmental issue, passes
  with the desktop app closed).
