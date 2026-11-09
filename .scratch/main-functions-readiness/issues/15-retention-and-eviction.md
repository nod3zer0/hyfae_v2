# 15: Composite retention and anti-churn eviction

Type: task
Status: implemented
Blocked by: 14
Follow-up integration: 18

## Contract

Implement ticket 13 decisions 1–3, 6, 8, 10–15 and 17. Existing defaults remain
100 unique items per followed author, 200 per subscribed tag, no implicit age
cutoff, and 2 GiB of evictable unpinned media. Database content has age/count
controls, not a byte-ceiling claim. This task replaces ad-hoc per-loop cleanup
with the approved shared policy while preserving protected data.

## Deliverable

- Extend persisted public retention configuration for global and explicit person/
  exact-tag scope maximum authored age, unique-item count and evictable-media
  byte caps. Preserve meaningful zero, removal/inherit semantics and existing
  defaults. Settings edits below current use must provide the preview/plan needed
  by ticket 17, require confirmation before initial cleanup and leave both old
  policy/content unchanged on cancel.
- Exclude protected content from cache budget consumption and deletion: own
  authored history/annotations, curated choices/evidence, read/navigation state,
  needed dependency roots and pinned media. Foreign root deletion must follow 16;
  this task must not accidentally cascade protected annotations away.
- Calculate age from signed/authored time, item counts from unique logical event/
  record IDs, and media caps from unique evictable payload/files as defined in 14.
  Derived rows, WAL/index pages and pinned/protected usage are reported, not
  fake-converted into cache counts. Media keeps independent LRU/byte behavior.
- For age/count, global rules apply where no applicable explicit scope exists.
  Any explicitly configured admitting person/tag scope retains an object despite
  another scope/default being stricter (least restrictive explicit choice). Track
  controlling scope/status for previews and diagnostics. Accepted-group matching
  is integrated by 18 without changing literal-tag behavior here.
- Evict in the confirmed order: orphan/unreferenced/rebuildable, least-recently-
  used outside active interest, older inactive/rare scopes, then old active
  content. Do not choose newest active-subscription-window objects while colder
  eligible candidates exist. Resolve scopes as a set so one physical object is
  selected/removed/reported once.
- Apply media admission/eviction before retaining new content. When no sensible
  eligible eviction can make room, retain-skip the incoming object and emit a
  typed cache-limit diagnostic instead of immediately deleting it. Oversized
  media must still support transient download-to-view without durable caching.
- Make age/over-limit background ingestion skip durable retention without
  installing a moderation block or tombstone. Explicit retrieval can expose a
  bounded transient result marked not-kept; redraw/re-render cannot reissue an
  endless want/fetch/store loop. Never silently widen the configured age/count.
- Make active-interest/refetch-likelihood signals available at the backend
  enforcement seam instead of relying on an occasional flat Flutter tag list.
  Subscriptions and explicit wants still behave as elsewhere; this policy does
  not promise old history automatically returns after eviction.
- Schedule required age/count passes and automatic media enforcement without
  destructive cleanup for unrelated settings. Visible held content must not
  abruptly disappear solely to reconcile an estimate.

## Verification

Public-boundary tests must use independent fixtures and time/clock control for:
authored-vs-download age, zero/inherit/global/scoped settings, 100/200/2-GiB
defaults, unique multi-tag counting, least-restrictive explicit scopes, protected
records not consuming budget, newest-active avoidance, each eviction tier,
pre-admission make-room, oversized/transient reads, no refetch/delete loops,
orphan expiry and cache-limit diagnostics.

Run real file-backed cases where admission/actual bytes intersect with 14,
concurrent/race checks around ingestion and cleanup, and affected Go suites with
output to files. UI initial-preview confirmation is verified in 17. Do not claim
accepted-group behavior until 18's integration tests run.
