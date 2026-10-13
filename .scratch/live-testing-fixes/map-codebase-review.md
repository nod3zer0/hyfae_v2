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
- 07-codebase-review-frontend-plumbing — FIXED AND LANDED (see
  issues/07-codebase-review-frontend-plumbing.md): 14 items (requestId
  counter, subscription detach — with the not-awaited cancel lesson
  the awaiting version failed 39 tests through —, provider
  mounted/generation guards incl. community-note + follows ones the
  repro surfaced, dead aggregated-context deleted, wasm event buffer
  + shutdown close, EnqueueRequest honest status both tiers,
  swarmCommunity throw, media timeout, negotiation_status deleted,
  dual-spelling backfill keys, ownership comment). The report's
  retention storedPosts claim REFUTED (backend emits the key;
  verified by hand).
- 08-codebase-review-feed-fab — FIXED AND LANDED (see
  issues/08-codebase-review-feed-fab.md): the FAB renders on every
  slice again; FeedFilterSheet gained showDials so non-composing
  slices open the sheet in language-only mode (dials + presets +
  save-preset hidden — the composing-only half), and the FAB accent
  tracks the slice's own active filter. Pinned by the All-slice FAB
  test in feed_language_filter_test.
