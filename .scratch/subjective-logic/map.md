# Map: subjective logic

## Notes

Origin: an audit of hyfae's trust design against Jøsang's *Subjective
Logic* (2016), run 2026-10-25 (first pass by another model, every
claim re-verified against the code afterwards). Verdict: the design
is *structurally* SL-aligned — bounded damped propagation, referral
weighting, contextual per-tag trust, prior shrinkage, "absent is not
zero" — while the opinion calculus itself (⟨b, d, u⟩, discounting,
fusion, forgetting) is absent: every trust value is a scalar point
estimate with hand-tuned constants. The six improvements the audit
ranked are this effort's tickets; the owner chose to build them
(scope "c": keystone + operator rewrites) before the mid-December
submission, on the position that a good social network matters more
than a minimal claim.

Sources (all local, no network needed):

- `~/Skola/Vysoka/muni/diplomka/books/Subjective Logic_ A Formalism
  for Reasoning Under Uncertainty.pdf` — the book. Ticket 01 mines
  page-referenced definitions.
- `~/Skola/Vysoka/muni/diplomka/books/communitynotes/` — X's actual
  open-source Community Notes repo (production scorer in
  `scoring/src/scoring/` — `mf_core_scorer` + `mf_*` family — docs in
  `documentation/`, 2022 paper PDF at the root). The bridge/α
  comparison is done against these files, not against recall.

One correction the verification pass made to the audit: **event-level
double-counting is already handled.** `ingestEndorsement`
(`backend/pkg/v3/modules/rating/endorsements.go:120-184`) keys derived
ratings by (post, rater) with an event-id collision rule, and reposts
resolve to the original post's id — the post-hash dedups what the
hash can dedup. What survives is *opinion-level dependence*: distinct
raters whose opinions are not independent (echo rings, friends in one
bubble), which no key can dedup. That reframing is the honest shape
of the limitation ticket text (12) and the reason the dependence
correction (09) targets *trusted-correlated* sources, since
trust-weighting already damps untrusted-correlated ones.

Code anchors as verified this session: `wot.go:12` (the `S[a] =
W1·t[a] + W2·W3·avg` formula), `computeTag` (`wot.go:222`), `Blend`
(`wot.go:454`), `averageTrust` (`rating.go:680` — mean over the
post's tags, used only to *order*), `handleFriendAgreements`
(`rating.go:598` — individually-attributed stated stances, never
blended, ADR 0009), moderation vote machinery (`moderation.go:136-168`:
`voteTrustStep` 0.2, `foreignVoteScale`), implicit endorsement consts
(`endorsements.go:49-51`: `implicitTrustCap` 0.5), check votes
(kind 8823, `.scratch/fact-checks/issues/06`, ADR 0034), thesis
sections `sec:trust-calculation` / `sec:multi-dimensional-system` in
`diplomka/Fithesis4-diplomka/fi-pdflatex.tex`.

## Correction: neutral quality means abstention (2026-11-09)

The earlier interpretation `r += quality`, `w += 1-quality` made a neutral `0.5` carry a complete unit of balanced certainty and reduce uncertainty. The user reproduced and rejected this result. Direction is now converted separately from certainty:

- `q > 0.5`: `r = (2q − 1)·mass`, `w = 0`;
- `q < 0.5`: `r = 0`, `w = (1 − 2q)·mass`;
- `q = 0.5`: `r = w = 0` and uncertainty is unchanged.

Each rated row carries that conversion, so opposed strong judgments do not erase each other through a pooled mean. Binary moderation votes and other explicitly provided Dirichlet masses keep their supplied meaning. Endorser-prediction matching retains its separate Bernoulli-trial mass and is not interpreted as a quality-direction judgment. `OverrideMass` scales confidence; it no longer implies two-sided evidence for intermediate judgments. The unused `FromQualitySummary` path and its old aggregate-only assertions are removed, rather than maintained as a second convention.

Focused verification: `GOFLAGS=-tags=sqlite_fts5 go test ./pkg/v3/wot ./pkg/v3/modules/rating -count=1` passed. This correction changes confidence and propagation weights but not base rate, decay, subjective-logic discounting, or the prohibition on fusing first-person agreement. Downstream seeds are updated to require directional shares only; neutral hints are not treated as reputation.

## Decisions (user, grilling 2026-10-25)

1. **Scope (c): build it.** Uncertainty dimension, discounting
   rewrite, fusion replacements — implemented, not just documented.
   "Having a good social network is very important."
2. **Representation: evidence counts (r, w) stored, opinion derived.**
   r = Σqᵢ, w = Σ(1−qᵢ) per (viewer, target, axis); b, d, u derived
   at compute time with prior weight W from ticket 01; P = b + a·u is
   the display/gating value. This is Jøsang's own dual (evidence)
   space, not a compromise of it. Rejected: storing the triple
   (invariant maintenance, W baked into rows, decay awkward), deriving
   on-the-fly per read (perf).
3. **Manual override = pseudo-evidence.** `SetTrustRequest` trust t
   writes r = t·E, w = (1−t)·E with fixed strength E (ticket 01 picks
   it; provisional 4 = "worth four ratings"). One storage path, no
   consumer special cases; a hard-override column is the named
   fallback if user testing says people mind dilution.
4. **Single base rate a = 0.5 everywhere.** Unknown means unknown —
   the "absent means absent, never a lying zero" principle with a
   value. Per-tag base rates rejected for this effort (population
   prior inside a first-person view) and fogged.
5. **Wire format widened, no backward compatibility.** App unreleased;
   `SelfVector` entries (one float per axis/target) become (r, w);
   `IngestBulk` follows. Legacy means carry no counts and are not
   translated — nodes recompute from local `post_rating` history.
   Backfill doubles as the derivability proof (thesis claim).
6. **Flag/wiki/endorsement constants become structure; re-tune by
   intent.** Old constants were hand-picked, never user-validated, so
   they are not sacred — but every fixture verdict flip needs a
   one-line justification, intents (scenario's *should*) must pass,
   and no expectation edits go silent.
7. **Cross-tag trust composition: mean of P over the post's tags.**
   SL models no context, so this is a free modeling choice; mean
   preserves the friend-list ordering users have seen. Min-of-P is
   the named pessimistic alternative.
8. **Friends-split: badge in post view/compass only; the
   individually-attributed list stays untouched.** ADR 0009 holds:
   the badge aggregates the *reader's own perception of conflict*
   among real stated stances, never predicts anyone. Feed-row variant
   is a deferrable follow-up (fog).
9. **Forgetting: continuous decay of r, w** (λ from ticket 01),
   applied at read time; windowed decay rejected (cliff), fogged.
   Fixes the fame6 finding (claims persist across windows).
10. **Dependence: pragmatic first-person correction (scope c′), not
    the formal operator.** α := 1 − mutual-disagreement-rate between
    two raters, from co-rated history, when co-ratings ≥ a floor
    ticket 01 picks; below the floor, independence (today's behavior
    — the correction only bites where data exists). Dependent
    evidence contributes its mass once (down-weighted second
    voice). The formal dependent-opinion consensus operator with
    estimated α-matrices stays thesis-only future work.
11. **The legs table, and the prohibition.** One shared statistic
    `dis(X, Y)` — mutual disagreement over co-rated posts — symmetric;
    consumers differ only by which legs they plug: (rater, rater) →
    dependence down-weighting in every fusion and the prominent-check
    cross-camp requirement; (author, rater) → author feedback state;
    (self, rater) → display flavor ("your usual dissenter approves").
    **`(self, ·)` never enters evidence weights** — agreement with the
    viewer is an echo amplifier, disagreement a contrarian amplifier;
    trust weights testimony, `dis` only counts independent voices.
12. **Community Notes: tally-side bridge + author feedback (a+c);
    dissent exposure (b) fogged** — it fights the trust-ranked feed
    and can't be user-tested before December. X's production
    mechanism (matrix factorization over millions of anonymous
    raters) is compared in the thesis as a second, independent answer
    to the α problem; hyfae's friend graph lets the simple heuristic
    stand where X needs learned embeddings.
13. **hyfsim is the validation venue** — personas on the real WoT with
    the SL operators, astroturf + trusted-dissenter scenarios,
    before/after figure; testing-first framing, thesis artifact as
    dividend.
14. **Ticket home:** this directory, wayfinder map format; display
    surfaces for confidence/u stay owned by
    `.scratch/transparency-and-confidence` (cross-linked, not
    re-litigated).

## Tickets

- [01-sources-and-parameters](issues/01-sources-and-parameters.md) —
  research: page-referenced operators + W, E, λ, dis() form; the
  verified Community Notes comparison. **Resolved 2026-10-25** —
  results in [sources.md](sources.md) (all page citations, the
  adopted parameter table, the CN comparison paragraph, audit-claim
  verdicts incl. the α-language correction).
- [02-evidence-representation](issues/02-evidence-representation.md) —
  store (r, w), derive the opinion; wire widened; override as
  pseudo-evidence; backfill = derivability proof. **Resolved
  2026-10-25** — `wot.Evidence{R, W}` everywhere (mass-based pruning,
  zero mass = absence, lean-accrual — never against the fused P,
  interim Term 1 = W1·P with real u, Term 3 carries U = 1 until 03);
  legacy scalar columns dropped, no consumer reads a stored scalar;
  `cmd/wotbackfill` replays the dev corpus (18 ratings → 926 axes,
  0 mismatches, known histories hand-verified).
- [03-discounting-rewrite](issues/03-discounting-rewrite.md) — Term 2
  discounts toward uncertainty and fuses; the W-constants fall out.
  **Resolved 2026-10-25** — computeTag is Def-14.6 discounting converted
  to counts, fused by Thm-12.2 addition; W1/W2/W3 retired, boundedness
  structural (r′ ≤ r, P ∈ [0,1]); concordant witnesses ADD certainty,
  the trusted dissenter keeps visible d-mass (P = 585/1282 pinned);
  overnight LLM sanity queued to the user.
- [04-adr-trust-as-evidence](issues/04-adr-trust-as-evidence.md) —
  ADR 0039, written before 02 lands. **Resolved 2026-10-25** —
  `docs/adr/0039-trust-as-evidence-opinion-as-view.md`.
- [05-flag-fusion-and-tier-retune](issues/05-flag-fusion-and-tier-retune.md) —
  flags as fused evidence; five constants → P vs two thresholds;
  Dirichlet accrual. **Resolved 2026-10-25** — the label tally is
  Def-14.6-discounted unit testimony count-fused per (post, value),
  tiers = P vs apply 0.6 / prompt 0.55 (0.9-override lone flag applies
  at exactly 0.6; pseudo-evidence 0.3 keeps the FoF prompt anchors);
  vote accrual is real (r, w) addition (agree+disagree = honestly
  contested, marginal gain sublinear, old lean steps + clamps +
  foreignVoteScale gates retired in moderation AND community);
  `ApplyTaggedEvidence` carries counts through rating's live share.

- [06-endorsement-cap-retirement](issues/06-endorsement-cap-retirement.md) —
  retire `implicitTrustCap`; the "falls out of u" claim is refuted
  (sources.md §4.4) — decay bounds mass instead (Eq 16.8).
  **Resolved 2026-10-26** — lean-side pick with mass asymmetry:
  slope-0.2 reward remap (lean ceiling 0.6), per-source mass 0.25
  derived / 1.0 compass, A⊕B fused cell write fixing the pre-existing
  last-writer-wins clobber (recompute ⊕ FromQualitySummary, one SET);
  cap deleted; compass co-raters now full-mass alignment material
  (ListRatersOfPost filter dropped) under the isGraphMember gate +
  pair-completion guard; pinned: ring {r:0,w:2} → 0.25 with belief
  exactly 0, mirror 0.58 asymptoting at 0.6, one compass rating
  outweighs a whole repost season (+0.0446 vs +0.0429).
- [07-wiki-synthesis-fusion](issues/07-wiki-synthesis-fusion.md) —
  discounted endorsements, rank by P, near-tie surfaces both.
  **Resolved 2026-10-26** — trust-discounted unit testimony fused per
  revision (Def 14.6 ⊕ Thm 12.2), rank by P, bases
  trusted-endorsement/contested/newest with ContestedWith on the
  wire; floor existential + raw net counts retired (strangers weigh
  zero at any N; self word full); contested = belief-vs-belief split
  within combined u OR two-horned conflict spanning the base rate —
  never thinness; newest fallback skips net-debunked in mass space;
  frontend chip follow-on = fact-checks issue 10.
- [08-forgetting-operator](issues/08-forgetting-operator.md) —
  continuous decay of r, w (lazy decay ≡ per-row decay, cited to
  Eq 16.5-16.6). **Resolved 2026-10-26** — stamp-carrying cells
  (wot_self.materialized_at), day-granular λ_d = 2^(−1/180) (the
  book's discrete form; keeps every pin exact against wall clock);
  engine caches peer parts only, self folds decayed at every read,
  below-threshold cells read absent; write discipline = decay-then-
  add through one seam (decayed GetSelfEvidence → Add → applyTrust
  stamps Now); peer matrix undecayed (re-broadcast ships decayed);
  lazy≡per-row proven to 1e-12; clock seams = wot SetNow + rating.Now
  (moderation/wiki/rendezvous seams on ticket 11's list); acceptance
  corrected: 1 HL → u = 0.8 exactly, but the unit-mass cell crosses
  absence at 180·log2(10) ≈ 598 days (pinned 597/598), not at two
  half-lives; sustained accrual caps at 1/(1−2^(−1/180)) ≈ 260.2·m
  (book's t½/ln2 continuous approx sits 1/2 below, Euler–Maclaurin);
  wotbackfill replays per-row (equiv ⇒ identical to live), mechanism-
  B-only caveat landed; hyfsim acceptance deferred to ticket 11.
- [09-friends-split-and-dis-stat](issues/09-friends-split-and-dis-stat.md) —
  the `dis` table; dependence-discounted friend fusion; the split
  badge; the legs table + prohibition. **Resolved 2026-10-26** —
  `co_ratings` stores facts (refreshed on every rating ingest;
  rebuild ≡ incremental, so wotbackfill repairs); `dis = (c+1)/(n+2)`
  and `w = 1 − |2·dis − 1|` above the n = 5 floor are derived per
  read, never stored. The fusion is the p.231 hybrid: count addition
  over trust- × dependence-discounted voices — clone pair pinned
  91/311 vs one voice 7/27 vs two 7/17. **Split is a balance ratio
  (weaker/stronger horn ≥ 0.5), not an absolute floor** — an absolute
  horn floor is unreachable at realistic trust (balanced P=0.7 pair:
  b = d = 7/34). Badge in the thread view, NOT the compass
  (anchoring); (self,·) flavor line only, never weight. 05/07
  consumers not retrofitted — 10 wires in next.
- [10-check-votes-across-the-divide](issues/10-check-votes-across-the-divide.md) —
  bridge-weighted check tallies; cross-camp prominent tier; author
  feedback state. **Resolved 2026-10-26** — the tally fuses each
  side's ballots with 09's dependence discount (a clone chorus sums
  to ~one voice, pinned 0.5 vs 1.5); prominent is gated on a
  cross-camp supporter pair (one camp's word tops out at plain;
  own-check unchanged); the author's `dissentersApproving` flavor
  speaks the (author, rater) leg, display-only, and the (self, ·)
  prohibition is pinned experimentally. Three pre-ticket tier
  assertions flipped with reasons, per decision 6. Formulas mirrored
  (not shared) from rating/disagreement.go into community/bridge.go,
  pinned to drift loudly. Sim harness runs land under ticket 11.
- [11-hyfsim-validation](issues/11-hyfsim-validation.md) — personas on
  the SL engine; before/after figure. **Resolved 2026-10-26** — fully
  scripted scenarios (`@by:`/`@pk:` resolvers in `forcing.go`, world
  post registry, `RawJSON` nil-guard bugfix) drive both engines via
  the same run.yaml, the old binary built from jj `fc06866f` in
  workspace `~/hyfsim-sl-old`. Astroturf ring: 0.250 → 0.793 with the
  chorus fusing to (0.398, 0, 0.602) consensus; trusted dissenter:
  0.103 → 0.416, BELOW base rate, d-mass 0.270 visible. Determinism
  verified (bitwise rerun), degradation clause NOT invoked. Dissenter
  semantics pinned: dissent-at-the-author is quality-0.1, agreement
  −1 alone is "wrong claim, fine source". Scripted-mode physics
  documented in the run.yaml headers (sweep pacing, accepted
  friendships vs follows, 2s trust-share debounce before probes).
  Figure + script + provenance in `validation/`; two factcheck
  fixtures re-pinned under ticket 10's gate; the LLM overnight rerun
  stays deferred to the user's post-stack lane. Sim harness branded
  runs landed: `backend/runs/sl-{astroturf,dissenter}/run.yaml`.
- [12-thesis-text-pass](issues/12-thesis-text-pass.md) — positioning,
  dependence limitation, future work, figure in. **Resolved
  2026-10-26** — thesis-repo change `zwylznut` ("thesis pass:
  evidence-model arithmetic landed + adversarial validation results"):
  propagation equation rewritten to ticket 03's landed formula with
  ticket-01 page refs on every named operator; dependence paragraph
  carries the agreed attenuated-not-eliminated text; eval-adversarial +
  threats + conclusion limitations updated from pending to measured
  (ticket 11's numbers + Figure 4.2, clause named and not invoked);
  future work gains the population re-run, windowed decay, and the
  Community Notes comparison (Wojcik2022BridgingAlgorithm);
  `evidence.md` row-block per landed ticket + (g) update. Builds clean
  (pdflatex+biber×passes); pgfplots restyle + wording review left to
  the owner. The effort is closed; the owner's two own-actions remain:
  `cmd/wotbackfill` on the live DB and the LLM pilot rerun.

## Fog (deliberately not built here)

- **Dissent exposure**: X's coverage step — feed deliberately surfaces
  checks your WoT disagrees with, to *generate* bridge data
  (`documentation/contributing/diversity-of-perspectives.md` describes
  the incentive). Real design debate with the trust-ranked feed;
  needs user testing this cycle can't run.
- **Per-tag base rates** (population prior vs first-person view —
  thesis paragraph, ticket 12).
- **Windowed decay** (rejected for the cliff; λ-continuous stands in).
- **The formal dependent-opinion fusion operator** with estimated
  α-matrices (multi-hop, sparse-data regime) — future work, cited
  against ticket 01's sources.
- **α beyond the heuristic** (embedding-style estimators à la X's
  matrix factorization).
- **Feed-row friends-split badge** (rides 09's computation).
