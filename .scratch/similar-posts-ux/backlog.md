# Similar-posts UX + editable recommender (backlog)

Status: backlog (may implement in future — "may just be noise for
now," the user's call on 2026-10-17). The design tree was grilled
to shared understanding before shelving; everything below is
decided, not assumed.

## The Pixiv moment: rate → similar posts appear

**Placement (Q1)**: the post detail screen's existing
`RelatedPostsRail` below the post — the rail responds to your
rating. Not an in-feed strip under the card (cards would become
stateful after rating), not a new modal sheet (competes with the
compass panel that already exists).

**The mechanism is honest, not cosmetic (Q7 = (a))**: rating a post
recomputes your per-tag trust in the author (the Compass's own
recomputation — ratings.AverageQualityForAuthorTag → applyTrust),
and the rail orders by per-tag trust, so the rating genuinely
re-orders the similar posts through the trust update. The rail
re-reads, re-orders smoothly, and scrolls into view after the
rating lands.

**Similarity signals (Q2 = (a)+(c))**: the related op's existing
definition — shared/aliased tag + trust-ordered — with, for media
posts, hash-sharing posts merged in (neutral score, not penalty).

## Other posts with this media

**Placement (Q3)**: below the post — a small rail of posts sharing
the attachment hash, or a "see more" button per the user's
preference; the media viewer was my recommendation but the user
chose the below-post rail. Form left to implementation: small rail
OR collapsed "see more" (the user offered both; Q6 recommended the
visible strip but the question was never answered — the first
implementer picks, recording the choice).

**One op, one rail (Q8i)**: the existing `related` op extends to
take the post's attachment hashes and merge hash-sharing posts into
one trust-ordered response — not a client-side merge of two ops.

**The hash index (Q8ii)**: a `notes_media(post_id, sha256)` table
populated on save + one backfill over stored raw events. It rides
media-flags ticket 01 (already that ticket's backfill concern;
ticket 02's batched exclusion and the object-ratings backlog's
search-by-object also consume it). **This UX effort therefore
depends on media-flags 01 being implemented first.**

## Editable recommender (code-level only)

**The user's clarification (Q5)**: editability means IN CODE — like
the feed builder's extension point, not a user-facing dials sheet.
The related op's ranking takes typed weight parameters with today's
ordering as defaults, structured so a future re-tune is a weight
edit, not a redesign (feed_builder.go's own extensibility contract:
"new pool axes plug in as new pool definitions plus quota weights,
not redesignes"). No frontend UI for the weights.

Note for the future implementer: the feed builder's own Quotas map
is wire-exposed but has no shipped UI either — that is the pattern
being inherited, deliberately.

## Related backlog entries

- Object ratings + search-by-object
  (`.scratch/object-ratings/backlog.md`) — the same grilling
  session's other half.
- Media flags (`.scratch/media-flags/`) — the prerequisite for the
  hash index this effort consumes.
