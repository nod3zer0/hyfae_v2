# 12 - Thesis pass: framing, limitations, future work, figure

Type: task
Status: resolved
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

## Answer

**Landed as one self-described change in the thesis repo (jj
`zwylznut`, "thesis pass: evidence-model arithmetic landed +
adversarial validation results"), separable by construction: it sits
on top of the owner's own un-described working change, pdflatex +
biber + pdflatex × 2 build clean, and Figure 4.2 renders (checked on
the built page).** What the tex gained, against the ticket's five
items:

1. **§sec:trust-calculation** — the propagation equation had never
   been updated past ticket 03: it still showed
   `W1·t[a] + W2·W3·(weighted average)`. Now it is the landed
   formula — `E = t ⊕ Σₙ M[n][a] ⊗ t[n]` — Def 14.6 (p.256)
   discounting, Thm 12.2 (p.227) count-addition fusion, boundedness
   structural, strangers contributing mostly-u, and the two-hop
   rationale pinned to the book's own products-collapse table
   (p.261). Every named operator in the section now carries its
   ticket-01 page ref (opinion/triple Def 3.1 p.24, P Eq 3.2 p.24,
   W=2 ↔ Beta(1,1) pp.27-28, fusion Thm 12.2, discounting Def
   14.6, forgetting Eq 16.5–16.8 pp.293-294 incl. the landed
   180-day half-life sentence). Also fixed en route: "subject
   logic" typo; §sec:warning-system does not exist under that
   label — the flag-tier text lives in §multi-layer-verification
   and survives tickets 05/10 without contradiction (it speaks of
   effects, not tally arithmetic, so it needed no edit).
2. **Divergences**: agreement-never-fused ✓ (pre-existing, ADR
   0009, untouched); cross-tag mean-of-P named as the free
   modelling choice ✓ (pre-existing, untouched); heuristic
   dependence ✓ — its paragraph now reads ticket 12's agreed shape:
   event-level keying prevented by construction, opinion-level
   dependence attenuated-not-eliminated, residual bounded by the
   small direct-friend set, principled treatment open in the
   literature (not only here), cited Def 12.5/12.7/p.231.
3. **Limitations** (conclusion) — re-validation status corrected
   (paired scripted campaigns executed; population-scale pilots not
   re-measured), plus the dependence-residual sentence.
4. **Future work** — the adversarial re-runs item replaced by the
   honest remainder (the 50-persona LLM pilots under the new
   engine); new windowed-decay item; the formal dependent-fusion
   item carries the ticket-01 Community Notes comparison with its
   proper citation (\cite{Wojcik2022BridgingAlgorithm}) — MF over
   anonymous millions with hourly retrain and safeguard re-runs vs
   a friend graph's one self-join disagreement rate, two priced
   answers to correlated testimony — and the dissent-exposure
   sentence kept with its reason.
5. **Evaluation** — §sec:eval-adversarial went from
   designed-but-pending to measured: campaigns described as
   actually executed (trusted ring, quality-axis dissent), the
   ticket-11 numbers (0.250→0.793; 0.103→0.416 below base rate;
   splits 0.398/0/0.602 and 0.078/0.270/0.652), figure included at
   `images/fig-before-after.pdf` with a caption that says exactly
   what kind of evidence it is (fixed-input, deterministic,
   real-engine — the clause's kind, determinism verified so the
   clause itself never had to fire), and the threats bullet + eval
   summary half-lines updated to match. The 50-persona re-run
   stays promised, not hidden.

**Housekeeping**: `evidence.md` got its dated row-block per ticket
under (d) plus the (g) update (suite exists, what's still open);
CONTEXT.md was checked — no "score is the mean" vocabulary survives;
ADR 0038 was already cited in the implementation chapter and stays
the normative record.

**For the owner to review (draft status)**: the prose is in the
thesis's voice but is this session's draft — wording review is the
owner's pass before submission; the figure could be reproduced as
inline pgfplots for font consistency (the matplotlib PDF at
0.95\textwidth is what's shipped; its dataviz provenance and palette
validation notes are in `validation/compare.py`); and one
pre-existing 29pt float overflow in the appendix
(`fig:verification-infographic`) was left alone as not-this-
ticket's. The thesis repo's other workspace change
(`okxpmmqr`, the owner's own tex + mermaid edits from 2026-10-25
22:23) was left unnamed and untouched.
