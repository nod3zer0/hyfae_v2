# 07: Real-person badge

Status: open
Type: task
Blocked by: 04 (role weighting)

## Problem

"verified_real_person"-class claims need a per-viewer tally, not a
count. ADR 0055 §5: this is ADR 0041's machinery on new label values —
no new kind, no new mechanism.

## Work

- Attestation values in the `annotation` namespace on a `p` target
  (the ADR 0041 carrier: kind 1985 via `labels.BuildForProfile`; one
  pubkey per label — a second pubkey would have to go in the value, the
  `migration-from:<hex>` precedent).
- Tally from signatures the viewer received, each weighted by the
  viewer's trust in the attester (direct + two-hop damped propagation
  via the 8803 walk); never from any claimed count.
- Role weighting from ticket 04's policy read: excluded → zero, vouch →
  full standing.
- Profile badge with the denominator display: "attested by 9 of the 12
  people you trust most" (ADR 0041's exact rule — numerator and
  denominator together or nothing).
- Never a gate for anything; quarantined key's self-attestation counts
  zero; attestations are permanent public linkability statements — the
  attest action's UI says so.

## Acceptance

- 500 sybil self-attestations from unevidenced keys move nothing for
  any viewer.
- A newcomer attested by a vouched real-life friend of the viewer
  shows the badge day one.
- No surface gates on the badge (grep-level + test).
