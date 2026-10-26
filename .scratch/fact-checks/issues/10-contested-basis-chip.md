# 10: article-level "contested" chip for the resolve basis

Type: task
Status: open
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
