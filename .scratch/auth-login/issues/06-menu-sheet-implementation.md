# 06: Implement the compact menu and diagnostics screen

Type: task
Status: open
Blocked by: (none)

## Prerequisite

Ticket 05 is resolved and its numbered decisions and `## Answer` are the
owner-approved contract. Do not reopen primary-navigation duplication, Account
semantics, permanent subtitles, menu section headings, diagnostics visibility,
or the launcher-versus-arena decision.

## Deliverable

- Replace the menu's twelve subtitle-bearing rows and two section headings with
  one flat list: Notifications, Account, Trust history, Settings, Network &
  diagnostics, Log out. Cut Feed, Wiki, Bazaar, Chat and Profile; primary
  navigation exclusively owns those destinations.
- Remove permanent menu subtitles. Preserve a genuine Notifications unread
  badge, not decorative or explanatory secondary copy.
- Add a dedicated Network & diagnostics screen with Node status and Swarm tabs.
  Keep both discoverable regardless of faults and retain the existing direct
  Settings links. Do not introduce a nested menu.
- Keep Account pointed at its identity/key-custody screen. Do not turn it into
  account switching or open the account gate from that row.
- Preserve remaining rows' close-then-push navigation. The menu is a launcher,
  not an inline action arena.
- Preserve logout exactly: cancellation leaves the menu open; confirmation
  continues through `askLogOut`/`closeSession`, closes the sheet, shuts down the
  session, and lands on the persistent account gate. Any Account-screen logout
  must retain the same flow.
- Apply ticket 05's localization-key ledger: keep shared navigation and retained
  row-label keys, add `menuNetworkDiagnostics`, reuse `menuNodeStatus` and
  `menuSwarm` for diagnostics tabs, and remove obsolete section/subtitle keys.
  Supply English and Czech copy and regenerate localization.
- Use existing design tokens, ordinary icons, accessible semantics, real
  disabled states, and minimum 48 px targets. Keep the sheet compact and usable
  at narrow widths without reintroducing overflow.

## Verification

Exercise the public menu and navigation behavior with widget/integration tests:
all six rows, unread-state presentation, both diagnostics tabs and their direct
settings entries, Account's destination, absence of duplicate destinations and
permanent subtitles, and logout cancellation/confirmation/order/unwind. Update
the real rendering screenshot harness and inspect its output for the menu and
new diagnostics screen, including a narrow viewport.

Run focused Dart analysis and the full Flutter suite; regenerate localization
and check only the files edited. Do not claim real browser accessibility,
overflow, or visual acceptance from widget tests alone. Do not run `dart format`
across the tree.
