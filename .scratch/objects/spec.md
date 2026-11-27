# Objects: links and media as addressable, subscribable things

Grilled and settled 2026-11-27. Trust stays tag-based; objects are a
parallel reference index over held posts.

## Identity

- **Links**: extracted at compose time, stamped as `r` tags on the kind:1
  note (mirrors `t` tags). Absolute `http(s)://` URLs only — no bare-domain
  autolink (false positives are worse than misses; block/subscribe state
  attaches to objects).
- **URL normalization** (light, deterministic): lowercase scheme+host, strip
  default port (80/443), strip trailing slash on empty path. Path and query
  otherwise untouched. No tracker-param stripping.
- **Media**: imeta SHA256 already on the wire (`network/note.go`
  `MediaAttachment.SHA256`). Any cached media is hash-addressable — the
  media plane verifies fetched bytes against the declared hash, so once
  anyone has the bytes the object exists. Hashed attachments only; a
  URL-served image nobody has fetched is a plain link object until then.
- **No backfill**: pre-feature posts carry URLs only as body text; they
  contribute nothing to the census. Accepted (48h trending window makes
  old posts near-irrelevant anyway).

## Trust: extends to objects, not replaced by them

- Public labels: existing label machinery; sha256 is already a label key;
  labels gain a URL reference kind.
- Blocks: device-local blocked-objects map, mirroring blocked tags —
  strikes census rows, shadows subscribed feeds.
- Post-level verdicts unchanged.

## Census + trends

- Backend census over held notes, 48h recency window, busiest first,
  blocked struck — same shape as `post.trendingTags`. Counts links (`r`
  tags) and media hashes (imeta) per held post.
- Feed shows inline trend cards (like the tag activity cards): link cards
  carry the fetched preview; media cards carry a thumbnail from the media
  plane.

## Subscriptions

- Identical treatment to tags: backend retention interests with new kinds
  `url` and `media-hash`, own feed tab per subscription, retention
  prioritization, Home union accepts the new kinds.

## Search

- Posts searchable by URL substring/host. No hash-prefix search; the
  "more in network" sheet is the image entry point.

## Surfaces

- **Objects** drawer section (like Saved/Tags): census busiest-first,
  subscribed rows leading, per-row subscribe toggle, blocked struck; tap
  opens the object's feed slice.
- **More in network**: explicit chip on cards carrying objects, plus an
  action inside the image viewer; pushes the object's feed slice (the
  tag-tap pattern).

## Previews

- Backend module fetches OG metadata (title, description, og:image) for
  link objects, automatically at render time; one cache entry per
  normalized URL, LRU-capped, plain GET (no cookies, no JS), short
  timeout. Link objects only — media thumbnails come from the media plane.
- Fetching is an accepted posture change (owner decision, grilling Q11/Q12).
