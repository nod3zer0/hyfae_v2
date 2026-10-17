# Object ratings + search-by-object (backlog)

Status: backlog (may implement in future — too large a change for the
benefit today, per the user's call on 2026-10-17). The design tree was
grilled to shared understanding before shelving; nothing below is
silently assumed, it is decided.

## The concept

The same objects (URLs, videos, images, memes) are shared by different
people. They deserve their own verdicts, and search should find every
share of one.

## Settled design (from the grilling rounds)

1. **One ratable-object concept, two key types inheriting from it**:
   a normalized-URL key (link objects) and a sha256 key (media
   objects). No hash↔URL upgrade pipeline in v1 — an object is
   whichever key it was born with. (imeta's `x` field already carries
   the sha256 for post-attached media.)
2. **Ratings**: a new `object_ratings` table keyed
   `(object_key, rater_pubkey)`, **quality-only single axis**,
   deliberately NOT wired into per-tag author-trust — an object
   verdict is about the asset, not a claim about any author's tag
   competence, and each sharer is a different author (wiring them in
   would let one good meme launder a bad actor's trust).
3. **Writes are explicit only**: a single quality slider that pops up
   under the media. Rating a post stays a verdict on the author's
   composition; conflating one tap into two verdicts was rejected.
4. **v1 surfaces**: post imeta media only. Bare-URL extraction from
   post text (the link-object case) and wiki/DM surfaces are follow-
   ups — the URL extractor doesn't exist yet.
5. **Search extension**: a new scope matching by object key — every
   held post carrying the hash/URL, with the object's aggregate
   rating. Rides the existing search.query shape.

## What graduated instead

Media-targeted flags (cw, reports, other labels on the media hash
itself) split off as the near-term piece — simple and powerful, the
verdict follows the object across sharers. That design lives in its
own grilling/spec (see the media-flags effort); this file keeps only
the rating/search half.

## The report-vs-rate note from the user

"Also when reporting we can add if we report only user or whole
media. Then blocks and other flags would apply across network" —
that cross-network propagation is the media-flags effort's core
idea, not this one's: ratings are quality verdicts (local,
reader-facing), flags are verdicts that must travel with the
object. Kept here as the boundary line between the two efforts.
