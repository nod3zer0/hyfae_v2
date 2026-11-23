# 04: Label-applied tags act as tags — feed/search parity for community tags

Type: task
Status: resolved (feed + census union landed; search and vote surface still open)

## Question

Live report: suggested/community tags "don't act as tags — you cannot
vote on them, search them, click on them; basically just a label. But
an applied tag should act as any other tag."

## Shipped (frontend half)

The community chip's tap now opens the tag slice through the host's
`onTapTag` exactly like a plain tag chip, and the long-press carries
the same block fast path (the provenance snackbar is retired; it moves
to the tag slice's surface). Pinned by `community_tags_test.dart`
("community chips are distinct and navigate like tags").

## Landed (2026-11-21, backend half)

The tag feed and the census union label-applied tags with literal
note_tags rows, behind an optional seam:

- `moderation.HeldNotesWithAnnotationTags(ctx, tags)` — every held post
  carrying a standing `annotation:tag/<name>` label for the set
  (`idx_post_labels_value` backs the by-value lookup; `ListAllPostLabels`
  shaped the read).
- `post` discovers the seam the same way it discovers
  `communityTagProvider` (`annotationTagSource`), unions the labeled
  posts into the tag branch BEFORE the cursor/detach/order/cap passes,
  and merges `CountAnnotationTagPosts` into the census (per-value
  distinct-post counts; alias-member rows absorb the count, missing
  rows get appended).
- Pinned by `annotation_tag_feed_test.go`: feed includes, census
  counts, the cursor pages a labeled post, other tags stay clean.
- Distrust gating stays a rendering/read-side concern: the census
  counts all standing labels, and the trust-weighted render is the
  same engine pass that weighs `CommunityTagContributors`.

## Still open

- **Search parity**: the full-text index covers content, not labels.
- **Vote surface** on the tag slice's view of the applied tag.
- The apply-tally bug on main (ticket 02's comment) still governs what
  renders trust-weighted.

## Superseded design question

A community tag is an `annotation:tag/<name>` e-targeted label
(moderation's store), NOT a `note_tags` row. So the tag feed
(`notesByTagSet`), `tagCounts`, and the search index — all keyed on
note_tags — cannot see it: the clickable chip opens a slice that
assembles only from literal tag rows.

Making the reads include label-applied tags needs an inclusion policy
decided first:

- **Any standing label?** Anyone labeling a post drags it into the
  tag's feed — one stray or hostile labeler becomes a feed-poisoning
  vector.
- **Trust-gated?** Only labels whose labeler carries trust evidence
  count (the `CommunityTagContributors` strongest-contributor logic
  already computes exactly this per page) — but it rides the
  apply-tally machinery, which is broken on main (see
  main-functions-readiness ticket 02's 2026-11-21 comment).

The vote surface ("you cannot vote on them") belongs on the tag
slice's own view of the community tag: who applied it, and the
agree/disagree the flag prompts already model.

Sequence: fix the apply-tally bug first, then decide inclusion, then
wire `notesByTagSet` + `tagCounts` + search.
