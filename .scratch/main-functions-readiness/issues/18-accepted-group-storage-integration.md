# 18: Accepted-alias-group storage integration

Type: task
Status: open
Blocked by: 12, 14, 15, 16, 17

## Contract

Join the owner-confirmed shared-aliasing ticket 08/12 with storage ticket 13.
Accepted groups affect attribution, retention and purging, while raw declaration/
withdrawal history and local accepted/dismissed choices obey their own protection
rules across relay redelivery. This integration must not create another naming or
deletion authority.

## Deliverable

- Replace the accounting resolver's literal-only grouping with the same accepted,
  unwithdrawn symmetric/transitive groups used by feeds/trust/wants. Display one
  combined group row with expandable exact-tag drill-down. Do not double count
  unique objects carrying several members, and do not silently figure unaccepted/
  dismissed/withdrawn edges into any scope.
- Optional group age/count and evictable-media byte settings use the public alias-
  group identity deterministically across label/display changes. Exact-member
  overrides remain inspectable. Preserve settings through merging, splitting and
  display replacement, exposing conflicts instead of silently choosing a lexical
  leader as canonical.
- Resolve overlapping explicit member/group/person scopes by the owner-approved
  least-restrictive admitting choice; membership changes recompute retention from
  current accepted groups and retained objects. Do not detach signed tags. Group
  retention remains independent from the group-expanded network wants built by
  ticket 12.
- Group purge previews/execution cover all accepted members, deduplicate shared
  content/media and preserve accepted/dismissed alias state and its required
  raw evidence. Exact-tag purging never deletes the accepted alias itself or
  prevents other group members from refetching that object. Display replacement
  changes presentation only, not scope identity.
- Add exact-tag and accepted-group controls to the tag/Alias-management views
  agreed in ticket 13, with combined rows + expandable member list and complete
  group/network/refetch effects. Retain literal-tag fallback behavior for invalid
  or unavailable group data and honest loading/error states.
- Preserve q13 pin/block conflict handling and q16 group pin/subscription actions
  from aliasing. A storage purge must never bypass them, while retention protection
  for accepted evidence must not accidentally resurrect blocked content.

## Verification

Through public backend and Flutter seams, use real multi-node declarations/
withdrawals plus file-backed storage for group accounting, multi-member unique
counts, exact-member drill-down, group/exact scope precedence, merge/split policy
identity, persistent protected alias evidence after cache purge/refetch, deliberate
exact/group purge, orphan rediscovery and no blocked-content resurrection.

Cover accepted, dismissed, withdrawn and transitively regrouped declarations and
multi-tag/shared-media objects; localize and render narrow group/member/previews.
Widget tests alone cannot prove shared-group state: use the ticket-12 real
loopback-relay fixture for its part. Run affected Go and full Flutter suites;
format only edited Dart files and write Go test output to files.
