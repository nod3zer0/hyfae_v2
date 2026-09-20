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

**Status:** unstarted
