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

## Implementation notes

Landed 2026-10-05 (overnight autonomous pass), end to end:

**Backend — the feed builder.** A new `feed_builder.go` in the post
module: `buildFeed` composes the tag feed per the answer's window +
rank + compose shape. Sliding window (default 30) of ListByTag's
newest-first candidates; pools — ratedGood (at/above floor, agreeing),
disagreeing (at/above floor, leaning disagreeing), ratedBad (below
floor), bod (unrated, in-graph), stranger (unrated, out-of-graph);
quality rank within rated pools; quota-weighted demand-driven
interleave (highest remaining demand picks next, ties break on a
fixed pool order so identical requests compose identically);
author-spread over the last 3 slots as a constraint on the WHOLE
composition (a spread-eligible pool can take a slot from a wall);
backfill from the richest pool when quota demand is spent (quotas are
targets, not gates — the batch stays full).

**Wire shape.** `post.feed` grows a `rank` param block
(`FeedRankParams`: window, qualityFloor, quotas, bodShare, agreeSplit)
plus the multitab request shape — `tags` (set; Tag is a one-member
set), `matchAll` (any-of default / all-of), `exclude`. Absent rank =
the recency contract untouched (backfill-merge consumers unaffected);
the author path and the All feed are unchanged. Tag feeds only, per
the answer. `wot.Known` added (in-graph test: self vector target,
peer-reported target, or ingested peer themselves); own posts always
in-graph (you cannot rate yourself, so Known(self) is false, but
nobody is more inside your graph than you).

**Frontend — the dials re-meant.** `FeedFilter.score()` and its
client-side sort helpers are DELETED (the composition lives
backend-side now); the provider gained `toRankParams()`
(quality→floor, trust→BoD share, agreement→split, recency→window) and
the tag feed provider rides it on every request — neutral sends no
rank block (the backend's defaults compose: floor 0.4, BoD 0.3, even
split, window 30 — neutral is the default composition, not
"unranked"), and `ref.listen(feedFilterProvider)` re-requests on
every dial move (live composition cannot be honored by resorting a
fixed batch). The feed screen's client-side re-sort is removed; the
All/friends/discovery slices keep provider order (recency-first, the
answer's placement rule).

**Tests.** Backend builder suite (feed_builder_test.go): BoD pools
(in-graph unrated above below-floor; below-floor last via backfill;
stranger present but not first), quality rank within the window,
agreement split (no more than 2 consecutive same-side posts), window
drops old candidates (deterministic timestamps via crafted signed
events — nostr.Now()'s second granularity makes same-second order
undefined), soft-floor backfill, author spread, and the tag-set
any-of/all-of/exclude shapes. Frontend: rank wire-shape suite (rank
block present for non-neutral dials, absent for neutral, dial move
re-requests), the feed-filter apply test reworked to pin the re-meant
wire shape, the trust-surfacing test's client-side ranking assertion
replaced by the rank-params mapping (the ordering claim moved to the
backend suite). Full backend suite green, 167 frontend tests green,
analyze at the 10 pre-existing infos, API docs regenerated, libhyfae.so
rebuilt and synced.

### Deviations / open questions

- **Recency dial → window is a linear map to [0, 60]** (`recency *
  60`): the dial's mid position (0.5) maps to the default 30. The
  window's upper bound is arbitrary (60); a later dial range
  decision belongs to UI tuning, recorded here so it's findable.
- **BoD decay (grace period then drop to mid-pack) is NOT
  implemented** — the answer recorded it as "recommended and
  unobjected, not explicitly confirmed." It needs a per-post
  first-seen timestamp or refresh counter the wire does not carry
  yet. Skipped overnight per the skip-what-needs-input rule; the
  builder's pool structure accepts it as a future pool axis (a
  `bodStale` pool) without redesign.
- **The friends feed does not compose** (per the answer); the
  frontend sends rank only on tag feeds. If the user later wants the
  All feed composed, the backend path is one branch away.
- **Neutral ≠ unranked**: the tag feed now composes at EVERY dial
  position (neutral sends no overrides, the backend applies its
  defaults). The old "neutral = recency order" behavior exists only
  for consumers that pass no rank block at all (backfill merges).

## Code-review outcomes (2026-10-05)

Three fixes over the landed implementation (/code-review pass,
spec axis):

- **detachOffTopicSet respected only all-of semantics** — a note
  detached from one set member was evicted from every member's
  slice (the exact spillover the single-tag rule "only this tag's
  assembly skips it" exists to prevent). Now any-of keeps a note
  while one member it carries still stands; all-of drops on any
  revoked member. Regression test:
  TestModeration_OffTopicSetDetachRespectsMatchMode.
- **widenThinTagFeed consulted only the set's first member** — an
  empty multitab set asked the network for tagSet[0] only. Now
  every member widens, consulted relays unioned across members.
- **TagCountsResponse.Blocked's comment** claimed a blocked tag's
  census count is "always zero" — false under the own-content
  exception (own posts survive the purge and still count).
  Comment corrected to "usually zero"; the behavior was already
  right.

## Code-review round 2 (2026-10-05, standards axis)

Fixes applied to the round-1 fix pass: the dead trailing
error-check after the widen rework removed (stale scaffolding the
rework left behind), and the widen dedup map hoisted out of the
per-member loop (rebuilt per iteration for no reason). The suggested
TagSet{Members, MatchAll} type extraction deferred — two call sites
and settled wire shape; churn without a consumer.

## Test-suite analysis (post round 3)

- **The widen-every-member fix (round 1 bug 2) had NO regression
  test** — the biggest gap found. Added:
  TestPost_EmptyTagSetWidensEveryMember (two cold members with
  different discovered relays -> both consulted; the pre-fix code
  asked tagSet[0] only) and
  TestPost_EmptyTagSetWidenDeduplicatesSharedRelays (two members
  reaching the same relay report it once).
- Deferred: rank+Tags/Exclude composition (all builder tests use
  Tag), param normalization edges (BoDShare>=1, AgreeSplit<=0),
  the all-zero-quota recency fallback, and buildFeed's
  error-degradation to recency.
- Frontend: the duplicated toRankParams tests in
  author_trust_surfacing_test.dart and feed_filter_apply_test.dart
  consolidated into feed_filter_apply_test.dart (its natural home —
  the other file is the serializer suite), with the window formula's
  second point folded in (recency 0.25 -> 15).
