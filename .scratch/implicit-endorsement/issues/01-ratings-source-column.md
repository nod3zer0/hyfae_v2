# 01 - Ratings source column

Status: resolved

Blocked by: (none)

## Problem

Derived implicit-endorsement signals (repost/reaction) must become rows in
the ratings table (spec Q7) so recompute, collapse, and retraction all reuse
the existing machinery. Today every ratings row is a first-person compass
rating; nothing distinguishes sources.

## Work

- Add `source` column to the `ratings` table (TEXT NOT NULL DEFAULT
  'compass'; allowed values 'compass' | 'repost' | 'reaction'). Schema
  migration follows the existing schema.sql conventions (the table is
  CREATE IF NOT EXISTS - check how prior column additions were handled,
  e.g. the settings table landing or wot changes).
- Repository layer: RatingRepository save/get paths carry source through;
  NewRating writes default 'compass' when unset.
- Collapse rule decision: a compass rating and a derived signal on the
  same (post, rater) pair - decide from code how the existing collapse
  (latest created_at wins) treats mixed sources. Recommended: explicit
  compass overwrites a derived row for the same (post, rater); a derived
  signal never overwrites an explicit compass rating. Record the choice.

## Acceptance

- New and existing rating round-trips preserve source.
- wot recompute path is source-agnostic (rows are rows) - verify via
  existing wot tests still green.
- `go test ./...` green in backend.
