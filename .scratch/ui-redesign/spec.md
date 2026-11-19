# UI redesign - navigation, drawer, saved (grilling settled 2026-11-19)

Owner decisions, final unless a later session contradicts them.

## End state

- **Tabs: Feed + Chat only.** The bottom bar / desktop rail carries
  exactly these two.
- **Bazaar: deleted** - the tab AND the code (frontend 213 lines + the
  backend module with its ops). Dead-code removal, not parked.
- **Wiki: deleted from the frontend** - the wiki module was already
  removed from the engine boot (owner decision 2026-11-19,
  engine.go:428); the WikiHomeScreen tab is legacy UI for a module
  whose operations answer "unknown module". The screen goes.
- **Profile tab: dissolved** - the profile header (avatar, name,
  pubkey) moves to the drawer top; settings become a drawer entry.
  "Profile and other settings will stay in hamburger menu."

## The drawer (hamburger)

A NavigationDrawer (new - there is no drawer today), themed on the
existing tokens:

1. **Identity header**: avatar, name, pubkey, settings gear in the row.
2. **Saved** - the saved-posts list (pins-and-saves ticket 02).
3. **Tags** - THE subscriptions surface. Owner: "tags are basically
   subreddits here so they should be easily accessible." The current
   tag display at the top of the feed is confusing ("I don't like how
   they are displayed now at the top"); the drawer is where tags live.
   Backed by the existing tagCounts/trending read, re-homed.
4. People-following MAY appear as a secondary section - owner said
   "mostly tags"; the design pass decides whether a Following section
   earns its place (default: tags only).

The feed's top tag chips row is reviewed in the design pass: the drawer
replaces it as the tag home; the chips row likely goes.

## Screenshot gate (owner directive)

"Use the UI/UX skills with capturing the screenshot to know that you
designed it correctly." Every new/changed screen - feed, drawer open,
saved screen, evidence picker - is verified by running the browser tier
and capturing screenshots (driven browser tab on the wasm app) against
the intended design. design-doctrine first; no UI ticket closes without
screenshot evidence.

## Sequencing (grilling round 4, Q5 - agreed)

1. pins-and-saves ticket 01 (pinned_notes + deletion ask + media pins)
2. pins-and-saves ticket 02 (save feature: card affordance + Saved list)
3. pins-and-saves ticket 03 (evidence picker = moderation-ux 04)
4. perf-hardening ticket 04 (Snapshot -> counted read)
5. sweep ticket 12 M4 (request-scoped engine threading)
6. sweep ticket 12 M2 (mute-aware census count)
7. perf-hardening ticket 08 (boot re-verify, then shared gate if standing)
8. ui-redesign (drawer + tabs + saved screen) - last: consumes the save
   feature and takes the full screenshot cycle

Deferred stays deferred: sweep ticket 12 M3 / H2 stage 3 (the single
author-IN query redesign) until measurement justifies the cursor change.

## Status (2026-11-19)

Implemented and verified:

- Tabs cut to Feed + Chat; the shell's module list, telemetry names,
  and destinations all index-aligned.
- Bazaar deleted both sides: frontend module dir, backend module,
  manifest blank import, the standard-package round-trip test, the
  BackendEndpoints section, and the ffi round-trip coverage.
- Wiki: the TAB removed; the wiki frontend module code (27 files,
  ~8,950 lines, entangled with shared widgets) stays shippable but
  unrouted — its demolition is a follow-up ticket, matching the
  engine-side removal's "keep the module code shippable" precedent.
- The drawer: the MenuSheet rebuilt as the left-slide panel (scrim +
  304dp panel, ease-out slide) with the identity header
  (AvatarWidget, the doctrine's one-avatar rule), the custody section
  (Saved screen, Tags screen), and every settings entry it already
  carried; the profile entry routes to ProfileScreen.
- The options sheet scrolls instead of overflowing with the added
  save row.
- Screenshot gate: drawer_open, saved_screen, tags_screen captured on
  the desktop embed and reviewed — hierarchy, rhythm, nothing clipped
  or broken; the drawer's bottom stretch below Log out is the one
  open taste note.
- Full frontend suite green (892 tests) after the fixture updates the
  redesign required (menu-sheet rows, avatar dialect, options-sheet
  scroll, media-target harness reason, bazaar removals).
