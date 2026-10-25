# 01 - Sources and parameters (research)

Type: research
Status: resolved

## Question

What exactly does the formalism say, with page references, and which
constant values do the build tickets inherit instead of inventing?

## Sources (all local)

- Book: `~/Skola/Vysoka/muni/diplomka/books/Subjective Logic_ A
  Formalism for Reasoning Under Uncertainty.pdf` (Jøsang 2016).
- X Community Notes repo: `~/Skola/Vysoka/muni/diplomka/books/
  communitynotes/` — production scorer `scoring/src/scoring/`
  (`mf_core_scorer.py`, `mf_*` family, `helpfulness_scores.py`,
  `constants.py`), docs `documentation/under-the-hood/
  {ranking-notes,contributor-scores}.md`, `documentation/
  contributing/diversity-of-perspectives.md`, paper
  `birdwatch_paper_2022_10_27.pdf`.

## Deliverables (an `## Answer` in this file + a `sources.md` beside
the map when it gets long)

1. **Page-referenced definitions** for the four operators and two
   mappings the effort uses: opinion ⟨b,d,u⟩ with b+d+u=1;
   evidence→opinion mapping r, w, W → b, d, u; projected probability
   P = b + a·u; discounting ⊗; cumulative fusion ⊕ (and its
   evidence-space form — confirm it is count-addition); consensus
   fusion for dependent evidence and what α means; forgetting /
   evidence decay. These are the thesis citations; nothing
   downstream quotes secondhand paraphrase.
2. **Parameters, each with justification from the book:**
   - `W` — prior weight (provisional 2, i.e. "two ratings of neutral
     prior"); fixes how fast u collapses with evidence.
   - `E` — manual-override pseudo-evidence strength (provisional 4:
     "one slider-set trust is worth four ratings").
   - `λ` — forgetting decay, stated as a half-life (provisional
     ~180 days: an idle relationship's evidence halves in half a
     year).
   - The **implicit-endorsement evidence weight** — one repost/reaction
     is worth how much r/w mass (provisional: one unit at the lean's
     quality, `implicitQuality`/`implicitAgreement` semantics
     preserved; decide whether implicit vs explicit differ in mass).
3. **The `dis(X, Y)` statistic form**: candidate shapes —
   sign-conflict rate over co-rated posts, vs mean |aᵢ − aⱼ| of the
   agreement axis, vs a blend; plus the co-rating floor `n_min` below
   which a pair is treated as independent (α = 0 = today's
   behavior). Pick one, say why, and check it is computable from
   `post_rating` rows alone (it is — co-ratings by join).
4. **The Community Notes extraction**: how the production bridge
   actually works (the `mf_core_scorer` mechanism, not folklore), and
   the thesis-ready comparison paragraph: two independent answers to
   correlated testimony — SL's α-dependent consensus vs X's learned
   disagreement embeddings; hyfae's first-person friend graph lets a
   mutual-disagreement heuristic stand where X needs matrix
   factorization over anonymous millions; and the first-person
   bridge-attack note (X's gaming surface is global anonymity —
   performing disagreement to earn bridge weight; hyfae's is the
   friendship graph, where performing *is* the protocol).
5. **Audit-claim verification** against the book: the
   "rating-average ≈ consensus-flavored" claim, the "discounting
   shrinks belief toward u" shape, the
   evidence-space-fusion-equals-addition claim. Anything the audit
   (first drafted by another model) got wrong gets corrected here,
   in this file, before build tickets cite it.

## Acceptance

Tickets 02, 03, 08, 09 each cite this file for every constant and
every formula they implement; no build ticket carries an
unsourced magic number.

## Comments

- Decision context lives in `map.md` decisions 1-4 (W, E, λ feed
  them) and decision 10-11 (the dis() form).

## Answer

Resolved 2026-10-25. Full reference with page citations lives in
`../sources.md`; the load-bearing results:

1. **Definitions sourced**: opinion/mapping (Defs 3.1-3.3,
   pp.24-28, W=2 forced at pp.27-28), ⊕ = evidence addition
   (Thm 12.2, p.227 — verbatim confirmed), ABF is the
   dependence-assuming operator and "a generalisation of the
   dependent consensus operator" with an acknowledged hybrid
   possibility (p.231 — this licenses the dis()-weighted blend),
   ⊗ discounting as P_T-scaling toward u (Def 14.6, p.256),
   multi-edge product reliability supporting the 2-hop bound
   (Eq 14.13, p.259; Table 14.2, p.261), trust fusion (Eq 14.17,
   p.263), ageing as λ-decay with skip form (Eq 16.5-16.6, p.293)
   and convergence bound R_∞ = e/(1−λ) (Eq 16.8, p.294 — the book
   citation for ticket 06's mass-side option).
2. **Parameters**: W=2 (book-forced), E=4 (policy, two W's),
   half-life 180 days (per-day λ = 2^(−1/180) ≈ 0.996), 1 evidence
   unit per axis per rating, implicit endorsements same mass
   different lean, n_min = 5 (mirrors CN's five-rating minimum).
3. **dis(X,Y) = sign-conflict rate with Laplace smoothing**
   (c+1)/(n+2) over agreement-axis signs of co-rated posts;
   symmetric, bounded, leniency-robust; dependence factor 1−dis.
4. **CN extraction done**: the bridge is 1-D matrix factorization
   r̂ = μ+i_u+i_n+f_u·f_n with intercepts regularized 5× harder
   than factors; note score = intercept; Post Selection Similarity
   coalescing is the production analogue of our dependence
   discount; the thesis-ready comparison paragraph is written in
   sources.md §3.
5. **Audit corrections recorded** (sources.md §4): the
   "consensus-flavored" claim reworded (ABF = *dependent*
   consensus); α-operator language purged — the book has no
   partial-dependence parameter, our 1−dis hybrid must be cited as
   "hybrid of cumulative and averaging fusion" (p.231, ref 54).
