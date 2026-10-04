# 04: Default quality ordering per tag feed — ranked without opening the filter sheet

Type: grilling
Status: claimed

## Question

"Are posts ordered by quality per tag?" is on the readiness checklist
as a bare question, and today the answer is only-when-the-user-opts-in:
the feed filter sheet's quality dial re-ranks client-side using per-post
engagement metrics (avgQuality etc.), but a test user who never opens
the sheet sees an unranked (recency-stacked) tag feed.

Decide the way forward:

- **The default**: does the tag feed rank by quality by default (with
  recency as tiebreaker), and does the friends feed / discovery feed
  get the same default or stay recency-first? What happens on a cold
  tag (no ratings yet anywhere — everything ties at unrated)?
- **Where the ranking lives**: client-side re-rank in the feed provider
  (the dials' existing machinery, applied as a default instead of an
  override) vs. a backend ordering in `post.feed`'s query. The dials
  already re-rank client-side; is the default just dial-state-with-
  nonzero-quality, or a real backend ORDER BY?
- **Interaction with the filter sheet**: if the default is quality
  rank, what does the quality dial mean then — an *emphasis* multiplier
  rather than an on/off? Does Reset return to the default or to
  unranked?
- **Interaction with moderation demotion** (depends on ticket 02): if
  flags demote in rank, the default ordering and the demotion
  multiplier meet in the same sort — decide the combination rule here
  or defer to ticket 02's resolution if it settles effects first.

Ship-blocking by the settled triage (moved up from degraded during
charting: the dial exists, but the default experience is the test
user's experience).

## Comments
