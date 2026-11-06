# 02: remove the friend-request UI flow; repoint the network-map filter

Type: task
Status: resolved 2026-11-06
Blocked by: 01 (the backend operations this UI calls are retired there)

## Context

See `../spec.md`. Confirmed via code trace, friend-request-accepted is a
real, concentrated user-facing concept today:

- `frontend/lib/modules/friendship/friendship_provider.dart` — the whole
  `FriendshipState`/`FriendRequest` model (pending/accepted/rejected),
  `acceptedPubkeys`, resume-polling.
- `frontend/lib/modules/profile/profile_screen.dart` — "Send Friend Request"
  button (~line 543), "Pending Friend Requests" section with accept/reject
  (~line 599), a "friend request accepted" snackbar (~line 1829).
- `frontend/lib/modules/profile/network_map_filter.dart` (~lines 60-62, 173)
  and `network_map_filter_sheet.dart` (~line 207) — a "Friends only" toggle
  on the network map, filtering to `p.friend == 'accepted'` nodes
  specifically (pending excluded by design).
- `frontend/lib/modules/profile/network_graph_provider.dart` (~lines 33-35)
  — carries a raw friendship-status string per graph node, feeding the
  filter above.
- `frontend/lib/modules/twitter/widgets/friend_split_badge.dart` — reads
  the backend's friend-split data (ticket 01's `handleFriendAgreements`).

Not affected, confirmed: `twitter_friends_feed_provider.dart`, despite its
name, is already follows-based per its own code comment ("Follows, never
friends") — no change needed there.

## Decision

- Delete the friend-request send/accept/reject flow entirely: no bilateral
  action exists anymore to drive it. Remove `friendship_provider.dart` and
  the profile screen's request sections/snackbar.
- Repoint the network-map "friends only" filter to plain `followed` —
  rename the toggle accordingly ("Followed only" or similar), keep the
  filtering *capability* (narrowing the map to people you follow is still a
  useful view), just change what it reads: `network_graph_provider.dart`'s
  per-node field becomes a followed boolean, not a friendship-status string.
- Update `friend_split_badge.dart` to match whatever ticket 01 lands on for
  the backend's friend-split data (now follows-based).
- Grep the rest of the frontend for any other `friendship_provider`/friend-
  request references this list missed before considering the removal
  complete.

## Out of scope

- Any new UI for a future scoped-relationship/Circles feature — not this
  ticket.

## Testing

Opening a profile shows no "Send Friend Request" affordance and no pending-
request section. The network map's filter toggle narrows to followed
accounts and is labeled accordingly. The friend-split badge renders using
follow-based data with no runtime error from a removed backend field.
`flutter analyze` and the existing widget test suite pass with
`friendship_provider.dart` and its direct consumers gone.

## Closeout (2026-11-06)

- Deleted the friendship provider and its tests, profile request/pending
  controls and notification cases, and the retired endpoint constants.
  Profile follow/unfollow, mute, and report actions remain.
- Removed the redundant accepted-friends map filter, node glyph, legend row,
  and sort priority. The existing followed-only filter supplies the useful
  map-narrowing behavior. The trust-breakdown compatibility `friend` wire bit
  now explicitly reads as `followed` and uses follow-icon semantics.
- Friend-split and own-profile trust-radar copy now distinguishes followed
  people from all admitted public peers, respectively. Legacy operation and
  provider names remain where they preserve a backend compatibility contract.
- The nine directly affected test files, including `trust_breakdown_sheet_test`,
  passed (77 tests). The complete `flutter test` suite passed (732 tests).
  `flutter analyze` reports no errors; its remaining four informational lints
  are in untouched `hyfae_bindings.dart` and `secret_store_io_test.dart`.
- Browser visual, responsive, overflow, accessibility, contrast, and target-size
  acceptance was not measured because this environment has no browser render
  backend. The passing widget tests are not represented as those gates.
