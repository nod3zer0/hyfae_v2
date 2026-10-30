# 07: Escalation-tail leftovers — the Compass's loose ends and write-up friction

Type: grilling
Status: open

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

## Comments

- 2026-10-30: the Improve-routing pieces moved. "Merge-hint when a
  linked article exists" and "wiki.seedFromPost: wire or delete" are
  answered inside the post-improve-flow redesign
  (`.scratch/post-improve-flow/issues/01-improve-sheet-design.md`):
  Improve opens the context arena (so the hint question becomes the
  sheet itself), and seedFromPost is the attach-mine prefill - wired.
  This ticket keeps the contestable/experiential marker and the
  write-up-friction question.
