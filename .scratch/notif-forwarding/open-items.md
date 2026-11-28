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
- Relay exchange: RESOLVED AS DESIGN, not a bug. The advertised set
  (ownAdvertisedRelays) is the persisted relay rows plus the view's
  inbox hubs - the user's OWN relays. The bootstrap seeds are the shared
  fallback fleet: they are connected and used for the day-zero publish
  fallback, but they are not persisted pins, so they are never
  advertised. That is the point of the design: every peer already holds
  the same built-in fleet, so advertising it inflates the list for zero
  discovery value. The manual relay was shared because setting it made
  it a persisted pin - the publish path works exactly as designed.
  UPDATE (the owner's follow-up): the owner found that weird - 30 minutes
  of stable operation and the node never claimed its operative relays.
  FIXED: ownAdvertisedRelays now falls back to the enabled bootstrap seeds
  (unmarked = NIP-65 "both") when the composed set is empty, so the
  day-zero edition names the fleet the node actually lives on; the first
  own pin changes the effective set and the reconcile drops the seeds
  again. The view's own relay list is deliberately NOT seeded (the
  unmarked role maps to RelayUnknown in seedOwnRelayList) because the
  serve-read gate treats self's own inbox list as firehose territory.
  Tests updated: NoPinsPublishesNothing -> NoPinsAdvertisesTheSeeds,
  EmptySetRevokesOnce (the moved edition carries the seeds), and the
  demoted-pin assertion in MergesAutomaticRoutes.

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
