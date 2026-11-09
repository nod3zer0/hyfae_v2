# Trust-weighted post ratings and self-calibration

Status: researched design + implementation handoff (2026-11-09). No code from this proposal has been applied.

## The observed defect

Direct post-quality ratings are currently aggregated by an ordinary SQL
`AVG(quality)`. Every accepted rater has equal aggregate influence, regardless
of the viewer's evidence about that rater in the relevant topic.

Relevant implementation points in the current tree:

- `pkg/v3/repository/queries/ratings.sql` computes raw `AVG(quality)` and
  `AVG(agreement)`.
- `pkg/v3/repository/sql/ratings.go:111-127` returns that aggregate per post.
- `pkg/v3/modules/post/feed_builder.go:279-282` makes it `builderNote.quality`.
- `feed_builder.go:367-385` uses `0.7·avgQuality + 0.3·authorTrust`
  (plus `0.25·tagInterest`) in a rated pool.
- `feed_builder.go:160-198` selects the **strongest** matching tag's projected
  author trust, not an average across tags.
- `rating/decay.go:36-55` separately maps directional quality into evidence
  and applies a 180-day half-life to author-trust history.
- `wot/wot.go:44-56` implements `FromLean`: neutral 0.5 is abstention; mass
  grows with distance from neutral.
- `moderation` / `community` use separate fact-checking expertise and
  cross-camp checks. Those are not a general correctness boost for every post.

There are therefore three different questions, not one:

1. What should an individual rater's judgment count in a quality summary?
2. What should the viewer infer about the post's author from judgments already made?
3. Does a check have evidence that it is a useful correction, including support from outside one camp?

### Evidence from primary sources

Jøsang's *Subjective Logic*, Springer, DOI:
https://doi.org/10.1007/978-3-319-42337-1

- Chapter 3: an empty opinion is vacuous/unknown, not neutral. The prior `W=2`
  makes empty opinion correspond to a uniform Beta prior at `a=0.5`.
- Chapter 12: weighted fusion uses confidence, `c = 1-u` (Def 12.8 and
  Theorem 12.4, pp.231-233, as already cross-referenced by
  `.scratch/subjective-logic/sources.md`).
- Chapter 14: discounting returns *more uncertainty*, not an assertion that a
  disputed or low-confidence source is wrong.
- Eq 12.16-17: independent cumulative fusion = addition of evidence counts.
  Applying corroboration percentage as if all units had identical certainty is
  not equivalent to that fusion.

X's official Community Notes algorithm description, live during research:
- Overview: https://github.com/twitter/communitynotes/blob/main/documentation/under-the-hood/ranking-notes.md
- Official source repository: https://github.com/twitter/communitynotes/tree/main/sourcecode

X learns a sparse, global note-rater model, not a simple personalized weighted
average. It uses one-dimensional matrix factorization with user/note intercepts,
ratings across viewpoints, a five-ratings minimum, cross-viewpoint Net Helpful
Minimums, rater-engagement and rater-independence safeguards, confidence checks,
and other outlier/abuse filters. It then gives notes a single global intercept
score, rather than our viewer-personalized projection.

That means X is a useful reason to preserve uncertainty and acknowledge
independent evidence, but **not** permission to claim that:

- a fixed per-tag trust projection gives an objective probability of truth;
- a pair of people who often disagree automatically represents one opinion camp;
- an outsider or habitual contrarian is intrinsically more accurate;
- a scalar boost for correlation or “outside camp” support is the same algorithm.
  Current `community.crossCampSupporters` is deliberately only a prominence gate,
  not an authority to elevate every such vote.

## Recommended conceptual change: confidence-weighted quality fusion

Distinguish **competence of the author on topic** (already used for author trust)
from **skill at evaluating claims/corrections** (`fn:fact-checking` and related
validation history). For ordinary post-quality aggregation, use the rater's
opinion on the evaluated topic. That opinion itself may be thin, so `P` alone is
insufficient to represent endorsement mass.

Let each rating by rater \(i\) contain directional quality \(q_i\in[0,1]\)
with ordinary unit mass \(m_i=1\). Retain the current `FromLean` semantics:

\[
(q_i,m_i)\mapsto
\begin{cases}
r_i=(2q_i-1)m_i, & q_i>0.5\\
w_i=(1-2q_i)m_i, & q_i<0.5
\end{cases}
\]

A neutral \(q_i=0.5\) is abstention, not a negative rating and not full belief.

For the rater and evaluated topic, look up the viewer's opinion. Use confidence
in that opinion as the fusion weight:

\[
c_i = b_{i,\mathrm{topic}}+d_{i,\mathrm{topic}}
      = 1-u_{i,\mathrm{topic}}.
\]

Then fuse the weighted masses:

\[
R=\sum_i c_i r_i,\qquad W=\sum_i c_i w_i.
\]

Read the result as the current projected opinion:

\[
b=\frac{R}{R+W+2},\qquad d=\frac{W}{R+W+2},\qquad
u=\frac{2}{R+W+2},\qquad Q=b+0.5u.
\]

This is a viewer-specific quality projection subject to available trusted
information. It is not a universal post truth score and not an empirical truth
claim about the rater.

### Why include confidence \(c=1-u\)?

\(P\) projects belief plus base-rate-adjusted uncertainty. Two raters can have a
similar \(P\) while one has extensive hard-to-change history and the other has a
single weakly supported endorsement. Treating both equally because \(P\) is
similar discards the difference in evidence quantity. Scaling actual fusion mass
by \(c\) keeps that distinction visible in its effect.

Unknown \(c=0\) does **not** mean “bad person” and must not become automatic
label application or deletion. It means no demonstrated option-relevant
credibility that can be used to offer this particular confidence-weighted
assessment.

### Empty/thin evidence and cold start

Preserve `QualityFound` or an equivalent explicit marker distinct from
`NumRaters` and `avgQuality=0`.

- Raw count says “this many rows/direct judgments were observed”; it does not
  prove their relevance or validity.
- Zero effective confidence-weighted mass means “not enough qualified evidence
  for this weighted projection”, not a post quality of zero.
- Keep those posts in the existing benefit-of-the-doubt/recency/backfill
  behavior. They do not disappear or become bogus distrusted posts.
- Do not hide this absence behind a computed \(P=0.5\) without telling the user
  how much actual evidence backs it. \(P=0.5\) can mean “nothing is known”.

No fake pseudocount is necessary for a first version. In particular, do not
silently fall back to the old unweighted mean whenever trusted coverage is weak.
If a user opt-in crowd fallback is later provided, label it separately rather
than pretending it is confidence-weighted content assessment.

## Self-rating: keep preferences separate from validated skill

There are three roles, often accidentally collapsed:

1. **The viewer rates somebody else's post.** Their judgment can already update
   the *post author's* quality-based author trust under the post's tags. Keep
   this existing process. It does not validate the viewer as a general expert.
2. **The author rates their own post.** That is a self-assessment, not an
   independent external review. Do not treat it as validation of the author or
   invent evidence of external post quality. Preserve its meaning as a stated
   author position if currently represented.
3. **The user wants to calibrate how much their own judgments affect their own
   feed.** This is legitimate **preference**, not validated expertise. Offer an
   explicit, individually named confidence/preference weight only if desired.
   Document that it is a user-set choice. Never derive a roster of formally
   trusted topic experts merely from those choices.

**Do not automatically add positive `fn:fact-checking` evidence when somebody
rates their own work or agrees with themselves.** Existing self-vote/own-check
exceptions describe a viewing preference, not proof that the check is correct.

Validated skill should come from later corroboration of judgment by other
participants, with independence and cross-camping described honestly. One's own
raw agreement is not empirical validation. Agreement with the viewer is just
what the independence heuristic is meant to prevent from being inflated.

## Important consequences and non-goals

- **Do not unify or average every kind of trust into the same score.** Raw topic
  author trust, `fn:fact-checking` skill, and preferences remain separable.
- **Do not weigh agreement ratings into author trust.** Only quality judgments
  update that author-trust mechanism. Agreement participates in stance-aware
  pool composition and friend testimony instead.
- **Do not invent a promotion boost for being outside a camp.** A co-rating pair
  with different histories is not proof of different worldview camps or of
  accuracy. Net helpfulness and prominence support already have separate
  `community.discountedSum` and `crossCampSupporters` paths; ordinary ratings
  should not duplicate or bypass them.
- **Do not duplicate ratings.** The existing `(post_id, rater_pubkey)` key and
  latest-valid-revision behavior remain canonical.
- **Do not remove all strangers from the feed because they lack a weighted
  review score.** Their content can retain BoD/backfill and agreement-aware
  exposure; the ranking truth about evidence must just be honest.
- **Derived repost/reaction evidence is not automatically equivalent to explicit
  compass ratings.** Preserve the established explicit-vs-derived row
  semantics during this change; do not accidentally mint two full-strength votes
  from the same person and post.

---

# IMPLEMENTATION PROMPT

## Assignment

Implement **confidence-weighted post-quality aggregation in Hyfae v2**, without
inflating self-expertise or creating a second trust framework. The task directly
addresses the currently unweighted `AVG(quality)` that feeds ranking.

Start an isolated jj workspace. Do not use git commands. Preserve the user's
unrelated working changes and respect `CLAUDE.md` / `AGENTS.md` conventions.
No full-tree formatter or unrelated refactoring. Use existing naming and module
composition boundaries. At most two subagents total if subagents are useful.

Example workspace setup (directory names are illustrative):

```sh
cd ~/Skola/Vysoka/muni/diplomka/hyfae/v2
jj workspace add ../v2-confidence-weighted-ratings
cd ../v2-confidence-weighted-ratings
```

Do not describe or bundle the parent workspace's unrelated changes. Describe
this discrete unit when it is completely verified:
`jj describe -m "feat(rating): weight post quality by topic confidence"`, then
`jj new`.

## Required semantic contract

1. Replace direct use of raw `AVG(quality)` by a **per-viewer** confidence-
   weighted post-quality projection, using the formula in the research note.
2. For each rater, select the opinion for the evaluated topic using the
   **existing match rules** for tag selection and overall/fallback author trust.
   Prefer the appropriate selected tag's confidence \(c=1-u\); do not introduce
   a second tag alias or matching convention.
3. Convert each direct quality judgment with **`wot.FromLean`**, then weight its
   actual evidence mass by the relevant confidence, not by projection alone:
   \[
   (R,W)=\sum_i c_i\cdot FromLean(q_i,m_i)
   \]
4. Derive `(b,d,u)` and `P` from fused counts with prior `W=2` and base rate 0.5.
   Preserve existing **author-history** 180-day forgetting, but do not introduce
   a second recency clock for direct judgments. Pass projected quality `P = b+a·u`
   to the existing post-rating ranking, which continues with
   `0.7·avgQuality + 0.3·authorTrust + 0.25·tagInterest`.
5. Return an honest **found / coverage / effectiveMass** signal alongside the
   projection. Raw number of raters is distinct from qualifying evidence mass.
   Zero effective mass must not become fake zero quality, automatic banishment,
   or a confident \(P=0.5\).
6. **Neutral quality 0.5 is abstention.** It cannot be converted into negative
   evidence or weighted manually to manufacture credibility.
7. Apply the same weight to independent evaluations of the same subject across
   competing tags **by reusing** the current selected-tag conventions. A post
   with multiple tags must not double-accredit the same rater just because the
   tag set is wide.
8. Retain explicit-versus-derived distinction and latest-valid-revision
   semantics; one (post,rater) is one meaningful input.
9. Keep the existing author-trust write calculation separate from this read-time
   confidence-weighted review projection. Do not double-assign positive author
   competence both direct and as a fact-check skill bonus.
10. Reject self-expertise inflation:
    - a direct judgment of somebody else's post can still inform the existing post
      author trust;
    - **a rating whose author pubkey equals the post author's pubkey must not
      contribute evidence of that post's externally earned quality.** Remove such
      rows from the confidence-weighted external review aggregate, rather than
      pretending they are neutral validation. Preserve their meaning as a stated
      self-assessment, without conferring a trusted reviewer's bonus;
    - other explicit self-preference, if supplied, must be a named user preference,
      not fact-checking evidence or a global empirical-skill increase;
    - no automatic `fn:fact-checking` credit or personal correctness boost from
      self-agreement.

## Integration and compatibility

Before editing, map and update every consumer of `SummaryForPosts`, including
`feed_builder.go`, `editions.go`, and `post.go` / engagement enrichment, docs,
tests, API types, frontend models, and simulator consumers. Do not leave some
screens using raw crowd means and others using the new personalized projection
without naming that difference explicitly.

Prefer **one shared aggregation entry point** to duplicating the formula in the
feed, editions logic, and engagement JSON. Preserve existing contracts such as
quality-found / absent semantics. If an API field acquires new meaning, rename
and migrate every caller and update its documentation instead of silently
changing only the backend interpretation.

Architecture constraints:

- Weighted values are **viewer-specific**. Do **not** persist a single global
  weighted-average in rating stores as universal truth.
- Batch ratings once for the feed window/edition group rather than querying
  once per post and rehydrating `WoTEngine` once per rater-fetch. `WoTEngine`
  rehydration stays a bounded per-feed operation, not once per rating or post.
- Use the existing per-(viewer,target,axis) opinion access and selected-tag
  fallback behavior. Do not query every tag independently per post or make
  direct SQL imitate the subjective-logic cache.
- No production duplicate of the author-trust calculator or target calculation
  graph. No minimal-final-stub, mock fallback, fake correct-score shortcut,
  or arbitrary “outside camp” multiplier.
- No new abstraction unless it makes a meaningful caller-shared contract.

## Required behavior tests (write them first / prove red-before-green where practical)

1. Two raters with the **same quality judgment but different topic confidences**
   affect the projected quality differently. Assert handcrafted numerator,
   denominator, projected triple, and resulting pool position — not mere inequality.
2. Counting more highly trusted independent testimony increases mass; a strongly
   similar co-rating chorus does not become an automatic proof of correctness.
3. The same actual rating maps to opposite examples in two distinct viewer
   topics correctly; neutral 0.5 has no directional mass.
4. Negative / neutral-credibility / absent-rater cases have explicit coverage
   and uncertainty outcomes, never a magic expert-free zero score or an
   exhausted fallback to the old mean.
5. Multiple tags: highest appropriate tag selection plus customary overall
   fallback, no invented second vocabulary or accidental tag-wide double-count.
6. One rater's revised rating replaces their input canonically. Recount cannot
   inflate confidence or force more independent votes than the rater owns.
7. Equal crowd average but distinct rater trust graphs produces different
   individualized feed positions while *identical input history* replays yield
   unchanged pure behavior.
8. Author-rates-own-post is handled as a self-declared position with no
   automatic increase in self-judgment-expertise. A rating of somebody else's
   post still updates that author's legitimate quality-derived trust.
9. Self-preference is used only as a declared personal preference if introduced;
   it cannot masquerade as cross-camp validation or grow `fn:fact-checking`
   evidence from nowhere.
10. Inclusion of the explicit invention ban: agreement with a particular viewer
    does not prove whether a rater is objective, right or properly independent.

Use unit tests for formulas and feed-level tests for placement and uncertainty.
Update or delete tests that pin the previous unweighted average because it was
old implementation behavior; never keep tautological expected averages just to
make the test suite green.

## Controlled verification

1. Run the focused new tests plus full backend and hyfsim suites with the native
   SQLite flag required by this repository:
   `GOFLAGS=-tags=sqlite_fts5 go test ./... -count=1`.
2. Run meaningful race tests of modified packages, not blanket assertions that
   “race passed” while excluding them. If real-WSS hits already-documented
   upstream races, report that limitation explicitly and separately; do not
   downgrade code problems to “upstream flakes”.
3. Execute the compiled application binary / actual changed reading path:
   create a small source scenario and replay the **exact same action trace**
   with rater weights as the only changed input. Assert and print raw crowd
   quality vs new weighted quality, coverage, uncertainty, and the final feed
   positions. Prove one authorship change from topic A to B does not change the
   positions due to a loop or favoritism artifact.
4. Ensure the earlier CLI workflow has not broken quality summary consumers,
   editions, or backend API freshness checks; regenerate docs with the
   repository's `apidocgen` command when contracts change.
5. Do not commit generated ephemeral relay ports, test databases, binaries, or
   modified run fingerprints. Leave the workspace clean at review handoff.

The acceptance criterion is not merely that a weighted function compiles.
The behavioral result must change appropriately when rater confidence/topic
varies, must stay absent when qualified evidence has no useful coverage, and
must never interpret one's own rating as independent proof of one's expertise.
