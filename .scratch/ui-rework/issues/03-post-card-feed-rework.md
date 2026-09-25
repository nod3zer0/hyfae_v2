# 03: Post card feed rework

Type: task
Status: resolved
Blocked by: 01, 02

First vertical slice after the foundations (01, 02). The sketched feed is a
post-card list with a chrome distinct from the current design: a top search
row (search + magnifier action + placeholder-like chip row), an `+`
action for the feed filter (ticket 05) and compose, per-card tag rows and
media, and a bottom navigation suggesting more destinations than the
current 5-destination shell.

## Scope

- Rebuild the feed surface from the sketch: card layout, tag chips per
  post, media rendering, search entry row, `+` entry points.
- Per the map's decisions, the sketch is authority for covered surfaces
  and twitter+wiki may integrate more deeply — the feed's cards should be
  content-generic (post, wiki article teaser) rather than twitter-only, but
  do not force-module-merge here; keep `TwitterPostCard`'s data flow, restyle
  and generalize its presentation.
- Keep the 5-destination shell underneath (Q2): the sketched bottom nav
  with more items is read as in-scope-surface chrome, not a mandate to
  redesign the shell's destination set. If the sketch's nav items can't map
  onto the 5 destinations, record the mismatch in the map's Fog rather than
  silently redesigning the shell.
- Whether the feed consolidates onto the dead-but-declared `wiki.feed` op
  or extends the twitter feed controller is a question inside this ticket
  (see map Fog).

## Done when

The feed renders post cards with tags/media per the sketch, search row
present, filter entry point wired to 05's widget, tokens from 01, provider
pattern from 02.

## Answer

Resolved 2026-09-25.

**Chrome rebuilt per sketch:** `TwitterFeedScreen` rewritten — the tab
strip is gone, replaced by a pinned `SliverAppBar` (title + search
action routing into the wiki Discover search surface, the only content
search op the backend exposes) and a horizontal tag rail (All / Friends /
pinned tags + join-universe action). Feed-filter FAB (`tune`) added as
the hook ticket 05's dial sheet plugs into; compose FAB retained.
Backfill-on-scroll logic preserved for tag slices.

**Cards are content-generic now:** `TwitterPostCard` restyled onto the
token layer (same data flow, same compass/rating behavior, per the map's
out-of-scope decision on the compass); new
`WikiArticleTeaserCard` renders wiki-article teasers inline — light by
design (invitation to read; rating lives on the article screen). Teasers
come from a new `wikiTeaserProvider` (wiki.trending, newest-per-article
dedupe, separate from wikiTrendingProvider so feed and Discover don't
clobber each other) and interleave above posts on the All slice — the
twitter+wiki integration the map names. Future: interleave by rank once
ticket 05's filter defines one, instead of teasers-first.

**Feed op question settled:** `wiki.feed` is `ListByTag` (an article
listing by tag, wiki.go handleFeed), not a unified feed op — the twitter
feed controller remains the feed's engine; `wiki.feed` stays for
tag-scoped article listings. Recorded in map fog resolution.

**Shell:** 5-destination shell untouched — the sketched bottom nav's
items mapped cleanly onto All/Friends/pinned-chips chrome, no mismatch
to record.

Verification: `flutter analyze` — 10 issues, all pre-existing; debug
APK builds.
