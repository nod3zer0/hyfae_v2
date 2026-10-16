# 03: Editor autocomplete for `[[`

Status: resolved

## Problem
No authoring-time help picking the intended wikilink target; bare titles
collide.

## Work
- While the caret is inside a `[[...]]` span in the editor's markdown field,
  show an autocomplete overlay listing locally-held articles matching the
  typed text (title substring; match label or slug).
- Each row: article title, author (shortened pubkey or profile name), first
  ~80 chars of content as a snippet.
- Tapping a row replaces the whole `[[...]]` span with
  `[[Title@<revisionId>]]` (the revision id of that article's newest
  locally-held revision).
- Data source: existing wiki providers (list-by-dTag/search surface over the
  local store); no wire changes.

## Acceptance
- Typing `[[so` surfaces articles whose title contains "so".
- Tap inserts the `@id` form and the caret lands after `]]`.
- Typing inside the brackets but dismissing leaves the raw text untouched.

## Comments

Resolved as part of backlog item 1 (wiki reading experience). The span
detection is `activeWikilinkAt(text, caret)` in
`frontend/lib/shared/utils/wikilink_parser.dart` (handles unterminated
spans at end of text; an `@hex` tail is committed text, not query).
The overlay is `WikilinkAutocompleteOverlay` in
`frontend/lib/modules/wiki/widgets/wiki_wikilink_autocomplete.dart`,
wired in `wiki_edit_screen.dart`: a controller listener shows the overlay
immediately, debounces the `wiki.search` query 250ms, and re-checks the
span is still active before applying results; `_applyWikilinkSuggestion`
replaces the span via `text.replaceRange` with the `[[Title@id]]`
completion, caret at end. Snippet rule (first non-heading line, 120
chars) shared with the link preview via `wikilinkContentSnippet`.
Tests: `frontend/test/wiki_edit_autocomplete_test.dart` (3) and the
`activeWikilinkAt` group in `wikilink_parser_test.dart`. Full suite 357
green, analyze at the 8-info baseline.

## Open

- Local-only deviation (from code review): the ticket said "local store,
  no wire changes", but the reused `wiki.search` op fans network queries
  via the backend's `widenThinSearch` when local results are empty
  (backend/pkg/v3/modules/wiki/wiki.go:796 — ticket 20's routing design,
  which the search screen already depends on). Autocomplete typing can
  therefore trigger relay queries and ingest foreign revisions. Recorded
  rather than fixed: capping the op to local-only would fork the search
  surface; if autocomplete should be strictly local, the fix is a
  local-only variant or a flag on the op — decision pending.

Deviation kept (user decision, 2nd round): the `wiki.search` op stays as
the autocomplete's data source, network widening included — same op as
the search screen, the widening is arguably a feature for autocomplete
(suggests articles the node doesn't hold yet), and the query is
debounced. Closed as a deliberate deviation, no fix.
