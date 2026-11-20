# Feed integrity and live feedback — owner-reported bugs (2026-11-17)

Status: settled — all seven tickets implemented (statuses on the tickets carry the details); spec status corrected 2026-11-20.

The owner reports that feed and map surfaces still betray the app's own
identity and progress rules, even where the underlying profile cache or
network activity already has the data:

- Discovery and subscribed feeds show anonymous-looking `npub1…` rows and
  missing avatars even when the same people are named elsewhere; the feed
  should hold only named people and should attempt avatar backfill.
- Opening an empty tag gives no visible activity. The reader cannot tell
  that the node is actually checking relays.
- The network map does not show every tag.
- Dense relay sets make the network map and profile map unreadable.
- Dense expertise tags make the profile expertise chart unreadable.
- UI updates arrive late: leaving/re-entering a page or restarting the app
  makes state appear that the already-open surface should have shown.

## Tickets

- [01-named-people-and-avatar-backfill.md](issues/01-named-people-and-avatar-backfill.md)
- [02-empty-tag-relay-progress.md](issues/02-empty-tag-relay-progress.md)
- [03-network-map-tag-coverage.md](issues/03-network-map-tag-coverage.md)
- [04-dense-map-layouts.md](issues/04-dense-map-layouts.md)
- [05-dense-expertise-chart.md](issues/05-dense-expertise-chart.md)
- [06-late-ui-refresh.md](issues/06-late-ui-refresh.md)

## Working rules

Each ticket records only its own defect and acceptance; fixes land per
ticket. Shared helpers may be reused but no ticket silently fixes another.
