# The WoT model: axes, derivation, hierarchy, backends

Type: grilling
Status: resolved

## Question

Pin the WoT model precisely enough to build against.

- **Axes.** Agree/disagree and quality, both per-tag, LessWrong-inspired. What are their ranges and defaults? Is quality a property of a post, of a person, or both?
- **Derivation.** Does per-tag trust in a *person* accumulate from ratings of their *content*, or is it set directly? The live tree has both — `trust_evaluation` (direct, per-tag `weight` + `agreement`) and `post_rating` (content). How do they combine, and does a user ever rate a person directly?
- **Hierarchy.** Tags are hierarchical with a `parentTag` fallback. What is the exact fallback rule when no rating exists at the precise tag, and how far up does it walk?
- **Pluggable backends.** v3 is built so there can be multiple WoT backends. What is the seam, what does a backend compute, and what is the second implementation that justifies the abstraction?
- **Reconciliation.** Which live `trust_evaluation` columns survive, which are renamed, and what happens to `friend_trust` (peers' opinions).

Outcome rewrites ADR 0016 and the WoT terms in `CONTEXT.md`.

## Answer

Resolves the axes, derivation, override, tag-credit, engine-instance and normalization questions. **Two parts are deliberately not resolved here** and were re-ticketed: the propagation algorithm (see [How trust propagates](15-trust-propagation-model.md)) and tag hierarchy, which turned out to be a tag-model question (folded into [What a tag is, globally](03-what-is-a-tag.md)).

### Axes and where ratings attach

**Ratings attach to content; per-tag person-trust is a derived aggregate.** Two axes, LessWrong-style: **agree/disagree** (signed) and **quality** (unsigned). This is already what the live tree does — `RecordPostRating` writes `post_rating`, then recomputes `trust_evaluation(author, tag)` as the running mean of that author's rated posts under that tag.

**A user may also set person-trust directly, overriding the aggregate.** Needed for cold start: with ~10 testers, almost everyone has no rated content on day one and would otherwise be invisible.

**Future, not now: `pledge`** — vouching that a person *has knowledge* in a tag, as distinct from rating their content. Recorded as vocabulary so the model leaves room for it; unbuilt and out of scope for the least-viable product.

### Tag credit for a multi-tag post

**All tags on the post are credited, corrected socially rather than mechanically.** A rating on a post tagged `#biology` and `#nutrition` credits the author in both. The correction is **tag-repair**: someone the rater trusts within a tag may propose removing an irrelevant tag, and disagreeing with a valid repair costs the proposer trust in that tag.

Mechanical alternatives (dividing credit across tags; the rater picking a tag; using the tag-community the rater was viewing in) were considered and rejected in favour of social correction, consistent with tags-as-WoT-moderated-communities.

The mechanism is already half-built: `pkg/twitter` has a `hyfae/tag-repair` NIP-32 namespace.

**Accepted consequence**: repair is *reactive*. Trust from a spam-tagged post is banked before anyone corrects it, and at 10 testers there may be nobody watching a given tag to notice. Accepted for the least-viable product, not solved.

### Correction (from [How trust propagates](15-trust-propagation-model.md))

**A lighter-weight entry point into the Agreement axis is needed alongside `Rating`.** When commenting, quote-sharing, or resharing, a user should be able to attach an agree/disagree stance ("`intent`") without writing a full rating — feeding the Agreement axis only, since sharing something doesn't implicitly judge how well-made it is. An `intent` tag already exists in `pkg/twitter`'s outgoing event construction (found during the P2P audit); its current meaning needs reconciling with this before assuming it's the same concept. Full design deferred — see the map's Not yet specified.

### Correction (from [How trust propagates](15-trust-propagation-model.md)'s research)

**"One engine, one instance per axis, same algorithm" does not survive propagation.** [Prior art: distributed trust propagation algorithms](14-trust-propagation-prior-art.md) found that signed propagation (agreement) can make a user distrust *himself* through a cycle — EigenTrust-family algorithms delete negative trust outright rather than propagate it. So agreement must take exactly **one signed hop weighted by propagated quality, and never iterate**, while quality propagates normally over 2 damped hops. Two instances of literally the same algorithm is no longer the shape; the two axes need different propagation rules. Full resolution deferred to [How trust propagates](15-trust-propagation-model.md).

### Engine instances

**One engine instance per axis** — a trust/agreement graph and a quality graph, same algorithm, separate data. This is what v3's own doc comment proposes (`trustGraph := NewWoTEngine(cfg)`, `qualityGraph := NewWoTEngine(cfg)`), and it is cheaper than one engine handling two semantically different axes, since agreement is signed (−1..1) and quality is not — they do not share arithmetic.

Corrects an earlier misdescription: "pluggable WoT backends" does **not** mean swappable ranking algorithms. It means multiple instances of one engine. The user has flagged this as possibly worth redesigning.

**Factual correction recorded**: v3 has no second axis at all — not "scaffolded but unused". `pkg/v3/wot` is a single `float64` per node and its schema is `wot_self(tag, target_id, score)`. The two-axis scaffolding exists only in v2's `trust_evaluation.agreement`, which is written and averaged but has **zero production readers**.

### Scores must be bounded and comparable

A score must mean the same thing across users — displayable, thresholdable, comparable. v3's `S[a] = W1·t[a] + W2·W3·Σₙ(t[n]·M[n][a])` is an **unnormalized sum**, so a user with 50 friends scores everyone higher than a user with 5. Normalize by the sum of contributing friend trusts — a weighted average, not a weighted sum.

Two existing consumers break silently without this: the 1–5 star display, and `pkg/wiki/synthesis.go`, which picks the canonical article revision by comparing scores *across authors*.

Note a mirror-image flaw in live: `Overall` is an unweighted arithmetic mean across tag rows, so someone rated in one niche tag ranks equal to someone rated across twenty.

### Also recorded

- Live `Score` is not a blend of anything — it is `Weight × 5.0`, a pure rescale.
- Live's `friend_trust` table is **write-only dead storage**: `FriendTrustFor` has zero call sites, and no transitive computation exists anywhere in the live tree.
- WoT is currently decorative almost everywhere: ~17 call sites, nothing gates or filters, and the twitter feed orders by `created_at DESC` despite computing and shipping a `wotScore`. The only genuine WoT-driven ranking in the product is wiki revision synthesis.
