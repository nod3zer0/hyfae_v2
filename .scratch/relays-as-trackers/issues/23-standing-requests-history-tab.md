# 23: completed-request history tab for the standing-requests screen

Type: task
Status: open
Blocked by: 14 (done) — this is the deferred follow-up ticket 14's own
Comments section named but never gave its own file

## Context

Ticket 14 (standing-requests UI, done) deliberately shipped without a
history tab, per its own documented reasoning: no requested-at/satisfied-at
log exists anywhere today — `pendingIDs`/`pendingProfiles` entries are
simply deleted on satisfaction (`backend/pkg/v3/network/backfill.go`), and
the sweep's `wanted` set is wholesale reset each cycle with no record. This
ticket is that deferred work, broken out into its own file so it's tracked
rather than living only inside ticket 14's prose.

## Decision

- New SQL table: `requested_at`/`satisfied_at` pairs (plus whatever
  identifies the request — target id/profile/author+dTag, and whether it
  was user-initiated or automatic, matching ticket 14's two categories).
- A hook at each of the delete sites in `backfill.go` that currently drop a
  satisfied request from the in-memory map: record the pair before dropping,
  instead of just dropping.
- Bounded retention — count- or time-based, a named constant per this
  codebase's existing bounded-ledger convention (`budgets.go`'s documented-
  rationale style), not unbounded growth.
- Frontend: a second tab on the standing-requests screen (ticket 14's
  screen), reusing its existing provider/data source rather than a separate
  one.

## Out of scope

- Any change to the live/pending half of the screen — ticket 14 already
  shipped that.

## Testing

A satisfied request appears in history with both timestamps recorded.
History respects the retention bound — old entries age out rather than
growing the table forever. The live tab is unaffected by history existing
alongside it.
