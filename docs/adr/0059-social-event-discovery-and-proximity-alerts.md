# Social event discovery and proximity alerts

Date: 2026-12-20
Status: accepted

## Context

Calendar events were held and searchable but did not consistently enter the
reader's ordinary Home feed. Place-tag filtering alone could not answer "near
me", and a reader who checks that filter repeatedly had no way to be notified
when a new matching event arrived. Event discovery must use actual social and
location evidence, never fabricated popularity or precise-location publication.

## Decision

Home's existing interleaved event cards use `calendar.feed` with three
OR-combined social scopes: trusted organizer, followed attendee, and followed
booster. Follows and viewer-relative WoT recommendations supply the organizer
scope; only follows supply attendee/boost scopes. Response flags name the
reason on the card instead of presenting an unexplained event.

`calendar.feed` also accepts a NIP-52 geohash and radius. The backend decodes
both geohashes, computes haversine distance, filters, and returns distance for
presentation. Place-tag and proximity filters compose; proximity does not
require publishing the reader's location anywhere.

Proximity alerts are owner-local DocumentStore records with a geohash, radius,
name, and per-event-coordinate notification history. New first-ingest upcoming
events evaluate the same distance function. A match raises a
`calendar.proximity` notification to the owner; duplicate delivery and later
revisions of an already-notified coordinate stay quiet. Alert creation,
listing, update, and deletion are local operations, not Nostr publications.

## Consequences

- Home can show events from a wider trusted organizer graph even when no
  followed person attends, while preserving the specific reason for display.
- An unavailable WoT recommendation read removes only the optional organizer
  expansion; it never blocks followed/tag posts or friend-attending events.
- Location permission is requested only for "use my location". Map-selected
  coarse geohashes provide an alternative.
- Alerts are best-effort while the engine is running and receiving events;
  they are not a remote push service or a claim of complete global discovery.
- Alert history and exact saved radii remain local. Relays see only ordinary
  public event/RSVP traffic.
