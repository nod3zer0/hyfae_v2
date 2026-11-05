# ADR 0049: public visibility is the honesty mechanism, not a verification protocol

## Status

Accepted, 2026-11-05.

## Context

Across several independent protocol reviews this project has run
(moderation flags, rating disputes, congestion/relay-migration signals, and
most recently trust-share), the same question kept recurring: what happens
when a peer publishes a false or dishonest claim — a congestion signal that
isn't real, a relay-migration announcement pointing nowhere, a trust-share
that doesn't match the sender's own actual rating history? In every case the
honest answer found was the same: nothing automatically detects or
penalizes the lie, beyond the general trust machinery already discounting
an untrusted sender's testimony.

The most recent instance crystallized the decision rather than just
restating the open question. Designing the retirement of bilateral
friendship (`.scratch/retire-friendships/`) required deciding whether a
newly-public trust-share needed a companion audit mechanism — some way to
recompute a peer's claimed trust-evidence summary from their own raw public
ratings and flag a mismatch. The answer settled on was: no. The published
summary and the raw ratings it's derived from are both public; that
visibility alone is enough, and building a formal recompute-and-compare
verifier adds a second system that has to stay correct in lockstep with the
first, for a dishonesty risk nobody has yet shown is actually exploited.

## Decision

This project does not build automated verification/audit machinery for
claims whose underlying evidence is already public. Where a claim (a
congestion signal, a relay-migration announcement, a trust-share summary,
a self-reported fact-check or moderation standing) can in principle be
checked against other public data, the check is left to:

1. **The general trust discount** every protocol already applies — an
   untrusted sender's claim is already weighted toward zero regardless of
   whether it's true, so a stranger gains nothing by lying.
2. **Whoever actually wants to look** — the data needed to catch a
   mismatch is public, so nothing stops a future tool, a curious user, or a
   later ticket from building a checker if a real incident ever shows this
   matters in practice.
3. **The existing dispute/distrust response** (rating's dispute mechanism,
   `handleResolveDispute`; the general ability to withdraw trust from
   anyone) as the consequence once a lie *is* noticed, rather than a
   dedicated automatic detector that notices it in the first place.

This is a deliberate choice not to build verification infrastructure
speculatively. It is explicitly revisitable: if a specific, demonstrated
abuse pattern shows that visibility-plus-discounting isn't enough in
practice, building a targeted checker for that one claim type is a normal
future ticket, informed by a real incident rather than a hypothetical one.

## Consequences

- No new verification subsystem gets added to close any of the
  "no negative feedback for a lying peer" findings recorded in this
  project's own protocol reviews (congestion/migration signals, trust-share
  honesty) unless a concrete abuse case motivates one.
- This keeps the system's trust surface area smaller: one mechanism (trust
  discounting plus the ability to withdraw trust) covers every claim type,
  rather than a bespoke verifier per protocol that reviewers have to
  separately reason about.
- The tradeoff accepted: a sophisticated, patient attacker who has
  genuinely earned trust could lie for some window before anyone notices
  and withdraws it. This is treated as an acceptable cost at this project's
  current scale and threat model, not a solved problem — the same posture
  ADR 0043 already takes toward Sybil resistance (containment rather than
  prevention).
