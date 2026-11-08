# 07: Escalation-tail leftovers — the Compass's loose ends and write-up friction

Type: grilling
Status: resolved

## Question

Absorbed from next-horizon issue 05 (escalation tail) — its blocker
(next-horizon 02, refinement tier) closes as superseded, so the ticket
is unblocked here.

The Compass (two-axis per-tag trust + escalation legs) landed with
loose ends the absorbed ticket's fact review found, plus one
philosophical question the vision left open. Each piece is a decision:

- **Merge-hint**: the quality > 0.3 → "already linked to article X,
  propose a merge?" hint does not exist (the vision's stated ask);
  decide whether it ships and where (the rating sheet? the post
  card?).
- **`wiki.seedFromPost`**: the backend op exists with no frontend call
  site — wire it (where?) or remove it.
- **Contestable/experiential marker**: "Add intent" exists in compose
  but pins nothing into the post model; decide whether the
  distinction becomes a first-class content marker (and therefore
  whether feed filters can treat them differently — rides with the
  degraded filtering verdict).
- **Write-up friction** (the philosophical piece): when the same
  ground is contested twice, does the UI nudge toward merging into one
  article, and who decides the canonical one?

## Owner decisions

- 2026-11-08, write-up friction: when Create from post is chosen for a root that
  already has candidate articles, show a gentle interstitial explaining that an
  article exists. Recommend contributing to an existing article while always
  permitting an independent article. Do not require semantic-overlap detection;
  use explicit shared-root attachments. Preserve direct-fork target-author merge
  acceptance and each reader's local view. No forced merge or global canonical
  winner across articles/forks.

- 2026-11-08, contestable/experiential marker: REJECTED. The owner judges a
  separate Claim/Personal experience/Unmarked content taxonomy unnecessary
  complexity. Tags already distinguish subject matter. Do not add a marker field,
  heuristic classifier, or content-class feed filtering. Quality remains valid
  for experiential posts: wording, provided images and the enjoyment or craft of
  the contribution can be rated just as usefulness/rigor can for a claim. Keep
  trust/rating affordances independent of such a class. The existing Add intent
  compass for a mentioned post is unrelated and remains unchanged.

## Answer

The owner confirmed the shared understanding on 2026-11-08:

- Reject the contestable/experiential content marker in full: no new field,
  heuristic, badge, content-class filtering, or differentiated scrutiny rules.
  Tags supply subject distinction. Quality may judge wording, images, enjoyment
  or craft of experiential posts just as it may judge a factual contribution;
  the existing mentioned-post intent Compass is unrelated and unchanged.
- Add only a gentle same-root contribution nudge. Creating from a post with
  existing candidate articles must recommend contributing to one while always
  allowing an independent article. Do not add semantic-overlap detection,
  independently rooted merges, a forced merge, or a global canonical winner.
  Preserve direct-fork lineage, target-author merge acceptance, and local views.
- Merge hints and `wiki.seedFromPost` remain resolved by post-improve-flow; this
  ticket does not reopen them.

Delivery is
[post-improve-flow ticket 07](../../post-improve-flow/issues/07-existing-article-contribution-nudge.md),
including removal of the stale claim/moment proposal from the product UI
principles.

## Comments

- 2026-10-30: the Improve-routing pieces moved. "Merge-hint when a
  linked article exists" and "wiki.seedFromPost: wire or delete" are
  answered inside the post-improve-flow redesign
  (`.scratch/post-improve-flow/issues/01-improve-sheet-design.md`):
  Improve opens the context arena (so the hint question becomes the
  sheet itself), and seedFromPost is the attach-mine prefill - wired.
  This ticket keeps the contestable/experiential marker and the
  write-up-friction question.
