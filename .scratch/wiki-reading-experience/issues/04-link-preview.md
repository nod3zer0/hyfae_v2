# 04: Wikilink hover / long-press snippet

Status: claimed

## Problem
Nothing previews where a wikilink goes before committing to the tap.

## Work
- Desktop hover over a rendered wikilink and long-press on touch show a
  tooltip/popup with the target's title and first paragraph.
- Local query only (resolve id → revision → snippet; slug → newest local
  match). No network fetch, no hover-induced fetching.
- Dismiss on exit / tap elsewhere.

## Acceptance
- Hovering a `wiki://` link shows a snippet card near the cursor without
  navigating.
- Long-press on touch does the same.
