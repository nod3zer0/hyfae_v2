# Wiki reading experience

Status: **in implementation.**

Backlog item 1 from the feature-gap discussion (`.scratch/feature-gap-analysis/discussion.md`),
settled in the grilling session (rounds 1-3, Q3/Q13/Q15).

## Problem

1. **Forward wikilinks don't render as links.** `preprocessWikilinks` (the
   `[[Title]]` → markdown-link rewrite) has exactly one production call site:
   the editor *preview*. The reading path (`_markedContent` →
   `WikiHighlightedProse` → `MarkdownBody`) never applies it, so published
   articles display literal `[[Target Article]]` text with no href —
   `onTapLink` never fires. Backlinks work because their query does textual
   d-tag matching at storage level, independent of this pipeline.
2. **External links in articles are dead on tap.** `onTapLink` handles only
   `wiki://` hrefs; no `url_launcher` in the wiki module.
3. **Bare-title wikilinks are collision-prone.** `[[Title]]` resolves by
   normalized slug alone; in the multiverse model many authors may hold an
   article under the same title, and nothing at authoring time helps pick
   the intended target.

## Decisions (settled with the user)

- Render-path fix: `preprocessWikilinks` runs in the reading path
  (`_markedContent`), alongside the dispute-span merging (disjoint syntaxes,
  order-safe). Revision-history diffs keep raw `[[...]]` — diffs should show
  the source text as typed.
- External links open in the browser via `url_launcher`.
- Collision-safe link identity is the **nostr event id of a revision** of the
  target article (globally unique, self-verifying on peer fetch via
  `RawEvent`, survives retitle; resolves to the article's *latest* revision
  local-first: id → (author, dTag) → latest). Not backward-compatible-only
  syntax — the app is unreleased, syntax is free choice. Picked completions
  insert `[[Title@<revisionId>]]`.
- Hand-typed bare `[[Title]]` links stay valid; tapping an ambiguous one opens
  the by-d-tag search screen (the multiverse's disambiguation flow).
- Editor autocomplete: while typing inside `[[ ]]`, query locally-held
  articles by title substring; each row shows author + snippet; tapping
  inserts the completion with the `@id` suffix.
- Hover (desktop) / long-press (touch) over a wikilink shows the target's
  first paragraph — local query only, no network fetch.

## Tickets

- `issues/01-render-path-and-external-links.md` — the render fix + external
  link navigation (bug-scale).
- `issues/02-event-id-wikilinks.md` — `[[Title@id]]` syntax, `wiki://<id>`
  hrefs, tap resolution (local id lookup → search fallback), link-validation
  helper shared with autocomplete.
- `issues/03-editor-autocomplete.md` — the `[[` autocomplete overlay with
  author + snippet rows and completion insertion.
- `issues/04-link-preview.md` — hover/long-press snippet of the target's
  first paragraph.

Out of scope here (settled for later backlog items): edit-as-new-edition,
kind:5 delete, block tiers, report-profile labels.
