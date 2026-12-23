# Trust-weighted composition and personal stances rank the tag feed

Date: 2026-10-21
Status: accepted

## Context

The fame6 overnight run measured what the feed builder actually
delivers, and the answer was: nothing personal. When no flagged
content sat in the top slots, all 50 personas — each with a
different trust graph, stance registration, and rating history —
received byte-identical feed pages. The causes are structural, all
verified in `feed_builder.go`:

1. Trust in the author is read and then thrown away. The builder
   rehydrates the viewer's whole WoT engine, uses it only as the
   boolean `engine.Known(author)` (BoD pool vs stranger pool), and
   never touches the trust *value*. No post is ever scored by "how
   much do I trust this author in this tag."
2. No low-trust mechanism exists anywhere. Trust lives in [0,1],
   unknown is deliberately not zero (ADR 0009's "Known absent means
   unknown"), and the only per-viewer visibility filter in the engine
   is the moderation label verdict (ADR 0030). Two users with
   opposite trust in an author get the same page.
3. Agreement is the crowd's, not the viewer's. The AgreeSplit pools
   split on the post's `AvgAgreement` — the average across all
   raters, identical for every viewer. The viewer's own stance
   enters only as one vote inside that crowd average.
4. The sim never turns the builder on: hyfsim's viewport requests
   `post.feed {limit}` with no `rank` params and no tag, so every
   observation rides the default recency path (ADR 0032's weave).

The owner's requirements, verbatim in substance: the feed should
use trust in the author and the post's ratings *combined*; a user
with low enough trust in someone should see that reflected (a drop
on the moderation axis, not just flags); and agreement should work
as "as I rate posts the app learns whom I agree/disagree with on
which tags, and uses that to sort new unrated posts."

## Decision

**Within-pool rank blends author trust into post quality.** The
rated pools order by `score = (1 - trustShare) * avgQuality +
trustShare * trustInAuthor` where `trustInAuthor` is the viewer's
WoT score for the post's author under the feed's tag (falling back
to the untagged axis, then to the graph mean). `TrustShare` joins
`FeedRankParams` as a typed dial (default 0.3) — a composition
parameter in the struct's existing additive style, not a redesign.
The BoD and stranger pools, which have no ratings to rank on,
order by author trust descending instead of recency: trust is the
only signal they carry, and today they ignore it.

**A distrust floor demotes, softly.** `DistrustFloor` (default
0.15): a post whose author's trust falls below the floor joins a
new `distrusted` pool that is backfill-only — the same soft posture
as `ratedBad` under the quality floor, never a hard drop. A
distrusted author's posts still reach the page when nothing else
can fill it, and the demotion is the missing per-viewer divergence:
low trust now costs an author feed slots without anyone having to
file a flag first.

**Pool membership becomes the viewer's, not the crowd's.** A post
the viewer has rated joins the agreeing/disagreeing side by the
*viewer's own* agreement sign (today the viewer's own rating is
ignored in favor of the crowd average — the owner's complaint in
its purest form). A post the viewer has not rated joins by
*predicted* agreement: the personal stance model, one grouped
query per feed call over the viewer's own rating history, yielding
per (tag, author) average agreement with the fallback ladder
author-in-tag, author-any-tag, none (a tag-wide mean is constant
across the feed's candidates and cannot order anything). Unrated
posts order by `abs(prediction)` descending — the ones the model is
most confident about, either way, come first.

**The omitted AgreeSplit default is derived, and the client dial
still wins.** When the request omits `AgreeSplit`, the server
centers the split on the viewer's actual pool sizes instead of
0.5-for-everyone, clamped to [0.25, 0.75]: a viewer whose stance
model leaves one side chronically unfilled stops receiving a page
whose quota degenerates into backfill. An explicit client number
overrides exactly as today, and the value remains re-centered into
(0,1) — a pure echo chamber stays inexpressible.

**ADR 0009 is amended, narrowly.** Agreement may now be *derived
viewer-locally as a private sort key*: computed from the viewer's
own ratings, used only to order and pool that viewer's own feed.
It is never rendered as an agreement value (no card, no API
surface exposes a prediction), never propagated to anyone, never
blended into trust, and never displayed as though anyone stated
it. 0009's false-consensus concern was about surfacing synthetic
agreement as a real stated position; a private ranking asserts
nothing to anyone. The word "derived" in 0009 gains the qualifier
"for anyone else's view or for display" — the propagation half of
0009 is untouched.

## Consequences

- The composed tag feed becomes per-viewer end to end: two users
  with different trust graphs or rating histories get different
  pages even with zero flags in play. The fame6 byte-identical
  measurement inverts into the regression test: distinct feeds
  become the pinned behavior.
- One new grouped query per composed feed call (the stance
  rollup), alongside the existing summary and rehydrate reads — no
  per-id loops, the traction-query precedent. The trust values
  come from the engine already rehydrated for `Known()`, so no
  second graph rebuild.
- Wire additions are typed and additive: `TrustShare`,
  `DistrustFloor`, the `distrusted` pool key. Unknown keys are
  already ignored by the quota map, so old clients and new servers
  interoperate in both directions.
- ADR 0009's amendment must be quoted carefully in thesis text:
  agreement still never propagates, never becomes trust, and never
  renders as anyone's stated position. What changed is the word
  "locally" in "not even one hop, not even locally" — it now reads
  "not for any shared or displayed surface."
- hyfsim's viewport must send `rank` params (and a tag) before any
  of this is measured; fame7 on the composed feed is the
  validating run, and perspective retention finally tests the
  mixing machine instead of the shared timeline.

## Addendum (2026-10-24): per-tag interest joins the same blend

Merging the UI-rework track (`frontend-rework@origin`, the feed-tailoring
cards: interest picker, tuning card, tag-activity rail) put a second
within-pool ranking on the same lines of code as this ADR's blend. The two
were composed rather than chosen between, because they answer different
questions — this ADR asks *whose word carries weight*, tailoring asks *what
this reader asked to see more of* — and either one alone is a worse feed than
both.

- The rated pools now order by
  `score = (1 - trustShare) * avgQuality + trustShare * trustInAuthor + interestBoostScale * interest`,
  where `interest` is the caller's per-tag weight and `interestBoostScale` is
  the rework track's own cap of 0.25 of a full-quality gap. With no tag weights
  sent, `interest` is 0 for every note and the formula is exactly the one above:
  a client that never opens the tuning card sees this ADR's feed unchanged.
- The unrated pools order by prediction confidence, then **interest**, then
  author trust. That middle term is the one deviation from this ADR's own
  sentence ("order by author trust descending"): tailoring now outranks trust
  as the first tiebreak once two notes carry equal confidence. It is a
  decision, recorded here, because the whole purpose of the BoD and stranger
  pools is to show the reader something they asked for that no rating has
  graded yet. A cold stance model (all confidences equal) therefore degrades to
  interest-then-trust rather than to trust alone.
- Nothing else moved: pool membership, the distrust floor, the derived
  `AgreeSplit`, and the quotas are untouched by the interest term, which rides
  inside a pool and cannot move a post between pools or into one.

## Amendment (2026-12-09, materialized pools): the pool axis is author relationship

The pools this ADR defined were rating-state pools (ratedGood /
disagreeing / ratedBad / bod-in-graph / stranger / distrusted). The
materialized-pools redesign (`.scratch/materialized-pools/spec.md`,
owner session 2026-12-02) replaced the axis: pools classify by the
author's RELATIONSHIP to the viewer, not the post's rating state.

- **Four pools**: `trusted` (followed, or in-graph at trust ≥ 0.5 —
  the TrustedCutoff this ADR's TrustShare dial already carried),
  `rated` (externally rated, outside the trusted set, ranked by the
  same quality/trust blend this ADR defined, plus the interest term
  the 2026-10-24 addendum added), `bod` (no data on the author —
  strangers, the rating loop's ignition), `backfill` (distrusted
  under the DistrustFloor, or everything else). The `distrusted`
  pool this ADR introduced folds into `backfill` — the soft
  posture survives, the dedicated pool does not.
- **Agreement is no longer a pool split.** The AgreeSplit dial now
  sets the interleave alternation ratio INSIDE the rated pool
  (agree/disagree alternation), which preserves the echo-chamber
  guarantee the adversarial suite's scenario 5 asserts
  (TestSuite_Scenario5_EchoChamber: minority and neutral posts stay
  reachable) without a dedicated pool. The suite runs green against
  the new axis.
- **The per-tag stance prediction retires.** Its one remaining job —
  routing unrated posts to agree/disagree pools — dissolves when
  unrated posts route by relationship. The interest term (the
  addendum) survives into the trusted and rated pools' rank.
- **Rows are materialized** (`feed_pool_posts`), refreshed by
  debounced write-time triggers on note, rating, follow, WoT, repost
  mutations, rebuilt from the store at boot, and bounded (global cap
  with per-pool and per-tag reservations). Reads never rehydrate WoT.

`TrustShare`, `QualityFloor`, `DistrustFloor`, and `AgreeSplit` keep
their names and defaults; they are composition dials over the new
axis, not records of the old one.
