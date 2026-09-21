# 03: Post card feed rework

Type: task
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
