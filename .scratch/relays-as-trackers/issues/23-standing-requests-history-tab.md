# 23: completed-request history tab for the standing-requests screen

Type: task
Status: resolved 2026-11-07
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

## Resolution

- Added the durable `request_history` ledger and an optional narrow
  `RequestHistoryStore` seam. The FFI composition root wires the concrete SQL
  store without expanding every lightweight repository fake.
- Records all five successful request kinds: on-demand id, profile, replies,
  automatic wanted ids, and saved-article d-tags. Multi-id closed wants record
  every id. Each entry preserves request and satisfaction timestamps.
- `RequestHistoryRetention = 200` bounds stored rows; writes trim the oldest
  completions and reads carry the same limit. A SQL regression writes five
  entries with retention three and checks both the survivors and timestamps.
- Cancellation, timeout, and a profile walk without new content do not create
  history. On-demand ids are also checked during the ordinary sweep, so their
  completion no longer depends on a foreground caller polling `IsPending`.
  Completion recording is best-effort and holds no backfill lock over SQL I/O.
- `net.state` carries the bounded history through the existing pending
  readout. The Flutter History and Outstanding tabs reuse
  `standingRequestsProvider`; malformed history rows are skipped and live
  cancellation behavior is unchanged. ERD notes/diagram were regenerated.
- Verification passed: `go test -tags sqlite_fts5 ./pkg/v3/...`; focused
  network, SQL repository, and FFI tests; ERD generation and its freshness
  test; focused Dart analysis; and full `flutter test` (745 tests).
- Not measured: desktop rendered screenshots, responsive layout, visual
  contrast at the new call sites, accessibility presentation, and target-size
  geometry. Widget and token tests do not substitute for that review.
