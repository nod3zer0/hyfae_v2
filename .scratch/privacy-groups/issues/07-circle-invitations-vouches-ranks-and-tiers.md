# 07: Circle invitations, vouches, ranks, and access tiers

Status: proposed
Type: design
Blocked by: 03

## Goal

Give shared circles auditable membership standing and configurable tiered
access using their own signed evidence, not a global Hyfae rank or automatic
expertise-WoT inheritance.

## Required design

- Define a signed membership history containing circle/policy/membership
  epochs, member pseudonym, primary sponsor, invitation/acceptance,
  vouches/withdrawals, promotion/demotion, suspension/removal, capabilities,
  and key epochs.
- Use one primary sponsor per member, rooted at the founder, so members can
  inspect a comprehensible invitation tree. Additional supporters are
  vouches, not alternate parent invitations.
- Make membership/rank history visible to members as signed evidence, with
  encryption/relay-visibility boundaries stated explicitly.
- Support policy inputs for membership age, identity-age evidence, vouch
  count/rank, distinct invitation branches, sponsor standing, invite quotas,
  probation, and explicit appointment.
- Distinguish reliable circle membership age from identity-age evidence.
  Self-declared Nostr `created_at` is not proof of account creation time;
  first-seen evidence needs its own trust wording.
- Compute eligibility from rules but record rank transitions as explicit
  membership epochs. Avoid continuous permission/key churn whenever a vouch
  is withdrawn.
- Define a consistent authority for concurrent admissions, votes, removals,
  and epoch signing. Conflicting authority epochs must be detectable.
- Separate standing/rank from capabilities: read tier, post, invite, vouch,
  serve, host, and administer need not be implied by one another.
- Use `(circle, tier, epoch)` keys for real read restrictions. Specify
  historical-access policy on joining/promotion and rotate affected keys on
  demotion/removal. Already downloaded plaintext remains unrevocable.
- Integrate circle membership/rank into serving and room authorization.
  Tiered serving of unencrypted public content allocates resources only; it
  is not confidentiality enforcement.

## Acceptance

- Members can determine who invited and vouched for a pseudonym, its current
  rank/capabilities, and the evidence for every transition.
- Sybil analysis covers aged key farms, colluding branches, vouch rings,
  invite quotas, withdrawal, sponsor revocation, and descendant review.
- Promotion, demotion, removal, and late-join cases have unambiguous key and
  history behavior.
- No global rank is created, and public expertise WoT cannot silently grant
  circle membership or access.
