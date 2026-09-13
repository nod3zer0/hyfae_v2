# How trust propagates

Type: grilling
Status: resolved
Blocked by: 14

## Question

Split out of [The WoT model](02-wot-model.md), which settled everything except this.

The intended model: exchange trust tables with **direct friends only**; because each friend's table already reflects their own friends' views, trust spreads transitively over repeated rounds and "naturally converges". This is *epidemic* propagation, not the fixed 2-hop formula v3 implements.

Decide:

- **What is on the wire** — your own opinions, or your computed aggregate? This is the loop-versus-anonymity trade-off; anonymity was named as a deliberate goal, and own-opinions-only is the only structurally loop-free option.
- **Whether convergence is guaranteed**, and by what mechanism: normalization, damping, leave-one-out aggregation, or provenance tracking.
- **How far trust reaches** — the user was explicitly unsure about limiting to one hop. Epidemic exchange reaches arbitrarily far over time; is that wanted, or should reach be bounded?
- **How often exchange happens**, and what triggers it.
- **Storage shape**: v3 has `wot_self(tag, target_id, score)` and `wot_peers(tag, sender_id, target_id, score)`. With two engine instances (agreement and quality), does that become two table pairs, or one pair with an axis discriminator? Whatever the algorithm needs to persist decides this.
- **Sybil resistance**: what stops a ring of fake accounts mutually inflating trust — a risk that grows sharply once trust is load-bearing (see `docs/swot-analysis.md` risk #4).

Outcome completes the WoT design and, with it, ADR 0016.

## Answer

### Own opinions only; exactly 2-hop reach via local computation, not epidemic relay

The intended "epidemic, naturally converges" model doesn't hold mathematically — unnormalized repeated exchange diverges or collapses, and true epidemic reach is incompatible with contributor anonymity at this scale (aggregates are invertible even at 10 users). **Accepted trade-off: friend-scoped privacy instead of anonymity — your friends see exactly what you rated, strangers see nothing.**

The mechanism requires no relaying at all: everyone broadcasts only their *own* direct opinions to their *own* direct friends (already what `friendship.ShareTrustData` does). "2-hop trust" is then a purely local computation — your trust in friend N, weighted against the raw opinion N already sent you directly. Nothing is ever forwarded, so nothing can loop. Reach is capped at your direct friends' own directly-shared ratings, not arbitrary hops. Deeper reach later remains possible without a redesign: friends could relay *raw signed* third-party statements (still attributed, still loop-safe — a signed statement is idempotent no matter how many paths it arrives by) rather than aggregates. Future work, not now.

### The two axes use genuinely different propagation rules — quality 2-hop damped, agreement never derived at all

Quality (unsigned) propagates safely over 2 damped hops — averaging unsigned values is stable regardless of how paths chain, and trusting someone's judgment of quality is trusting a skill that plausibly generalizes.

**Revised mid-session, correcting the original answer**: agreement is **never derived or propagated for an individual**, not even one hop. The original 1-hop-weighted-by-quality design was mathematically safe (scaling one signed value by one unsigned confidence weight can't produce the sign-flip pathology described below) but conceptually wrong: trusting someone's *judgment* doesn't imply sharing their *opinion* — that's precisely why agreement and quality are separate axes, and deriving one from the other via a trust weight quietly collapses that separation. It also works against the axis's actual purpose (per [The WoT model](02-wot-model.md): letting someone find genuinely like-minded or genuinely opposing people) — a derived "predicted agreement" is nobody's real stated opinion, and surfacing it as though it were risks manufacturing false consensus, the opposite of what the debate-rot thesis is trying to fix.

**Corrected design**: only direct, first-person agreement exists. When browsing or filtering by agreement, the UI aggregates and **orders** real friends' stated agreement (most-trusted friends' actual positions surface first) but never blends them into a single number attributed to the viewer. This is ordering, not derivation.

The signed-value chaining hazard (below) explains why *quality's* propagation is capped at 2 hops rather than iterating further — it no longer motivates agreement's design, since agreement isn't propagated at all now. Kept for context: chaining signed values across multiple hops can flip sign in ways that produce incoherent results (the cited literature documents cases where naive signed propagation makes a node compute negative trust in itself) — this remains the reason nothing signed should ever be iterated, whichever feature might touch a signed value in the future.

### Storage, trigger, and sybil-defense confirmed

- **Storage**: one table pair with an axis discriminator (`wot_self`/`wot_peers` gain an `axis` column), not duplicate schemas per axis.
- **Trigger, revised**: on-change broadcast is kept — matches what's already built (rating a post already recomputes `trust_evaluation` and broadcasts a gift-wrapped trust-share) — but **debounced/coalesced**, not fired per individual rating. A rating spree collapses into one broadcast rather than one per action. This isn't a security defense (no budget/rate-limit system is being built), it's being a reasonable network citizen at negligible cost — the same category of fix as [Minimum backfill](07-minimum-backfill.md)'s jitter, not a new mechanism class.
- **Sybil defense**: confirmed none built now — nothing in that literature is non-vacuous below ~10⁴ nodes.

### Standing principle, elevated to the map: scalability is a real design constraint, not just a 10-user target

The user was explicit that "the goal is to build this app scalable, so we don't care about 10 people only" — the LVP is a *milestone*, not the ambition. This isn't new to this ticket (the "no scaling corner" shape already ran through [How trust propagates]'s own recommendation — the fixed 2-hop formula is a truncated series that extends by adding terms, not rearchitecting), but it's important enough to state as a standing principle for every remaining and future decision, not just this one. Recorded in the map's Notes.

### New, named but not fully designed: `intent`

Raised as a side note: when commenting, quote-sharing, or resharing, the UI should let a user attach their agree/disagree stance without writing a full rating — "same as a reaction." This is a lighter-weight entry point into the **Agreement** axis specifically (not quality — sharing something doesn't implicitly judge how well-made it is, only whether you agree with it). Notably, an `intent` tag already exists in `pkg/twitter`'s outgoing event construction, found during the P2P audit — this needs reconciling with the current tag's actual meaning before being treated as the same concept, not assumed. Recorded as a correction to [The WoT model](02-wot-model.md) and a new `CONTEXT.md` term; full design (exact UI, whether it's mandatory or optional on share/quote/comment) is not decided here.
