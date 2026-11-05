# Retire bilateral friendships; make trust-share public

## Problem

The friendship protocol (`backend/pkg/v3/modules/friendship/`, kind 30117,
gift-wrapped NIP-59 rumor, bilateral accept) exists to scope a smaller,
mutually-chosen circle apart from the public follow graph — mainly so
trust-share (the per-tag Dirichlet evidence broadcast feeding 2-hop
transitive trust and expertise weighting, kind 8803) could stay private to
that circle plus followers.

A design-review session (2026-11-05) found that scoping no longer earns its
keep: ratings (kind 8801/8802) are already fully public and trivially
aggregatable into a per-topic opinion profile of any pubkey — a gap already
accepted elsewhere in this project, not something trust-share's privacy was
ever actually closing. Keeping trust-share private while the ratings it's
derived from are public was inconsistent, and the one real asymmetric cost
of that privacy — a fixed debounce window that let relay-level timing
correlation leak which of a node's public followees were also accepted
friends — was a real, flagged gap with no good fix, since reducing it required
weakening either privacy or responsiveness while the inconsistency it was
protecting against had already lost most of its reason to exist. The project
is explicitly a public microblogging site at this phase; a bidirectional,
privacy-scoped relationship concept becomes worth building again once a
future privacy feature (Circles) needs something to scope *to* — not before.

## Decision

- **Trust-share becomes a public, signed broadcast** — same posture as a
  rating: no gift-wrap, no friend/follower recipient list. Debounce stays,
  reframed purely as flood control (reuse the generic emission-limiter from
  flood-control ticket 01), not as a privacy measure.
- **No separate audit/re-derivation mechanism is built.** Trust-shares and
  the ratings they're derived from are both public; that visibility alone is
  the honesty mechanism. A future dispute/distrust response to a mismatch,
  if one is ever found useful, is a separate ticket, not a precondition.
- **The friendship protocol is retired entirely** — module, kind 30117,
  gift-wrap usage, bilateral accept/reject flow, all of it.
- **Every remaining consumer of "accepted friend" collapses to plain
  `followed`** — not even mutual-follow. No new relationship concept
  replaces it.
- **Net effect worth stating plainly**: after this, NIP-59 gift-wrap is used
  for exactly one thing left in this system — direct messages. Everything
  else (ratings, want-lists, and now trust-share) is public. This is the
  "gift-wrap only for 1:1 messages, public otherwise" principle already
  stated as this project's current-phase policy, now consistent end to end.

## Consequences

- Two tickets: backend protocol/consumer rework (01), frontend UI removal/
  rework (02).
- This is a breaking wire-format change for trust-share (kind 8803's
  envelope changes from gift-wrapped to plain) and a full kind retirement
  for friendship (30117) — not forward-compatible with any already-deployed
  client expecting the old shapes. Acceptable at this project's current
  stage (pre-wide-deployment); flag explicitly if that assumption no longer
  holds by the time this is implemented.
