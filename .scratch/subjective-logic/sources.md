# Sources and parameters — ticket 01 reference

Page references are **book pages** of Jøsang, *Subjective Logic* (Springer
2016); the local PDF page = book page + 19. Community Notes references are
file paths + section names under
`~/Skola/Vysoka/muni/diplomka/books/communitynotes/`.

## 1. Operators and mappings (thesis citations)

### Opinion mapping (ch. 3)

- Binomial opinion ω = (b, d, u, a), b+d+u = 1 — Def 3.1, Eq 3.1, **p.24**.
- Projected probability P(x) = b + a·u — Eq 3.2, **p.24**.
- Beta evidence model: α = r + aW, β = s + (1−a)W — Eq 3.7, **p.27**.
- Expected probability E(x) = (r + aW)/(r + s + W) — Eq 3.9, **p.27**.
- **Evidence→opinion mapping**: b = r/(W+r+s), d = s/(W+r+s),
  u = W/(W+r+s) — Def 3.3, Eq 3.11, **p.28**. The vacuous opinion
  (0,0,1,½) maps to the uniform Beta(1,1) iff W = 2 — **pp.27-28**
  ("the prior Beta PDF ... with default base rate a = 0.5 is the
  uniform PDF"). W = 2 is the forced value for binary domains; W > 2
  only for |X| > 2 (p.33).
- Aleatory vs epistemic opinions — §3.3, **p.23**: epistemic opinions
  (testimony, not statistical sampling) should be
  uncertainty-maximised — §3.5.6, pp.37-38. Hyfae's ratings are
  testimony: the epistemic discipline applies site-by-site
  (tickets 03, 07, 09).

### Fusion (ch. 12)

- Situation classes — §12.1.2, **pp.212-213**: BCF (constraint),
  CBF (cumulative: independent evidence, more sources = more
  evidence), ABF (averaging: dependence assumed, idempotent — more
  sources does NOT mean more evidence), WBF (weighted: weights by
  confidence c = 1−u, vacuous opinion is neutral), CCF (consensus &
  compromise).
- Operator selection procedure — Fig 12.2, **p.214**: three binary
  questions (conflict visible? two equal arguments → less u? vacuous
  argument neutral?).
- **Cumulative fusion ⊕** — Def 12.5, Eq 12.14-15, **p.226**;
  **Theorem 12.2, p.227: ⊕ is equivalent to simple addition of the
  evidence parameters** (Eq 12.16-12.17). This is the load-bearing
  citation for storing (r, w) instead of (b, d, u) (ticket 02).
- Epistemic cumulative fusion — Def 12.6, **p.228**: aleatory ⊕ then
  uncertainty-maximise.
- **Averaging fusion** — Def 12.7, Eq 12.18-19, **p.230**; Theorem
  12.3: equivalent to averaging the evidence parameters (Eq
  12.20-21, p.231). ABF "represents a generalisation of the
  dependent consensus operator" and "it is possible to combine
  cumulative and averaging fusion in a hybrid fusion operator"
  [Jøsang ref 54] — **p.231**. The hybrid remark licenses a
  dependence-weighted blend between cumulative and averaging (the
  dis() mechanism).
- Weighted fusion — Def 12.8, Eq 12.22-25, **pp.231-232**; Theorem
  12.4: confidence-weighted evidence average, c = 1−u (Eq 12.26-27,
  p.233).
- Consensus & compromise fusion — Def 12.9, Eq 12.28-38,
  **pp.233-235** (three-step: consensus min, compromise
  redistribution, merge).

### Trust: discounting, fusion, revision (ch. 14)

- Referral vs functional trust; scope-consistency criterion —
  §14.2.2/14.2.5, **pp.251-254** (Defs 14.4-14.5).
- "The safe and conservative approach to trust transitivity is to
  assume that distrust in a node ... contributes to reduced
  confidence in the opinion about the target" — **p.251**.
- **Trust-discounting operator ⊗** — Def 14.6, Eq 14.5-14.6,
  **p.256**: b′(x) = P_T·b(x), u′ = 1 − P_T·Σb(x), a′ = a, where
  P_T is the **projected probability of the trust opinion**
  (probability-sensitive discounting, §14.3.1 p.255). Belief shrinks
  toward the u-vertex; complete distrust (P_T = 0) yields the
  vacuous opinion; complete trust reproduces the advice.
- Multi-edge: path reliability = product of edge projected
  probabilities P^{A1}_{An} = Π P_i — Eq 14.13, **p.259**; Def 14.7,
  Eq 14.14, **p.260**. Empirical remark: products collapse fast
  (0.76³ = 0.44, Table 14.2 p.261) — "a long path of indirect trust
  quickly becomes useless" (p.261). Direct support for hyfae's
  bounded-depth (2-hop) propagation, ADR 0028.
- **Trust fusion** — §14.4, Eq 14.17, **pp.262-263**: fuse the
  pathwise ⊗-discounted opinions with any ch.12 operator chosen per
  the Fig 12.2 criteria (the book's example uses ⊕).
- Trust revision — §14.5, **pp.265-267**: conflict DC = PD·CC
  (Eq 14.19-22), uncertainty differentials UD (Eq 14.23), revision
  factors RF = UD·DC (Eq 14.24), revised opinion moves toward
  distrust (Eq 14.25-26). Candidate formal backing for the wiki
  "contested" basis (ticket 07) if wanted later — currently fog.

### Reputation: decay and base rates (ch. 16)

- Binomial reputation score S = (r + Wa)/(r + s + W), "W = 2 is
  normally used" — §16.1.1, Eq 16.1, **p.291**.
- **Ageing / forgetting**: recursive decay
  R_{τ+1} = λ·R_τ + r_{τ+1}, with skip form
  R_{τ+n} = λⁿ·R_τ + r_{τ+n} — §16.2.2, Eq 16.5-16.6, **p.293**.
  λ∈[0,1] is the *longevity factor* per period; λ=0 forgets
  everything, λ=1 nothing.
- **Convergence with decay**: constant inflow e per period converges
  to R_∞ = e/(1−λ) — §16.2.3, Eq 16.8, **p.294**. Decay bounds the
  total accumulated mass: the formal basis for replacing a hard
  endorsement cap with decay (ticket 06's mass-side option).
- Base rates — §16.3, **pp.294-296**: individual (Eq 16.9),
  total-history (16.10), sliding-window (16.11), high-longevity
  (16.12), community (Def 16.1, Eq 16.14). Raw material for the
  per-tag-base-rates fog item; nothing here is scheduled.
- Larger W = slower response to new evidence — p.297.

## 2. Parameters (adopted by build tickets)

| constant | value | justification |
|---|---|---|
| `W` (prior weight) | **2** | Forced: vacuous ↔ uniform Beta(1,1) at a=0.5 (pp.27-28); "value of choice" (p.297). One unknown entity starts at P=0.5, u=1. |
| `E` (manual-override pseudo-evidence) | **4** | Policy choice, not in the book: one explicit slider-set is worth four unit ratings = two full W's; a one-off override dominates a thin rating history but drowns in a thick one by construction (⊕ = addition). Ticket 02 owns. |
| half-life `t½` | **180 days** | Policy choice on the book's mechanism: per-day longevity λ_d = 2^(−1/180) ≈ 0.996155; read-time decay factor λ_d^(Δt days) = 2^(−Δt/180) (Eq 16.6 with continuous n). Convergence bound Eq 16.8: sustained inflow of m units/day caps mass at m/ln2 · t½ ≈ 260m. Ticket 08 owns. |
| evidence per rating | **1 unit per axis** | A compass rating (quality q∈[0,1], agreement g∈[0,1]) contributes r += q, w += 1−q on the quality axis and r += g, w += 1−g on the agreement axis. Exactly reproduces today's lean when evidence is alone; prior (W=2) shrinks it toward 0.5 — the intended semantic shift, owned by ticket 02's fixture retune. |
| implicit endorsement mass | **1 unit** (same as explicit) | One repost/reaction = 1 unit on the quality axis with today's leans (q=0.75, g=0.5 preserved: r += 0.75, w += 0.25). Implicit vs explicit differ in *lean*, not *mass* — the simplest reading of `ingestEndorsement`'s current semantics (endorsements.go:49-51). |
| `n_min` (co-rating floor) | **5** | Pairs with < 5 shared rated posts are treated as independent (no dependence discount, α = today's behavior). Mirrors Community Notes' own minimum: "All Community Notes start with Needs More Ratings status until they receive at least 5 total ratings" (ranking-notes.md, Note Status). Below 5, a sign-conflict rate is noise: with 4 co-ratings a single disagreement is 0.25. |
| `dis(X, Y)` form | **sign-conflict rate with Laplace smoothing**: dis = (c + 1)/(n + 2) over the n ≥ n_min posts both rated, where c counts co-rated posts whose agreement-axis signs differ | Candidate shapes were sign-conflict rate vs mean distance vs blend; sign-conflict picked because it is symmetric, bounded, magnitude-robust (immune to rater leniency differences — X's rater-intercept problem, removed by their MF; we remove it by thresholding), and directly readable as "fraction of co-rated posts where they land on opposite sides". Sign of post p for rater R: sgn(P_agreement(R, p) − 0.5), computed from R's stored compass agreement on p; ties at exactly 0.5 count as half a conflict. α-dependence factor for fusion = 1 − dis (independent ⇒ discount nothing; always-opposed treated as a single source). Computable from post_rating rows alone (self-join on post). |

The (self, ·) prohibition stands: dis() rows involving the viewer
never enter evidence weights (map.md decision 11).

## 3. Community Notes extraction (the production bridge)

Sources: `documentation/under-the-hood/ranking-notes.md`,
`documentation/contributing/diversity-of-perspectives.md`,
`scoring/src/scoring/mf_core_scorer.py`, `constants.py`.

### Mechanism (not folklore)

1. Ratings: "Is this note helpful?" yes/somewhat/no → 1.0/0.5/0.0.
2. Scoring: **1-dimensional matrix factorization** over the sparse
   note×rater matrix: r̂_un = μ + i_u + i_n + f_u·f_n, fit by
   regularized least squares with **intercepts regularized 5× harder
   than factors** (λ_i = 0.15, λ_f = 0.03). Consequence: variation
   is explained by viewpoint (factors) first; a note earns a high
   intercept only if raters with diverse factors all rate it
   helpful. The note's global score is its intercept i_n — a single
   global number, deliberately not recommender-style personalization.
3. Thresholds: Helpful at i_n ≥ 0.40 (top <10% of notes); Not
   Helpful below −0.05 − 0.8·|f_n|; Helpful additionally requires
   |f_n| < 0.50 (drop notes with only one-sided appeal).
4. Two-round structure: a first MF round computes rater helpfulness
   scores; low-helpfulness raters are filtered before the final
   round (contributor-scores.md).
5. Safeguards layered on the MF core — the engineering that makes
   "bridge" survive contact with adversaries:
   - **Post Selection Similarity**: raters with anomalous engagement
     correlation are *coalesced — treated as a single contributor*.
     The closest production analogue of hyfae's dis() dependence
     discount.
   - **Rater Independence** and **Rater Engagement** baseline
     intercepts: the model re-run on filtered rater subsets (dense
     co-engagement subgraphs removed; top-0.1%-volume raters
     removed) must still clear 0.37.
   - **Net Helpful Minimums**: ≥10 net-helpful from each factor
     sign, or ≥4 with ratio ≥ 0.05 (mf_core_scorer defaults:
     `minMinorityNetHelpfulRatings=4`, `minMinorityNetHelpfulRatio=0.05`,
     `firmRejectThreshold=0.3`, `captureThreshold=0.5`).
   - **Pseudo-rater sensitivity**: extreme synthetic raters are
     added to bound intercept confidence; upper bound < −0.04 ⇒ Not
     Helpful. The doc itself calls this "similar in spirit to
     pseudocounts in Bayesian modeling" — X reinvented a cheap u.
   - **Tag-outlier filtering**: tag weight
     a_un = 1/(1 + (‖f_u − f_n‖/f̃)⁵) — *closer* raters' criticism
     weighs **more** (within-camp criticism is the honest kind);
     tag weight > 2.5 at the 95th percentile raises the Helpful bar
     to 0.5.
   - CRH inertia 0.01; ≥3 ratings from each factor sign before Not
     Helpful; status frozen after two weeks; multi-model
     reconciliation (Core/Expansion/Group/Topic).
6. Perspective defined purely behaviorally: "contributors who tend
   to rate the same notes similarly are likely to have more similar
   perspectives ... if people who typically disagree in their
   ratings agree that a given note is helpful, it's probably a good
   indicator" (diversity-of-perspectives.md). No demographics, no
   follow graph — exactly the (rater, rater) leg of dis().
7. Newest direction (Nov 2025 pilot): GaussianModel — geometric mean
   of helpfulness rates across ~50 points of the factor spectrum
   with kernel smoothing and a prior min(.4, max(f_n·f_point, .05)).
   Consensus measured as *geometric* mean across the spectrum: one
   hostile camp vetoes.
8. History worth citing: Jan 2021 raw helpful ratio → Jun 2021
   rater-helpfulness weighting → Feb 2022 matrix factorization. X
   took a year to learn that volume-of-agreement is exploitable.

### Thesis-ready comparison paragraph (ticket 12 cites this)

Subjective logic and X's Community Notes give two independent answers
to the same problem — correlated testimony. SL treats dependence as
an operator-choice question: independent opinions fuse cumulatively
(evidence adds, Thm 12.2), dependent opinions fuse by averaging
(idempotent, Def 12.7), and a hybrid interpolates when dependence is
partial (§12.4, p.231). Community Notes instead *learns* the
dependence structure: one-dimensional matrix factorization over the
note×rater matrix, with intercepts regularized five times harder
than factors so that a note's score (its intercept) can be high only
when raters from across the learned viewpoint spectrum rate it
helpful. The approaches are priced for different substrates. MF
needs anonymous millions — dense enough rating overlap to make the
latent viewpoint axis identifiable — and pays for it with an hourly
global retrain and a battery of safeguard re-runs (independence,
engagement, pseudo-raters) whose only job is to patch the estimate's
fragility. A first-person friend graph already knows the substrate:
who rates what overlaps by construction, so a pairwise
mutual-disagreement rate over co-rated posts — computable with one
self-join — stands where X needs the factorization. The attack
surfaces differ symmetrically: X's is global anonymity, where
performing disagreement earns bridge weight (performed dissent is
cheap); hyfae's is the friendship graph, where performing *is* the
protocol and a rater's disagreement record is their own testimony,
discounted by the viewer's trust in them before it is believed.

## 4. Audit-claim verification (verdicts)

1. **"rating-average ≈ consensus-flavored"** — *reworded*. The
   book's averaging fusion (Def 12.7) is the *dependence-assuming*
   operator; Jøsang calls it "a generalisation of the dependent
   consensus operator" (p.231). Hyfae's `averageTrust` is therefore
   "dependent-consensus-flavored": correct only when raters see the
   same evidence — precisely what friend streams violate. The
   effort's discount+⊕ rewrite (ticket 03) moves independent trusted
   testimony to cumulative fusion, where it belongs per Thm 12.2.
2. **"discounting shrinks belief toward u"** — *confirmed*.
   Def 14.6 (p.256): b′ = P_T·b and u′ absorbs the removed belief;
   source distrust yields uncertainty, not disbelief (p.251).
3. **"evidence-space fusion = addition"** — *confirmed verbatim*.
   Theorem 12.2 (p.227), Eq 12.16-12.17: r^{A◇B}(x) = r^A(x)+r^B(x).
4. **"the cap falls out of u"** — *refuted* earlier this effort;
   replaced here: P's asymptote is the evidence *lean*, not mass;
   but decay bounds *mass* (Eq 16.8: R_∞ = e/(1−λ), p.294), so a
   continuous-forgetting engine recovers a soft cap for free.
   Ticket 06's option (mass-side + decay) now has a book citation.
5. **α-language correction** — the book has **no** α-parameterized
   partial-dependence operator; dependence is handled by operator
   choice (ABF vs CBF) plus an acknowledged hybrid possibility
   (p.231, ref 54). The 1−dis weight hyfae will use is exactly that
   hybrid, implemented as evidence scaling. Tickets 09-10 must not
   describe it as "SL's α-operator"; the honest framing is "a
   hybrid of Jøsang's cumulative and averaging fusion, driven by a
   measured mutual-disagreement rate".
