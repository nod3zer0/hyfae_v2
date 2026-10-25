# 06 - Endorsement cap retirement (implicitTrustCap)

Type: task
Status: open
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
