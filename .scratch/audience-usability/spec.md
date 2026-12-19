# Reader, artist, and friend-circle usability

Status: reader, artist, place, and discussion slices implemented 2026-12-19;
custom friend-circle membership remains queued

## Small, independently useful improvements

- Place discovery: an explicit composer action adds a place as an ordinary
  topic tag, and tag/place feeds offer a media-only switch. No GPS coordinate
  or verified-location claim is emitted.
- Media browse: an explicit media-only view over held posts, never a claim that
  remote content was exhaustively searched.
- Artist identity: standard kind-0 `about` and `website`, plus an authored
  profile showcase. No new social identity or global reputation field.
- Discussion discovery: locally observed active threads and mid-thread reply
  notifications. Root-post notifications do not substitute for a direct reply.
- Share notifications: notify a target author on quote/repost ingest, without
  duplicating notifications or notifying the actor.
- Friend circles: an owner-local author lens over visible posts. It is not a
  private group and never broadcasts membership in relay queries.

## Boundaries

Private group posting remains parked under `.scratch/privacy-groups/`.
Place tags are conventions, not verified geolocation. Local trending and thread
activity remain scoped to what this node holds. Contribution to availability
never changes content Quality, Agreement, or moderation standing.

## Verification

Each slice gets behavior-focused engine and widget tests, localization for
user-facing copy, and a narrow real-renderer screenshot for new layouts.
