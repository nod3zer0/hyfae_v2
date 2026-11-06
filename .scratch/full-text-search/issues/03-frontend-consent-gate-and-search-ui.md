# 03: one-time consent gate for network asks; search UI; onboarding disclosure

Type: task
Status: resolved
Blocked by: 02 (for the search half specifically — the consent gate itself
could land independently and retrofit onto ticket 21's existing buttons
first)

## Context

See `../spec.md`. A design-review session (2026-11-05) decided that
publishing a want-list to the network — whether an ID-based "ask network"
request (relays-as-trackers ticket 21, already shipped) or a free-text
search (ticket 02) — should go through one consistent, one-time user
consent gate, rather than two different UX treatments for what's
conceptually the same action from the user's point of view. The general
fact that this is a public network belongs in onboarding, stated once, not
re-explained at every point where it becomes locally relevant.

## Decision

1. **One consent dialog, not per-feature ones.** The first time a user
   triggers *any* action that publishes a want-list — ticket 21's existing
   "Ask network" buttons on an empty profile/thread, or the new search
   feature — show: "This query is public — send it? [Yes] [No]". Remember
   the answer (a local, persisted flag) so it doesn't reappear on
   subsequent uses; a "no" should not publish the want and should leave the
   triggering UI in its prior state (don't fire a half-confirmed request).
2. **Retrofit ticket 21's existing buttons** to go through this same gate —
   they currently fire without any confirmation.
3. **A general "this is a public network" disclosure** added to the
   existing first-run onboarding tour (confirmed this app already has one,
   `frontend/lib/src/app/` or wherever `first_run_tour_test.dart`'s subject
   lives) — stated once, early, rather than only surfacing at the moment of
   first network-ask.
4. **Search UI**: wherever local search results render today, add the
   "search the network too" affordance that triggers ticket 02's backend
   leg (through the consent gate above), consistent in spirit with ticket
   21's "Ask network" buttons — explicit user action, not automatic.

## Scope

- A new shared widget/dialog for the consent gate, callable from any
  want-list-publishing action site.
- Wire it into ticket 21's existing profile/thread "Ask network" buttons
  (`frontend/lib/modules/profile/`, `frontend/lib/modules/twitter/` or
  wherever those landed) and the new search UI.
- A persisted "has seen the network-ask consent" flag (local settings
  store, not synced).
- The onboarding tour addition: one new step/slide stating the public-
  network fact plainly.
- Search UI: a "search the network" action on the existing local-search
  results screen, gated by the same consent flag.

## Out of scope

- Any change to the backend want-list mechanics themselves — this ticket is
  purely the consent/UI layer around actions ticket 02 (and the already-
  shipped ticket 21) already make possible.

## Testing

First-ever network-ask action (either an existing "Ask network" button or
the new search-the-network action) shows the consent dialog; answering "no"
does not publish anything; answering "yes" publishes and the flag persists,
so a second network-ask action anywhere in the app does not show the dialog
again. The onboarding tour includes the public-network disclosure step.

## Closeout

- Added `network_ask_consent.dart`: a tri-state, device-local preference that
  never interprets an unloaded/missing preference as consent. The first direct
  network ask publishes only after Yes; No/dismissal changes no triggering UI
  state and stores no authorization. A shared affirmative answer survives
  restart and applies across feature surfaces.
- Routed profile post history, empty-thread replies, wiki ghost-node d-tag
  fetch, and existing profile-name search through the same gate. Deliberately
  left scroll-driven tag-range pagination automatic rather than inserting a
  modal into scrolling; it is classified as automatic backfill, not an explicit
  `Ask network` action.
- Added compact post hits and the Posts scope to unified search. The network
  action is present for both populated and empty local results, sends
  `search.query {askNetwork:true}` for selected post/article scopes, plus the
  existing kind-0 name want for People. Request-sent copy does not claim that
  peers answered or found anything; a separate local refresh re-queries without
  publishing another want.
- Added an early public-network onboarding slide in English and Czech, and
  updated the tour's unit and screenshot-harness page lists/counts.
- Verified `flutter gen-l10n`, targeted formatting of edited Dart files,
  `flutter analyze lib test integration_test --no-fatal-infos`, the consent/
  search/onboarding/design-doctrine/contrast suites, and the full Flutter suite
  (`740` tests, all passed). Analyzer reports only pre-existing infos in
  `hyfae_bindings.dart` and `secret_store_io_test.dart`.
- No browser or desktop screenshot/render pass was run here. Consequently
  browser accessibility, overflow, responsive layout and target-size rendering
  are unmeasured; the passing contrast suite computes WCAG ratios from tokens,
  not rendered browser styles.
