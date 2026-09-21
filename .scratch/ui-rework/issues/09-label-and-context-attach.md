# 09: Label and context attach sheet

Type: task
Blocked by: 01, 02, 07, 08

The sketched label/context sheet: attach a label or context note to a
post/article, opened from content chrome. Penpot comment 3 makes the
context half text-span-anchored ("select text and add context to the part
of the text"), so this ticket consumes 07's anchor model. The labels half
connects to the moderation module's label machinery
(`moderation.postLabels`).

## Scope

- Sheet per sketch: label picker + context note composer.
- Text-span anchoring: selection flow (select text in article prose →
  `+ attach context` appears → sheet opens pre-anchored to the span),
  encoding 07's anchor model, submitted via `wiki.attachContext` (already
  wired in the frontend — extend if the anchor payload requires it).
- Label half: labels attached at whole-content level via the moderation
  module's op (`moderation.postLabels` / label events), distinct from
  moderation's report flow (ticket 06).
- Render anchored context notes in the article prose (ticket 04 renders
  highlights; this ticket renders the notes themselves — underline/mark
  styling and a way to open the note).

## Done when

Selecting text and attaching context creates a note that re-anchors
across revisions per 07's rules; labels attach at content level; notes
render inline; tokens from 01.
