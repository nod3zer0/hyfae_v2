# 01: Render-path wikilink fix + external link navigation

Status: done (2026-11-07)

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

## Verification (2026-11-07)

The production reading path preprocesses wikilinks, publishes external HTTP(S)
links through `openExternalLink`, and renders revision-diff hunks as literal
source text rather than processed Markdown.

Added the two missing end-to-end unit/widget checks:

- `wiki_article_wikilinks_test.dart` taps an HTTPS link rendered by the real
  `WikiArticleScreen`; a recording `UrlLauncherPlatform` observes the exact URL
  through the real `openExternalLink` callback. The two platform-interface
  packages are now explicit dev dependencies.
- `wiki_diff_screen_test.dart` pumps the actual `WikiDiffScreen` with changed
  wikilink targets and finds both raw `[[Original Article]]` and
  `[[Proposed Article]]` strings.

All eight tests in the two files passed, as did `flutter test`.
`flutter analyze lib test integration_test --no-fatal-infos` exited 0 with the
same four pre-existing infos in `hyfae_bindings.dart` and
`secret_store_io_test.dart`.

The recording fake proves dispatch to the launcher API; it does not claim that
an OS browser window was manually inspected. No production behavior change was
needed for this closure.
