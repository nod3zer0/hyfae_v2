# 05: The menu sheet is getting confusing (grill the shape first)

Type: grilling
Status: open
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

## Deliverable

A decision list (keep/cut/relabel, with the l10n keys each way) the
owner signs off, THEN an implementation ticket filed from it. No code
in this ticket.

## Boundaries

- The gate is ticket 03/04's surface; this sheet's Log out row keeps
  calling `askLogOut`/`closeSession` however the rows reshape.
