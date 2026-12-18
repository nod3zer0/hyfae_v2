# 08: Deterministic circle charters and automatic governance

Status: proposed
Type: design
Blocked by: 07

## Goal

Let circles express membership, access, moderator, voting, and serving rules
in a shared executable charter without blockchain or global consensus.

## Required design

- Use a small declarative rule language over signed circle-local facts, not
  arbitrary Turing-complete client code. Support invitations, vouches,
  membership age, distinct branches, rank/capabilities, quorum, voting, and
  policy thresholds.
- Require canonical serialization/order, integer or rational arithmetic,
  bounded steps/facts/memory/rule depth, and deterministic behavior on native
  and WASM clients.
- Prohibit network/filesystem access, randomness, environment/device state,
  unanchored `now()`, and viewer-local WoT reads. Time comes from the
  accepted action/epoch; external facts enter as signed evidence or a defined
  snapshot.
- Reference policy hash/version, parent epoch, membership epoch, activation
  time, authority signatures, and resulting state hash from every governance
  action.
- Fix voting eligibility and quorum denominators at proposal start so later
  membership changes cannot manipulate an active vote.
- Define charter amendment rules, root-authority transfer, activation delay,
  member acceptance, unsupported versions, and fail-closed behavior for
  restricted operations.
- Return an auditable explanation for each decision: rule, signed facts,
  qualifying voters/vouches, and resulting epoch transition. Support
  automatic moderator assignment/removal where the charter authorizes it.
- Detect conflicting authority epochs. Halt restricted operations or expose
  a circle fork rather than inventing an unspecified longest-chain rule.

## Enforcement boundary

Honest-client evaluation is enough for local presentation and voluntary
resource sharing. It is not enough for confidentiality or relay permissions:
read access needs tier/epoch encryption, private relays need membership
authorization, and moderator removal cannot erase downloaded plaintext.

## Acceptance

- Every client produces the same state hash and explanation from the same
  policy and signed action history, including time/quorum edge cases.
- Malformed, oversized, non-terminating, unsupported, and conflicting
  policies/actions fail within explicit resource bounds.
- Policy amendments cannot rewrite historical validity silently or bypass
  the previous charter's amendment rule.
- The design distinguishes automatic client recognition from cryptographic,
  relay, and merely social enforcement for every supported action.
