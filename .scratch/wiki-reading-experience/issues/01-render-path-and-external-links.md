# 01: Render-path wikilink fix + external link navigation

Status: claimed

## Problem
Published articles render literal `[[Target Article]]` — `preprocessWikilinks`
is only called in the editor preview, never in the reading path. And
`onTapLink` handles only `wiki://` hrefs, so external links do nothing.

## Work
- Run `preprocessWikilinks` in the article reading path (in `_markedContent`
  beside the dispute-span merge; the two rewrites touch disjoint syntaxes).
- Revision-history diffs keep raw `[[...]]`.
- External links open via `url_launcher` from the same `onTapLink` that
  handles wiki links.
- Test: rendered article content contains a `wiki://` href for a `[[...]]`
  source; external href dispatches to url_launcher.

## Acceptance
- A published article with `[[Some Article]]` shows a tappable link, not
  literal brackets.
- A regular `https://...` link in an article opens the browser.
- The revision-diff view still shows the raw `[[...]]` text.
