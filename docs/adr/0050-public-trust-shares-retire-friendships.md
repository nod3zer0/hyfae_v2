# Public trust-shares replace the friendship protocol

Date: 2026-11-06
Status: accepted (supersedes ADR 0028; amends ADR 0009)

## Context

Trust-share kind 8803 originally used bilateral friendships and NIP-59
per-recipient wrapping. ADR 0028 widened the audience to follows, but the
result still paid privacy and recipient-computation costs for information
whose constituent public ratings were already aggregatable. At this
pre-wide-deployment phase Hyfae is a public microblogging system; a separate
negotiated relationship earns no wire or persistence surface. ADR 0049 also
records the decision not to build an audit or re-derivation verifier.

ADR 0028's follow graph analysis remains useful: a relationship edge does
not replace `wot.IngestBulk`'s sender threshold. The threshold continues to
decide whether a sender's testimony enters the receiver's peer matrix.

## Decision

Kind 8803 is one public, signed, non-replaceable event containing the
author's current directly held evidence vector. It has no gift-wrap,
seal, recipient computation, or friendship/follower audience tags. Ratings
and trust-shares consequently use the same public signed-event posture.
Publication remains debounced and independently metered by
`network.EmissionBudgetTrustShare`. Inbound events use the same trust
classification, quarantine, and emission controls as other public input;
an unknown sender receives only the bounded allowance, and `IngestBulk`
still decides whether its testimony enters the matrix. Shares contain only
self evidence, so received testimony is never re-gossipped.

The friendship module, kind 30117, its repository and database table are
removed. Kind 30117 is retired and will not be reused. Existing operation
and field names containing `friend` remain only as wire-compatibility
labels where removal is outside this protocol change; their relationship
inputs are the plain follow list. Direct messages remain the sole NIP-59
gift-wrapped application flow.

This is an accepted breaking wire change, per
`.scratch/retire-friendships/spec.md`. No audit, claim comparison, or
re-derivation verifier is introduced.

## Consequences

Any subscriber can read and verify a trust-share, including one from an
author it does not follow. Unfollowed testimony can propagate only when
the receiver's existing trust threshold admits it. Follow lists continue
to curate friend-agreement and friend-flag displays and supply followed
authors' relay lists for bootstrap fallback. Privacy-scoped relationships
may be designed again if a future Circles feature requires them, but are
not retained speculatively.
