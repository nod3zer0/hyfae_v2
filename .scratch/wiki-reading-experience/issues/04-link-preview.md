# 04: Wikilink hover / long-press snippet

Status: resolved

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

## Comments

Resolved as part of backlog item 1 (wiki reading experience). The
preview stack lives in `frontend/lib/modules/wiki/widgets/`:

- `wiki_link_preview.dart` — `WikilinkPreviewData/Card` and
  `WikilinkLabel`, the rendered link label. The label is deliberately a
  plain widget (MouseRegion + Listener over Text), not a TextSpan with
  a recognizer: flutter_markdown_plus rebuilds every Text/RichText
  child's span during its inline merge (keeping only text, recognizer,
  style), which strips `TextSpan.onEnter`; a recognizer-based
  long-press would also lose the gesture arena to the surrounding
  SelectionArea. Non-Text widgets pass through the merge untouched (the
  same path images take). Touch long-press is a `Timer` at
  `kLongPressTimeout` armed on pointer-down (fake-clock driven, so it
  works in widget tests); the release that ends a peek doesn't navigate.
- `wiki_highlighted_prose.dart` — a custom `'a'` element builder returns
  the labels; preview state is a `ValueNotifier` (not setState) so the
  card's appearance never rebuilds MarkdownBody (rebuilding recreates
  every label's MouseRegion and the mouse tracker re-fires onEnter — a
  peek/rebuild/peek loop). The card is `IgnorePointer` inside a
  `TapRegion` — it must not sit in the hit-test path over its own label
  (that also looped), while tap-outside-anywhere dismisses.
- Resolution (article screen, `_resolveWikilinkPreview`): id links via
  `wiki.get`'s revision, slug links via the newest locally-held revision
  from `wiki.byDTag` — local queries only, matching the acceptance
  constraint.

Trade-off recorded: each link label is its own inline run in the
paragraph's Wrap, so a long label wraps within itself rather than
flowing with the surrounding sentence; nested emphasis inside a link
label is flattened (rare — the builder API hands back the whole element).
Tests: hover peek/no-navigation/hide-on-exit and long-press peek with
trailing-tap suppression in `frontend/test/wiki_article_wikilinks_test.dart`.
Full suite 357 green, analyze at the 8-info baseline.
