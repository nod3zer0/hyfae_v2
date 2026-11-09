# 17: Storage overview and scoped management UI

Type: task
Status: claimed
Blocked by: 14, 15, 16
Follow-up integration: 18

## Prerequisite

Before implementation read `docs/agents/design-doctrine.md` and the confirmed
ticket 13 Answer. Backend actual-byte counts and protected/orphan semantics are
a boundary; the Flutter side must not synthesize them from incomplete page
lists or treat repository row deletion as measured physical savings.

## Deliverable

- Turn Settings -> Storage into the active-account overview: unique physical
  usage, logical refetchable/protected/media usage, non-additive people/tag/
  category drill-downs, age/count/media limits, scoped overrides, cleanup and
  Compact. Clearly identify unavailable/unmeasured platform data and refresh/
  loading/error/progress states.
- Add Profile -> Local data using authorship-based usage, explicit person age/
  count/media settings and database/media/both purge entry points. Own authored
  usage is visible but protected. Separate content targeting the person from the
  primary per-person scope instead of mixing its byte totals.
- Add exact-tag storage controls in the tag browser/action surface. Expose the
  controlling global/scoped/default policy and selected limits honestly. Group
  labels, accepted-group rows and Alias-management storage actions are completed
  by 18 after shared aliasing lands.
- Link Cached Media directly from Storage and move its summary to real public
  stats. Show actual pinned/unpinned provenance/pin state, unique bytes, real
  access timestamp and scoped/item deletion. Rename “own uploads”; do not imply
  that pinning proves local authorship. Keep Swarm Settings network-focused and
  Node Status limited to diagnostics/linking to cache-limit details.
- Build common preview/confirmation components for tightening limits and purges:
  current/proposed settings, unique objects/counts, controlling scope, protected
  exclusions, multi-tag/shared-media effects, likely-immediate-refetch warnings,
  and relevant subscription controls. Cancel preserves old limit and content.
  Broad/all-cache and deliberate pinned-media actions receive proportionate
  destructive-action emphasis without type-ahead friction for ordinary cleanup.
- Report completed actions by logical content removed, reusable database space
  and actual disk reduction, including partial/unsupported outcomes. Compaction
  has progress and a temporary-space warning; no false equal-byte-shrink claim.
- Mark explicit over-limit content not kept where relevant and prevent automatic
  redraw loops. Purge may return via real refetch paths but must not masquerade
  as unfollow/block/unalias or guarantee that deleted history will reappear.
- Preserve stable reading geometry and current-content visibility during
  background cleanup. Navigation away must not falsely report running operations
  cancelled unless the public operation actually cancelled them.
- Localize all English/Czech copy using complete ICU/plural messages, use design
  tokens and accessible semantics/targets, and handle narrow/small-height layouts
  without overflow. Do not lock behind a byte editing field a flow whose initial
  preview cannot be met; disabled/nonfunctional controls are not delivery.

## Verification seams

Use public contract fakes/fake engine at Flutter provider/widget boundaries for
the overview, direct navigation, person/tag/category actions, each preview/cancel/
confirm/partial failure case, likely-refetch warnings, protected exclusions,
real-stat rendering, media pin/provenance labels and compaction states. Assert
rendered geometry for narrow/short screens and reading-anchor stability where
updates affect open content.

Run focused analysis/tests then the full Flutter suite; format only edited files.
Backend file-backed proof remains in 14–16 and real accepted-group coverage in 18.
Do not claim browser, accessibility-device, responsive-browser or actual disk
acceptance from widget tests alone.
