# 03: Editor autocomplete for `[[`

Status: claimed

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
