# 03 - Discounting rewrite: Term 2 discounts toward uncertainty, then fuses

Type: task
Status: resolved
Blocked by: 02

## The change

`computeTag` today: `S[a] = W1·t[a] + W2·W3·(Σ t[n]·M[n][a] / Σ t[n])`
(`wot.go:12`) — referred opinions are a **trust-weighted average**,
so a trusted dissenter gets averaged away by three lukewarm
opinions: consensus smoothing dressed as propagation. SL's move
(map.md decision 1, audit improvement #2): each peer's opinion is
**discounted by the reader's trust in that peer** — belief and
disbelief mass shrink toward u as trust drops, a stranger's report
contributes mostly u — and the discounted opinions **fuse** in
evidence space. With 02's representation, fusion is count-addition
(ticket-01 verified), and the own-vs-referred blend stops being a
constant: own evidence carries its own counts, so `W1` vs `W2·W3`
falls out of the fusion instead of being tuned.

Consequence the thesis leans on: a trusted dissenter's disbelief
survives as d-mass — minority signal from sources you have reason to
weight is preserved, which is the debate-rot argument in one line of
math.

## Work items

- Term 2 becomes: per reporting peer n — take n's reported opinion
  (r, w) for the target (wire widened in 02), discount by self's
  trust opinion of n, convert discounted opinion to evidence mass,
  add. Term 1's own evidence adds as counts alongside. Boundedness
  that W2·W3 bought by clamp is bought structurally (fusion of
  bounded opinions is bounded) — document where the old
  `[0, W2·W3]` invariant went.
- Config: W1/W2/W3 retire or are re-expressed (the book's discounting
  has no free blend weight; if a residual damping knob survives, it
  needs a reason that isn't "it was there").
- ADR 0009 unchanged and unrelated: agreement never propagates, only
  advisory quality trust — this ticket moves quality opinions, so
  the propagation-discipline sentence in the ADR still describes the
  code.
- The two-hop-never-iterated discipline and the follow-edge scoping
  (ADR 0028) are untouched — discounting changes *how* a peer's word
  counts, not *whose* word is in the room.

## Acceptance

- Unit: one highly-trusted peer with strong d-mass vs three
  lukewarm/near-stranger peers — result keeps visible d-mass
  (fails on the old averaging formula; pin that as a regression
  test's comment).
- Unit: all-peers-unknown → result ≈ own evidence alone + u, never a
  fake certainty.
- Existing propagation tests: boundedness, no-iteration, follow-edge
  scope all still green.
- hyfsim overnight sanity (no crash, verdicts sane) — full before/after
  measurement is ticket 11, not here.

## Answer

Implemented exactly as the change describes; every unit acceptance
sentence has a pinned golden-number test.

- **computeTag is trust-discounted cumulative fusion**: `E[a] = t[a] +
  Σₙ discount(t[n], M[n][a])`. `discount` is Def 14.6 (p.256) applied
  in opinion space — b′ = bT·b, d′ = bT·d, u′ = dT+uT+bT·u — converted
  back to counts r′ = W·b′/u′, w′ = W·d′/u′ (inverse of Eq 3.11 under
  the shared W = 2) so fusion is Thm 12.2 count addition. Own evidence
  counts at face value alongside. A peer the owner has no trust
  evidence about contributes exactly nothing (whose word is in the
  room is unchanged).
- **W1/W2/W3 retired, not re-expressed**: the blend weights were the
  weighted-average formula's scalar patch; with fusion the own-vs-
  referred split falls out of the masses. Boundedness is now
  structural instead of a clamp: discounting never inflates a count
  (u′ ≥ bT·u ⇒ r′ ≤ r, pinned by property test) and any fused
  opinion's P ∈ [0,1]. Config shrinks to {Threshold, IngestThreshold}.
- **The averaging→fusion behavioural change, pinned**: 50 concordant
  witnesses now score HIGHER than one (mass adds — the point of
  cumulative fusion), not equal to one as the old normalized average
  forced; the old test's premise is inverted into
  TestTransitive_ConcordantWitnessesAddCertaintyNeverDilute with the
  ADR 0009 sentence quoted in the answer. The trusted-dissenter
  acceptance case pins P = 585/1282 ≈ 0.456 (below base rate —
  visible d-mass) where the old average gave 0.15; the
  all-peers-unknown case pins own evidence + real u, never fabricated
  certainty.
- ScoredOpinion.U is the real fused uncertainty everywhere (the
  ticket-02 interim's u = 1 placeholder for peer-only positions is
  gone).
- Existing propagation tests green (pruning, ingest gates, retraction
  replaces-not-merges, tag isolation, no-iteration by construction:
  M rows are senders' self vectors, never fused reads).
- Full suite green (66 packages). hyfsim package tests (mock-LLM
  engine integration) green; the overnight LLM smoke is queued to the
  user — it burns CERIT API budget/hours, so it's a manual launch.
  Full before/after measurement stays ticket 11.
