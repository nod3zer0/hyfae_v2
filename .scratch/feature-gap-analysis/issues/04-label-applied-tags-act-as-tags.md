# 04: Label-applied tags act as tags — feed/search parity for community tags

Type: task
Status: open (design question named below)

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

## Open (backend half)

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
