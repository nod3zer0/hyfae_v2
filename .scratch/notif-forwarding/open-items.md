# Open items parked from the 2026-11-27/28 stretch

Parked so nothing slips. Ordered by the next action each needs.

## Pending rebuild verification (user)
- [ ] Linux: logout retest (the callback retirement fix, wyvnnkll)
- [ ] WASM: open posts + CW settings, send the `{t:"error"}` console lines
      (the always-reply worker contract names the failing ops' statuses)
- [ ] WASM/Linux: search repro — the exact query, the scope chips, whether
      the ask fired (the backfill panel's want count)

## Network
- [x] Want-types republish audit: DONE - the audit found the conflict
      (RefreshSubscriptionWants skips outstanding handles while the
      freshness window dropped aged editions), fixed by deriving
      WantFreshnessWindow = 2 x RenegotiationWindow (the ack pattern).
      The sweep-driven wants re-emit fresh editions each sweep; the
      one-shot wants are user-triggered and fresh at issue.
- [ ] Want → Have → fetch → ingest chain trace for the name search: the
      peer answers (the user confirmed they "worked on the want"), so
      either the reply does not reach the asker or the fetched kind-0s do
      not ingest. HYFSIM_INGEST_TRACE=1 on a two-node run localizes it.
- [ ] Relay rate limiting: research the existing algorithms first (AIMD,
      token bucket, adaptive throttling — do not reinvent), then the
      design: reduce-first, per-relay memory of its limits, sink in the
      planner ranking. Common relay exceptions: 429-style rate limiting,
      too-many-requests closes, per-relay slow rates.
- [ ] Freshness rotation optimization (the grill in progress): the
      demand math is 8 wants per 2-min sweep per node; optimizations
      being grilled — the watermark as the skip oracle, replay-first on
      covered relays, adaptive cadence.

## Frontend
- [ ] Hidden posts UX: the review menu moves to the feed's top; the
      bottom becomes the infinite scroll (reaching it loads the next
      page). The bottom section as it exists should not remain.
- [ ] "Last refreshed X - check now?" header control in the profile UI
      and the tags UI: the row shows when that surface's data was last
      refreshed (the provider's last successful query) and offers a
      check-now button that forces the refresh + the network ask on
      demand. Applies to the profile feed and the tag surfaces both.
- [ ] Profile search live repro: the exact query, scopes, whether the
      ask fired; the backend chain is unit-green.

## Deferred (ADR 0054)
- [ ] The thin maintenance registry: the planes declare window/shape/
      budget; one scheduler drives the ticks. Deferred until the
      scenarios stay green long enough to pay for it.
