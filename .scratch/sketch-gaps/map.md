# sketch-gaps

The two features from the user's Penpot sketches the ui-rework build
did not cover (reported 2026-09 against the ui-rework effort).

## Tickets

- 01 community-note improve flow (resolved)
- 02 profile expertise chart + tag-sorted posts (resolved)

## Notes

- The ui-rework effort's tickets 07/09 built the anchored-context
  substrate on wiki revisions; this effort brings the same interaction
  to plain posts, per the sketch (community notes on posts).
- Backend replaceable-kind decision rides ADR 0023's registry: kind
  30005, in a new "Public, parameterized replaceable" class (the
  NIP-33 address *is* the one-per-person semantics).

## Decisions-so-far

- Sketch 01's hover-over-span reveal is rendered as note rows + a
  detail sheet, not per-span hover popovers (recorded in ticket 01's
  answer; the anchor substrate supports adding hover later).
- The replaceable-address guard is strictly-newer created_at (NIP-33
  semantics), so a same-second re-note is dropped — a nostr-granularity
  limitation, recorded in ticket 01.
