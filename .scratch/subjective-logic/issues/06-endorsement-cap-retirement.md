# 06 - Endorsement cap retirement (implicitTrustCap)

Type: task
Status: resolved
Blocked by: 02

## The finding this ticket must be honest about

The audit said the implicit-trust cap "falls out of u." It does
not, cleanly — check the math before writing code. Mechanism A's
derived trust comes from a fixed lean (`implicitQuality` 0.75 for
support, `endorsements.go:49-51`); with (r, w) accumulation the
*asymptote* of P is the lean's mean, not the evidence mass — mass
controls only how fast u collapses. Forty cheap reposts still glide
toward 0.75, just slowly; the cap's anti-gaming intent ("no one
becomes highly trusted on reposts alone", the `implicitTrustCap`
0.5 ceiling) is not automatically honored by u shrinking.

## The decision the ticket owns (surface, then pick)

1. **Lean-side**: lower the implicit evidence so the asymptote
   itself sits where the cap sat (implicit support reads closer to
   neutral; reposts become weak-but-real evidence whose *ceiling* is
   their own lean). Simplest carrier, but it also dulls genuine
   endorsement signal.
2. **Axis policy**: keep an explicit ceiling on the implicit-derived
   axis, now as an axis *semantic* ("this axis measures repost
   behavior and reposts-alone tops out here") rather than a clamp
   hiding missing arithmetic. Honest, explicit, and the doc comment
   says why it is a policy and not a patch.
3. **Mass-side**: tiny per-event mass + λ decay (ticket 08) means a
   campaign must sustain volume forever and an honest user's one
   real compass rating outweighs a season of reposts (explicit
   ratings carry full mass; implicit carry scraps). This one is
   attractive because it is mostly representation, not new rules —
   but verify the asymptote argument holds under decay before
   betting on it.

Pick with the astroturf scenario in hand (below), record the choice
in the doc comment, and if (1) or (3) wins delete the cap constant;
if (2) wins keep it with the policy comment. Any outcome is fine
except a cap whose justification is now false.

## In scope regardless of the pick

- Implicit ingest (`ingestEndorsement`) feeds r/w accumulation at
  the ticket-01 implicit mass; the (post, rater) upsert, Q7 collapse
  rule and self-repost noise rule are untouched (verified already
  correct — the map's Notes section records why the audit's
  double-count claim was wrong at event level).
- Mechanism A's `recomputeEndorserTrust` reads derived P instead of
  the clamped linear score.

## Acceptance

- Astroturf scenario pinned as a test: N fresh accounts mass-repost
  garbage → their derived trust stays low on every axis and moves
  the targets' composition nothing past the stranger discount;
  one honest rater's real rating outweighs the ring's volume.
- Heavy-honest-reposter scenario: a real user whose genuine
  endorsement behavior should earn modest standing does, and a
  single compass rating they give carries more than their whole
  repost history (the mass asymmetry, made a test).
- `implicitTrustCap` either gone or commented as axis policy —
  never left as an undocumented clamp.

## Answer

Option (1) won, with (3)'s mass asymmetry as its load-bearing half —
the refutation above is asymmetric: pure mass-side cannot bound the
ceiling (P's asymptote is the lean, not the mass), pure lean-side at
the old fixed 0.75 lean dulls genuine signal. The implemented
mechanism has three parts, all of them arithmetic rather than clamps:

- **Alignment lean remap, slope 0.2** (`implicitRewardSlope`):
  m̂ = matched prediction mass / total pair mass; lean = m̂ for
  m̂ ≤ 0.5 (punishment full-strength) and 0.5 + 0.2·(m̂ − 0.5) above
  (reward half damped 5:1, asymptote ceiling exactly 0.6). A perfect
  long-run endorser converges to 0.6 — *modest*, never "highly
  trusted" — and the ceiling is now the lean itself, the quantity
  the refutation showed mass cannot bound.
- **Per-source mass asymmetry** (`implicitPairMass` 0.25 vs
  `implicitCompassPairMass` 1.0): a stated compass judgement is a
  full prediction pair; a repost/reaction is scrap. EndorserAlignment
  rows already carry both sources (no filter in the join), so a
  compass co-rater is full-mass alignment material — one stated
  rating outweighs four clicks.
- **A/B cell fusion**: the trust cell is
  `alignmentEvidence(pairs) ⊕ FromQualitySummary(avg, n)` (count
  addition, Thm 12.2) written as ONE absolute SET. Implementation
  surfaced a pre-existing architectural bug the ticket's "in scope
  regardless" clause implied but didn't name: mechanism A's recompute
  and handleRate both absolutely SET the same cell from their own
  mechanism alone — last-writer-wins clobbering. The fused write is
  what lets "a single compass rating carries more than the whole
  repost history" survive the *next* endorsement event, i.e. what
  makes the heavy-reposter acceptance durable rather than
  order-dependent.
- `implicitTrustCap` **deleted**, not commented: its honest successor
  is the slope ceiling (0.6) on the lean and, when ticket 08 lands,
  the Eq-16.8 decay bound on mass — two structural bounds, no clamp.

Trigger hygiene the acceptance forced: `ListRatersOfPost` lost its
`source IN ('repost','reaction')` filter (a compass co-rater's stated
judgement IS alignment material now); the recompute fans out per-rater
gated on `isGraphMember` (Q3: strangers earn nothing); `ingestRating`
only recomputes when self also has a rating row on the rated post —
the pair-completion guard, added after a real regression: a trusted
follower's 0.8-override broadcast was being erased by a recompute
with empty ground truth.

Pinned anchors (`TestEndorsement_AstroturfRingStaysWeightless`,
`TestEndorsement_HeavyHonestReposterEarnsModestStanding`, plus the
three verdict-flipped legacy tests, all with the old number in the
comment): one matched derived pair P = 23/45 ≈ 0.5111 (was ≤ 0.5
under the cap); one mismatched P = 4/9 ≈ 0.4444 (was ≈ 1/3 at full
mass — punishment direction unchanged, scrap mass slows convergence
4×); the astroturf ring {r:0, w:2} → P = 0.25 on EVERY tag, belief
exactly zero, while the ring's target author keeps exactly his
{0.8, 7.2} → 0.18; the verdict-mirror's eight full-mass matches
earn 0.58 asymptoting at 0.6; david's one compass rating ({0.6, 0.4}
→ 1.6/3) outweighs the ring's summed belief of zero; the heavy
reposter earns 3.8/7 ≈ 0.5429 from a season of honest reposts, one
compass rating RECEIVED adds +0.0446 > the whole season's +0.0429,
and one compass rating GIVEN outweighs four clicks of history (final
mass 7.0 — compass and repost evidence coexist, the pre-06 clobber
would have kept only one). ReplayDoesNotStack now pins 23/45 (the
exact-0.5 pin was the cap itself).

Post-implementation review (independent agent pass, all nine goldens
re-verified by hand) caught one real defect, fixed before close: the
recompute swept the endorser's WHOLE rating history while the
pair-completion guard was post-granular, so any gated recompute could
still absolute-SET a zero-material cell over a manual override in an
unrelated tag — the exact regression class the guard exists for. The
recompute's tag scope is now exactly the triggering post's tags
(`recomputeEndorserTrust` takes them; the history-wide
`tagsTouchedBy` sweep is gone, and the deletion path reads the
retracted post's tags off the note instead of scanning 500 rows of
history), pinned by
`TestEndorsement_UnrelatedRecomputeKeepsManualOverride`. Two minors
fixed with it: the deletion path now gates its recompute on
`isGraphMember` like every other mechanism-A trigger (the retraction
itself is honored for anyone — a retracted signal must stop counting)
— pinned by `TestEndorsement_RetractionOfAnUnfollowedEndorserDoesNotRecompute`;
and `recomputeAfterOwnRating` now skips a failed co-rater's
maintenance rather than aborting the loop for everyone after them.
