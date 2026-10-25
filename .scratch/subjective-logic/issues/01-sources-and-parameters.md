# 01 - Sources and parameters (research)

Type: research
Status: open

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
