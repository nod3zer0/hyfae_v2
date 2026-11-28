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
- [ ] Relay rate limiting: the research is done, the design is sketched
      (see below). Implementation remains.
      *Research*: the proven algorithms are AIMD (the TCP congestion
      control: halve the rate on loss, add one on the success series —
      self-tuning, no configured numbers), the token bucket (the rate
      plus the burst allowance — the same shape hyfae's EmissionLimiter
      already implements per sender/kind, so the per-relay state reuses
      one primitive), and exponential backoff with jitter for the
      connection-level retries. Nostr specifics: relays signal pressure
      as NOTICE messages, closed connections, or NIP-42 auth demands;
      strfry does not send structured 429s, so the detection is
      behavioral (closes/drops/silence), not status-code based.
      *Design sketch*: per-relay state on the pooled connection
      {failure count, backoff multiplier, last success}; AIMD over the
      request rate with the success recovery; the planner's ranking
      reads the same state so a rate-limited relay sinks; the rotation
      and the sweep read it for their batch sizes (one shared pressure
      state, two consumers, per the grill). The emission limiter stays
      as the local pacing half; the relay state is the remote half.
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
