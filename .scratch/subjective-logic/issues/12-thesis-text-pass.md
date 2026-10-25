# 12 - Thesis pass: framing, limitations, future work, figure

Type: task
Status: open
Blocked by: 01, 11 (drafts may flow earlier)

Target: `diplomka/Fithesis4-diplomka/fi-pdflatex.tex`,
§`sec:multi-dimensional-system` and §`sec:trust-calculation` (and
`sec:warning-system` where flag tiers are described). "Subjective"
appears nowhere in the tex today — this is new text, and the
zadání is unchanged: the committee grades against the locked
assignment, this work *strengthens* the discussion of requirement
(d)-style claims, it doesn't add graded items.

## The claim, worded to survive the committee

Not "we implement subjective logic." The honest, stronger shape:

> The trust model adopts subjective logic's *propagation
> discipline* — bounded-depth damped referral, trust-weighted
> testimony, contextual per-axis opinions, base-rate shrinkage as
> evidence thins — while its opinion calculus is deliberately
> reduced: opinions are carried as Dirichlet evidence counts
> (r, w) with ⟨b, d, u⟩ derived at use, the single base rate fixed,
> and dependence between testimony corrected by a first-person
> heuristic rather than the formal α-operator. We state what the
> reduction costs (dependence error, §limitations) and what the
> formalism recovers (the uncertainty dimension, §design) — and
> show the seams were cheap: aggregate queries that already
> existed, a wire widening, no new subsystem.

(Word to taste; every clause must stay true of the code as landed —
check against 02/03/05-08 bodies, not against this sentence.)

## Sections to write/update

1. **Design**: the opinion calculus as landed — evidence space,
   derivation, P, discounting in Term 2, fusion at the wiki/flag/
   check sites, forgetting as decayed counts. Cite Jøsang by page
   from ticket 01's notes for every operator named.
2. **Deliberate divergences** (each one sentence of why):
   agreement never derived or fused — ADR 0009, *stronger* than
   SL's advisory-default practice; cross-tag mean-of-P (the
   formalism is silent on context composition); heuristic
   dependence correction (below).
3. **Limitations — the dependence paragraph, agreed text**: event-
   level double-counting is prevented by (post, rater) keying
   (`ingestEndorsement`); *opinion-level* dependence — correlated
   testimony from distinct people (echoes, friends in one bubble) —
   is attenuated but not eliminated: trust-weighting damps
   untrusted-correlated sources by construction, the `dis()`
   heuristic discounts mutually-redundant *trusted* raters where
   co-rating data exists, and the residual error is bounded by the
   small direct-friend set. The principled treatment —
   consensus/α-dependent fusion — remains open in the literature
   itself, not only in this implementation.
4. **Future work, each with its reason**: formal dependent-fusion
   with estimated α-matrices; X's learned alternative (the ticket
   01 comparison: matrix factorization over millions of anonymous
   raters vs a friend graph's mutual-disagreement rate — two
   independent answers to one problem, cite the Community Notes
   repo/paper properly); dissent exposure (and the argument against
   building it now — it fights the trust-ranked feed, needs user
   testing); per-tag base rates (population prior vs first-person
   view tension — one honest paragraph); windowed decay.
5. **Evaluation**: ticket 11's figure(s) + traces, with the
   degradation-clause caption if the synthetic-trace fallback was
   used.

## Housekeeping

- `evidence.md` (thesis evidence ledger, per thesis-assignment
  conventions) gets a row per landed ticket.
- Update `CONTEXT.md`'s trust-model vocabulary if it still says the
  score is "the mean" (check, don't assume).
- ADR-0038 (ticket 04) is the normative record; the thesis cites it.

## Acceptance

Every "SL" claim in the tex verified against a landed ticket's
acceptance list; every cited formula carries a ticket-01 page ref;
`jj log` shows this ticket's text change separable from code
changes (writing lands in its own change).
