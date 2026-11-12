# 10: `contribution.served` digest notification

Type: task

Status: done 2026-11-12

Blocked by: 09

Origin: grilling session 2026-11-12 (issue 08, session outcome).

## Problem

Resource serving is invisible to the user who did it. The impact
digest (`impact_digest.go`) covers judgment contributions
(`impact.adopted`, trusted adopters matching your ratings) — resource
serving has no surface at all. The cooperative-incentives frame says
contribution must present itself (GitLab lesson), not wait to be
sought.

## Decisions (settled in the grilling session)

1. **Notification `Type: "contribution.served"`**, payload
   `{servedPeers, servedItems, servedByPeers, servedByItems}` — counts
   only, l10n-friendly (no pre-formatted strings from Go), no bytes,
   no per-peer names. Window is implicitly the 7-day sliding window.
2. **Both directions** — "you served" and "peers served you" in one
   line; reciprocity both ways is the membership story. Aggregates
   only; per-peer detail stays in diagnostics (issue 08, gap 3).
3. **Rides the notification module's existing daily machinery** — same
   cadence as the impact digest (on-open + 24 h tick + refresh op),
   same change-gate family: notify only when
   items-served-since-last-digest > 0. A zero-serving week stays
   silent — a digest that nags "you served nobody" is guilt-tripping,
   not visibility.
4. **7-day sliding window computed from existing `ServedAt` rows** in
   the same fold `handleContribution` already performs — no new
   counter table, no second source of truth. Prune horizon already
   bounds the scan.
5. **Self-row exclusion is inherited, not re-decided**: the digest
   reads the ledger; it never writes the WoT axis.
6. **Rendering: the existing notification center**, beside
   `impact.adopted` — zero new Flutter routing.

## Implementation notes

- `backend/pkg/v3/modules/notification/` — sibling of
  `impact_digest.go` or an extension of its daily run; digest
  snapshot persistence follows the impact digest's
  last-notified pattern (`SaveImpactDigestSnapshot` precedent) so the
  change-gate survives restarts.
- Flutter: one rendering case in the notification center for the new
  type.

## Acceptance

1. Digest contract test: 7-day fold arithmetic (row at day-8 counts
   as zero), change-gate silence on unchanged and zero weeks, both
   directions populated from ledger rows, self row excluded.
2. Restart persistence: the change-gate state survives a restart
   (no duplicate digest on first open).
3. Visual check of the rendered notification in the running app.

## Out of scope

A dedicated contribution panel in Dart — deferred (issue 08 session
outcome): the digest (felt), the trust breakdown sheet's
`fn:contribution` axis (trust), and `ProvidingPanel` diagnostics
(debug) already cover the three audiences. Revisit only on user
demand.

## Done (2026-11-12)

- `modules/notification/contribution_digest.go`:
  `runContributionServedDigest` folds the contribution ledger over a
  7-day sliding window into
  `ContributionServedPayload{servedPeers, servedItems, servedByPeers,
  servedByItems}` — both directions, counts only, ids counted the same
  way the contribution summary counts them (blob row = one sha256 =
  one item). Pre-ticket-09 responder rows count items but cannot name
  a peer (no requester then).
- Change-gate: a watermark (unix time of newest accounted row) stored
  under `contribution.served.watermark` in the existing impact-digest
  snapshot table — reused so the gate survives restarts with no new
  table; never moves backward. Zero-serving and aged-out-only weeks
  stay silent.
- Rides the notification module's existing machinery verbatim: `Run`
  calls it on open and on the daily tick beside the impact digest, and
  a new `refreshContribution` op mirrors `refreshImpact` for
  deterministic tests and on-demand hosts. Emitted through
  `handleRaise` as notification type `contribution.served`.
- Frontend: `case 'contribution.served'` in the notification center's
  `_specFor` (`Icons.volunteer_activism`), l10n keys
  `notificationsContributionServed{,Line}` in en + cs arb files.

Verification:

- `TestNotification_ContributionDigestCountsWindowAndBothDirections`:
  day-8 row counts zero, both directions populated
  (1/1 served, 2/3 served-by), re-run on unchanged ledger raises
  nothing (the restart-persistence gate — same store, same watermark),
  fresh serving raises exactly one new digest carrying the whole
  current window.
- `TestNotification_ContributionDigestZeroWeekStaysSilent`: fresh
  account and aged-out-only history file nothing.
- Widget test pumps the real `NotificationCenterScreen` over a mocked
  `notification.list` and asserts the rendered row ("Your sharing
  this week" / "You served 2 peers (3); 1 peers served you (5)") —
  the repo's visual-check convention for screens, per the canvas
  rendering doctrine.
- Notification suite + API freshness gates green (API.md regenerated
  for the new op); frontend notification suites green; full backend
  suite re-run green.
