# Open items parked from the 2026-11-27/28 stretch

Parked so nothing slips. Ordered by the next action each needs.

## Grill answers (2026-11-28) - the live facts

- Logout: the widget test for the Dart-side ordering is mine; the native
  retest stays with the user (the segfault cannot reproduce in a widget
  test).
- Search repro: create user 1 + user 2. User 2 searches user 1's name
  and requests the wantlist. User 1's log shows wantlist read AND query
  found (the answer half works). User 2 sees no update - the break is in
  the Have->fetch->ingest half or the refresh. Also: the node was
  reacting to its OWN want searches (the self-echo drop is committed;
  needs the rebuild verification).
- Raw event: the view opens but the VALUES are empty (not a crash).
- Relay exchange: both clients used the SEEDED relays only. The manually
  set relay got shared; the seeded ones did not. The day-zero fallback
  publishes to the seeds when the plan is empty, so the gap is either in
  the seed-side publish shape or the older client's REQ not covering the
  seeds' archive window.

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
- [x] Relay rate limiting: IMPLEMENTED (AIMD over a per-relay request
      allowance on the ConnectionManager: two failures halve it, a
      five-success streak recovers it toward the default of 2 rps; the
      publish and query paths gate on the allowance and feed the
      failure/success hooks). Remaining: the planner ranking reading
      the pressure state (the dial-evidence sink already exists), and
      the rotation/sweep batch sizes reading it (the shared-state tie-in
      from the grill).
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

## Frontend (new reports, 2026-11-28)
- [ ] "Show raw event" is not working — the raw-JSON view for a post does
      not display. Repro: open a post, tap show raw event; the expected
      output is the signed event JSON.
- [ ] Relay detail page: clicking a relay in the network view should open
      a per-relay stats page — people using it, tags active on it, URL,
      uptime/liveness, rate-limit state, error history. Most inputs
      already exist (the coverage response, the relay-list view, the
      netState panel, the pressure state once the rate limiter lands).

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
