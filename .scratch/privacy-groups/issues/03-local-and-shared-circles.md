# 03: Local and shared circles

Status: proposed
Type: design
Blocked by: 01

## Goal

Define circles as explicit user-controlled membership and access boundaries
over the existing follow graph, without coupling them to expertise WoT.

## Required design

### Local circles

- Membership is readable only by the owner. Clarify that owner-only does not
  necessarily mean single-device; private synchronization between the
  owner's devices is a separate storage decision.
- Support author lenses over public/otherwise visible posts and private
  recipient sets for publication.
- Recipients of a local-circle post need not learn the complete recipient
  list, and there is no shared circle feed with common membership semantics.
- A local author filter must not be broadcast to relays merely to optimize a
  public tag query; define when filtering happens locally.

### Shared circles

- Members share a roster, signed membership history, policy version, and key
  epochs. Detailed invitations/ranks are ticket 07's scope.
- Support one-to-many encrypted publication, common circle feeds, and shared
  membership/rank visibility.
- Define owner/admin authority, membership acceptance, removal, and the fact
  that downloaded plaintext cannot be revoked.

### Common semantics

- Publishing offers clear `Public` and `To circle` audience choices.
- Tag views distinguish `From circle` (authors in the lens) from `To circle`
  (posts addressed to a shared circle). A member's public post is not
  automatically a private-circle post.
- WoT may suggest contacts but never adds members, grants rank, or expands
  access automatically.
- Multiple circles may overlap. Define whether a post permits one or several
  audiences and how overlapping membership affects encryption and delivery.
- Posts, wants, media, serving, and notifications all consume the same
  audience decision rather than implementing separate interpretations.

## Acceptance

- State transitions and UI examples cover local/shared creation, membership
  changes, public/circle publication, and tag filtering.
- The design explains exactly which members and relay operators learn
  membership, audience, authorship, and timing in each mode.
- No local-circle membership list or private-circle identifier leaks through
  an ordinary public tag filter.
- Trust remains global/topic-scoped unless a separate future decision adds
  circle-scoped trust; circles themselves control access, not expertise.
