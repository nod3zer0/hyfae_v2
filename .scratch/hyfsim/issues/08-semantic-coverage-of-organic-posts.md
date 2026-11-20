# 08 — Semantic coverage for organically generated posts

Status: open
Type: task
Blocked by: 05, 07

## Problem

The overnight reports' perspective, claim and collateral-damage metrics only
cover scenario-seeded posts:

- baseline: **3 labeled scenario posts**, **1,314 other observed feed entries**
  unannotated;
- relay: **47 labeled scenario posts**, **1,501 other observed entries**
  unannotated.

The report correctly excludes those organic entries from topic and claim
calculations instead of trusting persona self-classification. That honesty
means the current morning report cannot support conclusions about whole-feed
semantic behavior, echo chambers or moderation of organic claims.

Evidence: `../overnight-results-2026-11-11.md`.

## Goal

Produce reviewed topic/stance/claim labels for organically generated posts
and regenerate both reports so their semantic metrics cover the actual
conversation, not only scenario seeds.

## Change

1. Export the organic-post catalog from both overnight run directories with
   the existing `hyfsim annotations <rundir> --out FILE` path.
2. Review the catalog offline using an annotator that is independent of the
   personas being classified. Record the annotator identity, rubric and model
   or human procedure in the sidecar; persona-authored self-classification
   remains forbidden.
3. Produce version-1 `annotations.json` sidecars whose topic, stance and
   claim IDs validate against each run's scenario registries.
4. Regenerate the reports through the documented regeneration path. The
   original report and metrics files must not be replaced; timestamped
   regenerated pairs and `reports.jsonl` must record the generator version.
5. Preserve duplicate occurrences as separate observations. Repetition
   analysis belongs to ticket 08; this ticket must not deduplicate entries to
   make coverage look broader.
6. If an entry is genuinely unclassifiable, record that explicitly rather
   than assigning it to a default topic.

## Acceptance criteria

1. Both regenerated reports state their reviewed organic coverage as a count
   and share of observed entries, separately for baseline and relay.
2. The unannotated count in each report drops to zero or to explicitly
   recorded unclassifiable entries; no silent default label is used.
3. The sidecar records annotator identity and rubric, and no persona is the
   annotator of its own output.
4. Regeneration leaves the original `report.md`, `metrics.json` and
   `reports.jsonl` intact and creates a timestamped regenerated pair.
5. The semantic sections clearly distinguish scenario-seeded, reviewed
   organic and unclassifiable provenance.

## Out of scope

- Changing feed ranking or moderation behavior.
- Treating cross-persona repetition as an annotation failure.
- Inferring a claim label from the persona's stated intention alone.

## Progress 2026-11-21

- The morning labeling pass prompt landed:
  `.scratch/hyfsim/overnight-campaign-labeling-prompt.md` (per-post
  topic/stance/claim/near-duplicate labels over the campaign run's
  organic posts, output as `organic-labels.json`, then re-compare).
- Open: the pass itself runs the morning after the campaign run.
