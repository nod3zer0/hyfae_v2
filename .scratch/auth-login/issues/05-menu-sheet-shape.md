# 05: The menu sheet is getting confusing (grill the shape first)

Type: grilling
Status: resolved
Blocked by: (none)
ADR: (none)

## Why

Owner report 2026-11-01: "The Frontend 2 menus are getting confusing,"
narrowed by the owner to the menu sheet. What the sheet is today
(`menu_sheet.dart`): three sections - Destinations (Feed, Wiki,
Bazaar, Chat, Profile), then Notifications, Account, Trust history,
Settings, Node status, Swarm, Log out - every row carrying a subtitle,
so twelve rows and twelve explanations. It grew one row per feature
ticket (navTab* keys are shared with the app's own navigation in
`app.dart`), and the destination rows duplicate what the primary
navigation already is. A sheet that explains itself twelve times has
stopped being a map and become a manual.

## The questions to grill before writing code

1. Are the five destination rows a map of the app or a duplicate of
   the primary navigation? If duplicate, they go, and the sheet is
   "things that are not destinations".
2. Do subtitles earn their rows? (Several restate the label:
   "Settings" / menuSettingsSubtitle.) One line per sheet, at most -
   probably zero - and the doctrine's copy-rules apply.
3. Account vs the account gate vs Log out: ticket 01's strand note
   says the only way out was "menu -> Account -> the bottom of a
   list". With the gate now a picker of accounts, what does the
   Account row even mean mid-session - switch account, log out, see
   the key? One row, honest label.
4. Node status and Swarm are operator surfaces; do they belong beside
   Feed, or under a "device" grouping, or hidden until diagnostics
   matter?
5. The Improve sheet (post-improve-flow) just taught the app that a
   sheet can BE the arena instead of a launcher; is there anything
   here that wants the same collapse?

## Round 1 decisions (owner, 2026-11-08)

The owner agreed to all six recommendations:

1. Cut Feed, Wiki, Bazaar, Chat and Profile. Primary navigation exclusively
   owns those five destinations.
2. Cut permanent subtitles. Concise labels and icons carry meaning; genuine
   live state may remain as a badge or secondary status.
3. Keep Account as the identity/key-custody destination, not Switch account.
   Log out remains separate and retains `askLogOut`/`closeSession`; logout is
   the already-approved account-switching path.
4. Group Node status and Swarm under Network & diagnostics, retaining their
   Settings links and keeping both discoverable regardless of faults.
5. Keep Notifications in the menu as access independent of the Feed-local
   bell; its unread state, not a permanent subtitle, carries live state.
6. Keep Trust history as the global trust-audit destination while retaining
   the contextual profile Reputation link.

## Round 2 decisions (owner, 2026-11-08)

7. Network & diagnostics opens one dedicated screen with Node status and
   Swarm as its two sections or tabs. Do not nest another menu in the sheet;
   retain the existing Settings links.
8. The menu remains a compact launcher, not an inline action arena. Log out
   is its sole immediate action and retains the existing confirmation and
   session-close behavior.

## Round 3 decisions (owner, 2026-11-08)

9. Use one flat menu: Notifications, Account, Trust history, Settings,
   Network & diagnostics, Log out. Remove the former Destinations and Settings
   section headings.
10. Network & diagnostics uses two tabs, Node status and Swarm. Existing
    Settings links continue opening each surface directly.

The owner confirmed the final contract on 2026-11-08. Delivery is ticket 06.

## Answer

- Remove the five primary-destination rows. Their shared `navTabFeed`,
  `navTabWiki`, `navTabBazaar`, `navTabChat` and `navTabProfile` keys remain
  because primary navigation still uses them.
- Keep one flat six-row launcher in this order: Notifications
  (`menuNotifications`), Account (`accountTitle`), Trust history
  (`menuTrustHistory`), Settings (`menuSettings`), Network & diagnostics (new
  `menuNetworkDiagnostics`), Log out (`accountLogOutRow`). Remove
  `menuSectionDestinations` and `menuSectionSettings`.
- Remove every permanent menu subtitle and its now-unused keys:
  `menuFeedSubtitle`, `menuWikiSubtitle`, `menuBazaarSubtitle`,
  `menuChatSubtitle`, `menuProfileSubtitle`, `menuNotificationsSubtitle`,
  `menuAccountSubtitle`, `menuTrustHistorySubtitle`, `menuSettingsSubtitle`,
  `menuNodeStatusSubtitle`, `menuSwarmSubtitle` and `menuLogOutSubtitle`.
  A genuine Notifications unread badge may remain; no explanatory copy is
  required to earn a row.
- Account retains its existing identity/key-custody surface; it does not open
  the gate and is not renamed Switch account. The gate stays ticket 03/04's
  surface. Logout remains a separate row and any existing Account-screen
  logout continues through the same helpers.
- Retain Notifications as menu access independent of the Feed-local bell, and
  Trust history as the global trust-audit destination with its profile link.
- Network & diagnostics opens one dedicated screen with two tabs, reusing
  `menuNodeStatus` and `menuSwarm` for Node status and Swarm. Existing direct
  Settings links remain. Do not add a nested menu or fault-only visibility.
- The sheet remains a launcher, not an action arena. Logout is its only
  immediate action. Cancel leaves the sheet open; confirm continues through
  `askLogOut`/`closeSession`, closes the sheet, and lands on the persistent
  account gate. Other rows preserve the existing close-then-push behavior.

## Deliverable

A decision list (keep/cut/relabel, with the l10n keys each way) the
owner signs off, THEN an implementation ticket filed from it. No code
in this ticket.

## Boundaries

- The gate is ticket 03/04's surface; this sheet's Log out row keeps
  calling `askLogOut`/`closeSession` however the rows reshape.
