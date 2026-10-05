# 04: Default quality ordering per tag feed — ranked without opening the filter sheet

Type: grilling
Status: resolved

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

## Answer

**Resolved 2026-10-04, four grilling rounds. The ticket outgrew its
title: "default quality ordering" resolved as a FEED BUILDER — a
composition system, not a sort.**

**1. The reshaping insight (the user's correction of round 1):** the
tag feed's ranking exists to FEED THE RATING SYSTEM, not to arrange
posts. Unrated posts from in-graph authors are shown precisely so
people can rate them and assign them a score — benefit of the doubt
from ticket 02's tally applies to feed visibility too. And a pure
rank stratifies (10 unknowns in a row, a wall of agreeing posts), so
a builder MIXES, it doesn't just sort.

**2. The shape: sliding window + rank + compose.**
- **Window**: the builder draws from the last N held posts of the tag
  (default N=30; post #31 pushes the oldest out). Recency is the
  fetch/window semantics, not the display order.
- **Within the window, rank by quality** (avgQuality), with **BoD**:
  an unrated post from an in-graph author rides near the top so it
  gets rated; an unrated post from OUT of graph sits at the bottom
  until rated (BoD is the graph's unknowns, not everyone's — the
  stranger's path to visibility is the discovery ring).
- **BoD decay**: an in-graph unrated post stays promoted for a grace
  period (a few refreshes / until its first rating), then drops to
  mid-pack if still unrated — benefit of the doubt is finite
  (recorded as recommended and unobjected, not explicitly confirmed).
- **Composition**: the builder interleaves round-robin from ranked
  POOLS (rated-good, rated-bad, BoD-in-graph, stranger, agreeing,
  disagreeing) by quota weights, with author-spread as a final
  constraint (skip ahead when the next pick repeats an author in the
  last ~3 slots). The user's example: agreement dial at 50% -> the
  next batch of 10 has ~5 more-agreeing and ~5 more-disagreeing.

**3. Quotas and starvation**: quotas are TARGETS, not gates — when a
pool can't fill its share (5 disagreeing wanted, 2 in window), the
builder backfills from the richest pool and the batch stays full.
Full feed beats pure composition; degradation, not blocking.

**4. The controls (the dials, re-meant):** not sort weights —
composition params. Quality -> a SOFT FLOOR (absolute avgQuality
value first, default ~0.4: below-floor posts enter only when the
pools above can't fill; a relative/percentile floor mode is a typed
extension point for later — the user explicitly rejected a
quality-percentage-split: "you don't want 5 0 and 5 100 quality
posts"). Agreement -> the split. Trust -> the BoD share. Recency ->
the window size. Dial changes re-request with new params (live
composition can't be honored by resorting a fixed batch).

**5. Placement: backend composes, client fine-tunes.** post.feed (or
a ranked variant beside it) grows composition params ({tag-set,
window, batch size, quotas, floor}); the builder's data belongs
server-side (WoT graph position for BoD pools, full ratings join).
The recency contract stays for every consumer that passes no rank
params (the backfill merge consumers). Friends feed and discovery
ring stay OUT — recency-first, no builder (friends = curated at
follow time; discovery = bounded stranger sample). Tag feed only,
builder as its default experience.

**6. Moderation interplay: settled by ticket 02, no rank
interaction.** Flagged content gets its acting effect (spam hidden,
nsfw blurred, off-topic detached from the tag feed); unflagged
content composes. No demotion multiplier — 02's prompt tier asks the
viewer instead of silently rearranging the feed.

**7. EXTENDABILITY is a first-class requirement (the user's standing
note): "this part I imagine will be changed a lot during
development."** The builder's config is typed pools/quotas/floors,
not a fixed struct — new pool axes (dimensions the user imagines
adding) plug in as new pool definitions + quota weights, not
redesigns.

**8. Multitag tabs are fog, with the input shaped now:** pinned tabs
like `#tech #go #programming` minus `#pokemon` are planned; the
builder's request takes a TAG SET (day-one: one tag) plus an
exclusion list, with BOTH any-of and all-of matching modes (the
user's addition — "so people can utilize it to fullest"). Fog on the
map under pinned-tags; graduates when sharp.

**Map impact**: multitag pinned tabs added to Not-yet-specified;
this ticket's resolution feeds the feed-builder implementation, and
ticket 05's combination-rules question inherits the same
"composition is a target" stance if it touches ranking.
