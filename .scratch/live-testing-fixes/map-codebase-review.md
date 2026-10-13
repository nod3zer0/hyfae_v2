# Map: codebase-review-round-2

## Notes

The overnight round while the user sleeps (2026-10-12): "do another
round of /code-review and fix bugs you find. Also check if things
that should be working actually work" — clarified mid-flight to mean
the CODEBASE AS A WHOLE, not just the landed changes. Six review
agents in two waves: change-scoped (the two landed live-testing-fixes
changes, bug axis + integration "does it actually work" axis) and
codebase-wide (backend core infrastructure, the backend modules no
feature audit touched, the frontend shared plumbing). Every finding
re-verified against the code before a fix lands. Findings and fixes
land here as tickets.

## Tickets

- [05-codebase-review-infra](issues/05-codebase-review-infra.md) —
  backend core infrastructure + change-scoped findings; FIXED and
  landed (14 fixes, full tree green, wasm tier green, API docs
  regenerate identical).
- [06-codebase-review-backend-modules](issues/06-codebase-review-backend-modules.md) —
  the uncovered backend modules reviewer: FIXED and landed (media
  precache pinning + unwired eviction budget, relay.add invisible pin,
  topic adoptFor re-dialing disabled relays, PostLabelView wire-key
  drift, publishEdition commit-after-publish + edition serialization,
  topic.retract declared, moderation self-label rule extended to wiki
  revisions). Recorded not-fixed: dead media/friendFlags ops (parked),
  split swarm/v3 media caches (design decision), retention
  stranger-comment budget (needs a spec answer), readout exclusion
  (deliberate per ListNotes' doc).
- 07-codebase-review-frontend-plumbing — the frontend shared-plumbing
  reviewer: engine_helper requestId same-ms collisions (both waiters
  consume the first response); .timeout does not cancel the
  firstWhere subscription (listener leak per timeout); comment
  thread/blocked-tags providers lack race + mounted guards; dead
  aggregated-context feature (no writer); wasm worker event race at
  startup (events dropped before onEvent attaches) + shutdown never
  closes the controller; Go EnqueueRequest drops silently on
  queue-full while hy_send_json returns success; swarmCommunity
  swallows errors into empty; misdocumented event-pointer ownership;
  quote dialog controller leak; media_downloader no timeout;
  retention storedPosts dead key; negotiation_status dead model;
  backfill_status snake_case keys vs the camelCase convention. TO
  VERIFY AND FIX.
- 08-codebase-review-feed-fab — the ticket-04 change reviewer: the
  FAB gating (fix 3 of ticket 04) removed the ONLY feed-screen entry
  to the understood-languages filter on non-composing slices (the
  sheet's LanguagePickerSection is every-slice by design; now only
  Settings reaches it). TO VERIFY AND FIX.
