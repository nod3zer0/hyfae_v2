# 06: Implement compact menu and diagnostics screen

Type: task
Status: done (2026-11-15)
Blocked by: (none)

The owner-approved 05 contract is shipped.

## Delivered

- `shared/widgets/menu_sheet.dart` is one flat six-row launcher, in
  order: Notifications, Account, Trust history, Settings,
  Network & diagnostics, Log out. Feed, Wiki, Bazaar, Chat and
  Profile remain exclusively in bottom navigation.
- All permanent menu subtitles and section headings are gone. The
  notification center's live `unreadCount` drives a real badge and
  icon state; no decorative secondary label replaced it.
- Navigation preserves close-then-push and explicit route names.
  Account remains the identity/key-custody destination.
- `modules/settings/network_diagnostics_screen.dart` provides the
  Node status and Swarm tabs. Node status reuses the new
  `NodeStatusView` body extraction. `SwarmSettingsScreen(embedded:
  true)` reuses its existing state and controls without duplicate
  app chrome. Direct links still open each screen independently with
  its original Scaffold and title.
- Logout behavior is unchanged: cancellation leaves the sheet open;
  confirmation still runs `askLogOut` → `closeSession` and unwinds
  the route correctly.
- English and Czech follow the approved localization ledger: new
  `menuNetworkDiagnostics`, reused `menuNodeStatus`/`menuSwarm` and
  retained labels; every obsolete menu section/subtitle key is gone.

## Verification

- New `test/menu_sheet_navigation_test.dart`: six approved rows,
  no duplicated primary destination, final rows on-screen at 280dp,
  live unread badge, both diagnostics tabs, body-level Swarm reuse,
  and unchanged direct Swarm route.
- Existing `test/menu_sheet_logout_test.dart`: cancellation, exact
  confirmation/shutdown ordering, sheet closure, and route unwind
  all pass unchanged.
- Full suite: **844 passing** (`flutter test --concurrency=4 test/`).
- Targeted `dart analyze` on the changed production files: no issues.
- Linux integration screenshot scenario passed and the rendered
  menu, Node status tab, and Swarm tab were inspected. The menu is one
  compact readable sheet and the unread count is a badge. The Node
  tab renders its add-relay input and error/retry state under its
  `Network & diagnostics` AppBar; both tab labels are always present.
- Swarm's fixture holds the existing async load spinner because it
  returns no data. Both the direct route and embedded tab were widget
  tested; no claim of browser accessibility or pixel-diff CI coverage.
