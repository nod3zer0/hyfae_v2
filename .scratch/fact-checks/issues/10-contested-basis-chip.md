# 10: article-level "contested" chip for the resolve basis

Type: task
Status: resolved 2026-11-07
Blocked by: 09 (done); lands after subjective-logic ticket 07

Subjective-logic ticket 07 ([../../subjective-logic/issues/07-wiki-synthesis-fusion.md])
re-shaped `wiki.resolveCurrent`'s basis vocabulary: the fused
endorsement ladder now returns "trusted-endorsement" | "contested" |
"newest" (the raw-net "global-endorsement" fallback is retired), and
`ResolveCurrentResponse` gains `contestedWith` — the rival revision
when the basis is "contested".

Frontend follow-on, on the article screen:

- Render the "contested" basis as its own chip/caption alongside the
  resolved revision ("sources you trust disagree between these two
  revisions") — `wiki_article_screen.dart`'s `basisCaptionFor` switch
  currently falls through to null for it, so the state is silently
  invisible, and invisibility is exactly the pre-ticket-07 behavior
  the ticket exists to kill.
- The chip links to (or diff-chips against) `contestedWith` when it
  is non-null, the same affordance the changed-since-read badge uses.
- `wikiresolvecurrent` pin behavior (wiki_my_version_provider.dart)
  is untouched — a pin overrides resolution, not the reverse.

L10n: one new caption string (both locales — see .scratch/i18n).
Design doctrine applies (badge = token chip, no raw colors).

## Resolution (2026-11-07)

`WikiArticleState` now decodes `contestedWith` as the complete revision the
backend already sends, rather than requiring another fetch. The nullable
`copyWith` field can be cleared explicitly, so a later non-contested answer
cannot leave a stale rival attached. Existing pin behavior is unchanged: a
pin still skips `resolveCurrent` entirely.

The article stats surface now has a token-styled contested caption. When the
rival is present and distinct, its existing "Compare revisions" action opens
`WikiDiffScreen` with the resolved revision on one side and the rival on the
other. A contested response without a rival keeps the informative caption but
has no active comparison action. English and Czech captions were added; the
comparison action reuses its existing localized string.

Verification: before implementation, both new widget tests failed because the
caption was absent. The focused article, provider, localization, design-token,
and theme-contrast suites then passed (90 tests), as did the full Flutter suite
(735 tests). Provider tests cover the complete rival payload, explicit stale-
rival clearing, and the existing pinned-resolution behavior. Analyzer reported
only the existing non-fatal flow-control style info in
`wiki_providers_test.dart:933`.

No browser or rendered screenshot gate was run in this environment. Visual
appearance, overflow, responsive layout, and tap-target geometry therefore
remain unmeasured; the widget tests verify state, copy, the no-rival case, and
actual diff navigation/content only.
