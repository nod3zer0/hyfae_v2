# Trust as evidence, opinion as view: the subjective-logic kernel

Date: 2026-10-25
Status: accepted
Number: 0039 — filed as 0038, renumbered 2026-10-28 when the SL and
    WebRTC lines merged and both had claimed it (theirs was filed first by
    hours, main's is what its code cites). Earlier text citing "ADR 0038"
    about trust, evidence or the opinion view means this document; 0038 is
    media now.

## Context

The trust engine (ADR 0008, 0009, 0028, 0033) carries trust as scalar
point estimates. Everything the scalars were asked to say next —
confidence displays ("your first rating moves this author's trust a
lot right now"), benefit-of-doubt thresholds, cross-camp requirements
for check votes — has no carrier: a point estimate cannot express *how
thin* the evidence under it is.

An audit against Jøsang's *Subjective Logic* found structural
alignment with an absent calculus: hyfae already propagates along
trust referral paths, weights testimony by trust, and treats context
as per-tag axes — but discounts into a scalar instead of toward
uncertainty, averages testimony that is independent, and can neither
fuse nor forget evidence. The audit is not itself a citation;
`/.scratch/subjective-logic/sources.md` holds the page-referenced
operator definitions this ADR relies on (ticket 01).

## Decision

The unit of trust storage is **evidence**, not score. Per (viewer,
target, axis) we store Dirichlet evidence counts (r, w) — units of
positive and negative testimony. Every derived quantity is a *view*
computed at read time:

- the opinion ⟨b, d, u⟩ via the Beta mapping with prior weight
  **W = 2** (the value forced by "vacuous opinion ↔ uniform
  Beta(1,1) at base rate ½", book pp.27-28);
- the single projected read **P = b + ½·u** (Eq 3.2, p.24);
- fusion of independent testimony is **addition of counts** —
  Theorem 12.2 (p.227), not a formula we approximate;
- a manual trust slider is **pseudo-evidence at strength E = 4**
  units (four ratings) in the direction the user stated;
- forgetting is **count decay** with a 180-day half-life,
  λ applied lazily at read (Eq 16.5-16.6, p.293 — the skip form
  makes lazy ≡ eager, given decay-then-add at every write);
- dependence between two raters is corrected with a first-person
  `dis(X, Y)` statistic — the Laplace-smoothed sign-conflict rate
  over co-rated posts, floor n_min = 5 — used to interpolate between
  cumulative and averaging fusion (the hybrid Jøsang acknowledges at
  p.231), **not** presented as a formal SL operator.

Propagation uses one discounted peer-report hop (ADR 0028);
`computeTag` never iterates a second hop. The older "two damped hops"
wording in this ADR and ADR 0009 is historical; what changes here is the
arithmetic inside the one-hop report calculation. The book's own remark that a long referral
chain's reliability product "quickly becomes useless" (Table 14.2,
p.261) supports refusing to chain fused reads transitively.

## Neutral quality is abstention, not certainty (2026-11-09)

A rating quality `q` expresses direction and confidence separately. It is not a Bernoulli observation mass by itself. For every rated row with scale factor `m`, the directional conversion is:

- for `q > 0.5`: `r = (2q − 1)·m`, `w = 0`;
- for `q < 0.5`: `r = 0`, `w = (1 − 2q)·m`;
- for `q = 0.5`: `r = w = 0`, retaining maximum uncertainty.

The prior `r = q·m`, `w = (1 − q)·m` conversion incorrectly treated every midpoint rating as one unit of balanced testimony and reduced uncertainty in response to "I do not know." That conversion is removed, including its unused pooled-average helper. The per-row decay history is retained, so strong positive and negative judgments both remain evidence rather than cancelling through averaging.

The `OverrideMass` scale factor still scales confidence for a manual override; it does not promise the historical full four-unit mass for intermediate values. Binary moderation votes and explicit Dirichlet accrual keep their provided evidence values. Endorser-prediction accuracy is a separate Bernoulli match statistic and must not be passed through the quality-direction conversion.

## Consequences

- **u exists now.** Every surface that wants to say "we're not sure
  yet" or "ask more friends" reads the uncertainty dimension instead
  of inventing parallel confidence counters. Display decisions for it
  stay owned by `.scratch/transparency-and-confidence`; u is the
  viewer's own and never a public number.
- **Writers add counts.** Any future code path that *sets* a trust
  score instead of adding evidence is structurally wrong — it erases
  u and breaks decay. The engine API is shaped so addition is the
  only write.
- **Constants live in one config place** (W, E, half-life), each
  carrying its ticket-01 justification; no unsourced magic numbers
  downstream.
- **The wire carries (r, w)**, widened without back-compat shims
  (unreleased network; existing trust strings derive to the same
  counts, which serves as the backfill check).
- **Decay bounds mass** (Eq 16.8: R_∞ = e/(1−λ)), which is what
  retires `implicitTrustCap` — a hard ceiling the audit wrongly
  claimed "falls out of u". The scalar cap had no home in the
  calculus; decay's soft bound does.

## Alternatives considered

- **Store the opinion triple** ⟨b, d, u⟩ directly: rejected. The
  b+d+u=1 invariant must be maintained on every write, W gets baked
  into rows retroactively wrong when retuned, and decay has no
  canonical meaning on a triple (what does halving u mean?).
  Evidence counts have none of these problems and fuse by addition.
- **Derive opinions on the fly per read from raw events**: rejected
  on cost; accrual tables with read-time decay are the same math
  with bounded work.
- **Hard-override column** for manual trust next to evidence:
  rejected as a second storage path every consumer must know about.
  Pseudo-evidence at E=4 is one path; recorded here as the fallback
  if user testing shows people object to their stated trust diluting
  over time.

## Divergences from the book, stated plainly

- **Cross-tag composition** (mean of P across a post's tags) is a
  modeling choice the formalism does not make for us; the book is
  silent on composing opinions across contexts.
- **Dependence correction** is a measured heuristic (dis(), the
  cumulative/averaging hybrid of p.231) where a fuller treatment
  would want estimated dependence matrices — open in the literature
  itself, not merely unimplemented here. X's production answer to
  the same problem is learned matrix factorization with safeguard
  re-runs; ours is priced for a friend graph (sources.md §3).
- **Agreement stays first-person and never fuses** (ADR 0009). This
  is deliberately *stronger* than the book's advisory-trust
  practice, which happily discounts and fuses an advisor's stance:
  a predicted agreement is nobody's real stated position, and
  blending it manufactures false consensus. Quality and flag
  evidence fuse; agreement remains an ordered list of real stated
  positions (ADR 0033).

## Interactions

ADR 0008 (multi-tag credit) and 0028 (two-hop propagation) stand —
this ADR changes the arithmetic, not the topology. ADR 0030/0034's
tier ladders and fact-check/wiki verdicts keep their shapes; their
internals become fused evidence with P-thresholds instead of weighted
scalar sums.
