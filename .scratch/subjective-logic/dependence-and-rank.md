# Dependence correction, feed rank, and fact-check prominence

Status: implementation note, checked on 2026-11-09 against the current call graph.
Paths are relative to `backend/` in the v2 repository.

## Core distinction

The co-rating dependence correction does **not** directly multiply or lower a
post's feed-ranking score. It reduces the weight of correlated **testimony**.

There are three separate computations:

| Concern | Computation | Dependence correction used? |
|---|---|---|
| Author-trusted feed ranking | Predicted author trust plus post quality and tag interest | Not directly |
| Friends' testimonial summary | Trust- and dependence-discounted friend stances | Yes, where co-rating evidence exists |
| Article-check votes and prominence | Weighted votes, discounted by dependence, then a cross-camp gate | Yes, for vote totals and broad-support assessment |

The numerical post-score formula is implemented in
`pkg/v3/modules/post/feed_builder.go:317-318,360-390`.

## 1. Direct author trust into feed rank

A viewer's ratings provide quality evidence about an author. The WoT engine
turns that evidence into a projected opinion `P` about the author on each
relevant topic axis. Feed construction stores the selected value as
`builderNote.trust`.

**Author-trust selection is not an average across tags.** The current feed
builder (`feed_builder.go:160-198`) uses:

1. the highest `P` among the selected tag set (any-of semantics: the strongest
   matching context should rank);
2. otherwise the engine's overall author score;
3. otherwise zero for an in-graph author with no positive score;
4. otherwise 0.5, meaning absent/unknown rather than distrusted.

If no engine is configured at all, the neutral score is 0.5 for everyone.

Within a rated pool, the default order uses:

```text
score(post) = (1 − trustShare)·avgQuality
              + trustShare·authorTrust
              + interestBoostScale·tagInterest
```

Default `trustShare = 0.3`, so:

```text
score(post) = 0.7·avgQuality + 0.3·authorTrust
              + interestBoostScale·tagInterest
```

There is **no `× disWeight` term** and no universal `P = 0.5` cutoff.

Additional effects are independent of dependence correction:

- low-quality pools have a default soft floor at 0.4;
- known authors below `DistrustFloor` (default 0.15) become backfill-only;
- missing authors are not treated as low-trust zeroes; missing data is unknown;
- pool quotas, agreement status, recency/backfill, and tag interest influence
  the composed feed too.

A post can therefore move down for reasons other than dependence. In
particular, do not interpret a low post rank as `score × disWeight`.

### Quality is not agreement

Quality-derived evidence participates in author trust. Agreement belongs to a
specific post and remains individually attributed. It does not become a global
trust score or an automatically propagated author rating.

## 2. Testimonial aggregation for people the viewer follows

The caller is `rating.handleFriendAgreements`, in
`pkg/v3/modules/rating/rating.go:655-760`.

It gathers:

- direct-followed raters' actual stated agreement on one post;
- this viewer's trust in each rater across the post's tags;
- each rater's pair-wise co-rating history via `CoRatedStats`.

The individually attributed rows stay visible and remain trust-ordered. A
separate summary alongside them is computed in
`modules/rating/disagreement.go`, especially `fusedFriendStatements`.

Each friend's stated stance is converted to evidence mass, discounted by the
viewer's trust in that friend, and then discounted again for dependence on
voices already fused. Most trusted speakers are fused first:

```text
voiceMass(i) = stanceEvidence(i)
                × meanTrustAcrossPostTags(i)
                × min over already-fused j of independenceWeight(i,j)
```

The resulting opinion produces `FriendSplit`:

- `belief`, `disbelief`, `uncertainty`;
- one of `split`, `consensus`, or `thin`.

This says where the viewer's friends' testimonial opinions point and how
uncertain/conflicted those opinions are. It does not set
`builderNote.trust`, `avgQuality`, or the numerical post rank.

### The co-rating statistic

For a pair of raters, count:

- `n`: posts they both rated;
- `c`: co-rated posts where their agreement signs conflict.

After at least five shared ratings:

```text
dis = (c + 1) / (n + 2)
independenceWeight = 1 − |2·dis − 1|
```

Below five shared ratings, `independenceWeight = 1` (no attenuation yet, not a
claim that independence was verified).

This acts on evidence mass. Highly similar or deliberately mirrored testimony
contributes less extra mass than the same set of independent testimonies.
Disagreement halfway through their histories is treated as the most independent
case. The statistic uses signs, not rating magnitudes, so simple differences in
rater strictness do not dominate it.

It is not proof of collusion, ring identity, truth, or bad intent. It cannot find
coordinated actors with missing or thin co-rating histories.

## 3. Article-check votes and prominence

The check-specific code is in:

- `pkg/v3/modules/community/bridge.go`:
  `bridgeIndependence`, `discountedSum`, `crossCampSupporters`;
- `pkg/v3/modules/community/community.go:390-440`:
  vote collection, net tally, and tier selection.

This is an **article-backed check** calculation, not the post's feed rank or a
claim that the check must be true.

### Weight and fuse the votes

Each vote has a weight derived from the viewer's fact-checking expertise about
the voter. Votes are partitioned into agreements and disagreements.

For each side:

1. `discountedSum` sorts votes by weight, decreasing; public-key order breaks ties.
2. Every subsequent vote's weight is attenuated by the minimum independence
   weight against any previously counted voter.
3. The max/near-one-strength duplicate chorus counts much less than independent
   corroboration would count.

The net tally is then:

```text
tally = discountedSum(agreement votes)
        − discountedSum(disagreement votes)
```

A real test in `bridge_unit_test.go` has five agreement votes with weight 0.3:

- without independence correction, nominal support is 1.5;
- highly correlated votes fuse to 0.5, not 1.5.

### Require cross-camp support for prominence

Tally strength alone is insufficient. An article check may qualify via:

- a trusted agreeing carrier and positive net tally; or
- net tally reaching `checkThreshold`.

Prominence additionally requires a pair of agreeing supporters who:

- have at least five shared ratings;
- have smoothed disagreement rate at least 0.5;
- both carry positive weight for this viewer.

Conceptually:

```text
qualified = (trusted agreeing carrier && tally > 0)
            || tally >= checkThreshold

prominent = own check
            || (qualified && crossCampSupporters(agreement votes))
```

Without cross-camp support, agreement from one tightly agreeing camp caps the
check at `plain`; it does not become prominent merely by adding more similar
votes. Missing co-rating history also cannot establish broad cross-camp support.

The author of the check is an explicit own-check exception to prominence. The
attacher is not automatically that author—attaching an article is a curation
action, not authorship of its truth.

This classifies attached checks. It does not modify a post's author-trust score,
delete the post, or prove the article right.

## Referral discounting and dependence are different things

The Alice–Bob–Carol numerical referral example (`transitive_trust.mmd`) has one
referrer's testimony, so it does not need a co-rating statistic. It shows
referral discounting toward uncertainty:

```text
Alice's direct opinion of Bob: P = 0.90
Bob's direct opinion of Carol: P = 0.625

b′ = .90 × .50 = .450
d′ = .90 × .25 = .225
u′ = 1 − .90 × (.50 + .25) = .325
P = .450 + .5 × .325 = .6125
```

It is not `0.90 × 0.625 = 0.5625`. Discounting operates on `(b,d,u)`, not by
multiplying arbitrary scalar scores.

A subsequent fusion with **other voices** is where dependence correction can
apply. That is not shown in this one-referrer example.

## Two-hop depth is a separate constraint

Referral evaluation is bounded:

```text
viewer → direct friend → friend-of-friend
```

A different person's direct opinion starts a new local analysis; it is not an
additional automatic hop in the original viewer's chain. Bob→Eve does not imply
Alice has computed a three-hop referral through Bob→Carol→Eve.

Nodes share their own vectors; they do not endlessly re-relay everybody else's
vectors. This bound is propagation topology, not co-rating correction.

## `dis` is not `d`

- `d` in an opinion's `(b,d,u)` means disbelief/negative mass.
- `dis` is the co-rating statistic used to evaluate independence of different
  raters.

They are independent concepts and independent calculations.
