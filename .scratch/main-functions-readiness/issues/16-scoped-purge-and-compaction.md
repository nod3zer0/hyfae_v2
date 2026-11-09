# 16: Scoped cache purge and measured compaction

Type: task
Status: implemented
Blocked by: 14
Follow-up integration: 18

## Contract

Implement ticket 13 decisions 1, 3–7, 9–10, 16–19. Generic purge is active-
account, local-only whole-object removal—not the blocked-tag tombstone path,
moderation, unaliasing or remote deletion.

## Deliverable

- Add manifest-backed public preview and execute operations for person, exact
  tag, timeline, wiki, foreign social/trust evidence, media, individual media
  and all refetchable cache. Previews recheck the active account and selected
  scope, deduplicate unique logical/physical objects, and return protected
  exclusions, multi-tag/shared-media effects and interest-based likely-refetch
  signals without guaranteeing rediscovery.
- Person purge follows authorship only. A foreign Bob annotation about Alice is
  Bob's bucket. Own records/annotations, settings/read/navigation/curated state,
  accepted/dismissed alias evidence and explicitly pinned media remain protected
  unless separately and deliberately accounted for by their own controls. No
  endpoint accepts an arbitrary account directory or cross-account purge request.
- Delete complete matching signed/logical objects, never detach one tag from a
  cached event. One multi-tag object can disappear from all applicable local
  views. Bulk purge does not modify follows, subscriptions, blocks, accepted
  groups or public events and must not prevent explicit or automatic refetch.
- Apply one coherent annotation policy across actual FK/cascade differences.
  Foreign annotations entering the bounded orphan model remain subject to
  expiry/eviction, never display as proof of held/verified roots and cannot
  masquerade as complete per-tag trust evidence. Selected annotation/category/
  author purges remove their own scope. Own/protected annotations and needed
  dependency roots survive a foreign root purge.
- Separate newly orphaned media from blobs/chunks still referenced elsewhere.
  Person/tag/content cleanup can reclaim newly unreferenced eligible material;
  only dedicated media/item cleanup may explicitly include shared unpinned media.
  Deliberate pinned-media deletion/unpin requires an explicit targeted choice;
  broad cache purge cannot bypass that protection. Shared chunks survive valid
  remaining manifests/references.
- Return measured results: unique objects/items removed, logical content bytes,
  media bytes, database pages newly reusable, and before/after physical usage for
  DB/main/index/WAL/SHM/temp/media/chunks where supported. Deleting an absent
  object twice cannot increment results twice. Partial errors are reported by
  scope, never flattened into a fully successful all-purge claim.
- Add a separate public Compact database operation with honest progress/support
  state and working-space requirements. Measure physical files before/after and
  preserve or safely checkpoint WAL without losing committed data. Never compact
  automatically after every purge or report nominal logical bytes as file shrink.
- Ensure continued subscriptions/backfill and automatic media precache can
  repopulate purged data but do not make purge look broken through a guaranteed
  instant refill claim. Zero-held authors may still require explicit retrieval.

## Verification

Use public operations plus real temporary file-backed databases/media/chunks for
multi-tag and shared-media dedup, author-vs-target isolation, all protected
classes, orphan/protected-annotation survival, repeated/parallel purge idem-
potency, no moderation/network-control side effects, partial failures, exact
reusable-page accounting and WAL-safe actual compaction savings. Prove ordinary
refetch is allowed while distinguishing guaranteed and non-guaranteed rediscovery.

Test filesystem permission/disk-full and unsupported platform paths honestly;
never put key/account or private content payloads into logs/results. Run affected
Go/race suites with direct output files. End-to-end purge UX belongs to 17 and
accepted-group previews/execution to 18.
