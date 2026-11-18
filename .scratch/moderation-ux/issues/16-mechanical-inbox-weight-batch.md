# 16: Mechanical — inbox ordering, weight display, batched feed pass (M1 + M3 + M8)

Type: task
Status: open
Design: grilling 2026-11-18, spec § Moderation hardening (no decisions —
fixed as written).
Audit: [.scratch/audits/2026-11-18-moderation.md](../../audits/2026-11-18-moderation.md) M1, M3, M8.

## Problem

Three small drifts/costs with no design questions:

1. **M1**: the person-flag inbox orders `created_at DESC` cap 30
   (`queries/person_labels.sql:38`) while moderation-ux ticket 03 settled
   "unresolved-first (no viewer vote yet), then most-trusted flagger". A
   burst of newer low-trust labels buries older unresolved ones.
2. **M3**: wire `FlaggerTrust` is the overall engine score, but the acting
   weight is the fused blend (overall/flag max → value shrink → domain
   blend). The roster carries both (ticket 06); the inbox and profile
   moderation tab show overall only — a flagger acting hard through the
   value axis with mediocre overall trust reads inconsistent.
3. **M8**: `moderateUntagged`/`detachOffTopic` call `FeedEffects` per note;
   each call runs `tallyLabels` → `wot.Rehydrate`. One engine rehydrate
   per candidate post per feed read (the fame sweep lesson: 210K
   rehydrations timed out), and each note's verdict reads a slightly
   different trust snapshot within one page. The batch seam
   (`tallyLabelsWith`, `postLabelsBatch`) exists; the media leg already
   batches per page.

## Changes

- **Inbox**: `personFlagInbox` orders unresolved-first, then flagger trust
  desc (the viewer-vote state is already computed per row). Add the
  per-row vote split from `flag_votes` ("3 agreed, 1 disagreed") — the
  data exists since subjective-logic ticket 14.
- **Weight display**: carry the per-label contribution `Weight` (already
  on `TrustedLabel`) into the inbox and profile moderation tab rows
  wherever a flag shows a number next to an effect.
- **Batched pass**: feed passes resolve one rehydrate + one exclusion load
  per page through the `tallyLabelsWith` seam (a batched `FeedEffects`
  entry point beside the media leg's per-page batch), verdicts identical
  to the per-note path.

## Edge cases to pin

- Inbox ordering is stable across page refreshes (tie-break: newest first
  within the unresolved/trusted groups).
- The batched verdict must be bitwise-equal to the per-note path on a
  fixture (one trust snapshot per page is the NEW, intended behavior —
  document the difference from today's per-note snapshots).
- Vote split counts only held votes; a viewer's own re-vote (latest wins)
  counts once.

## Verification

- Inbox: flood of low-trust labels does not evict older unresolved ones
  from the top; vote split renders.
- Feed read issues exactly one rehydrate; verdicts match the per-note
  path on a fixture; latency measured before/after in hyfsim.
- All existing inbox/feed tests pass with ordering updated, not re-pinned.
