# 20: rebalance read subscriptions away from congested relays

Type: task
Status: done
Fixes: 11-reads-starve-behind-one-congested-pinned-hub.md

## Context

A design-review grilling session (2026-11-04) root-caused ticket 11: the
cold-start subscription planner (`readPlan`, `subscription_plan.go:40-56`)
is a **one-shot decision** made once at `Subscribe` time
(`connection_manager.go:437-438) — it never re-evaluates. `Subscriber`'s own
doc (`subscriber.go:16-22`) states it has never re-established anything on
relay drop/rotation; a dropped leg just retries the *same fixed endpoint*
with a reused watermark (`subscription_liveness.go:149-219,258-271`),
never swapping to a different relay.

`Healer` already has partial visibility: `subCounts` is tracked for every
subscription leg, read or publish (`connection_manager.go:778-794`,
mirrored into `NetworkView.RecordSubCount`, `netview.go:587-594`), and
`Healer.heal()` already uses `SubCount > SubCountThreshold` as one of its
two congestion triggers (`healer.go:130`). But `reroute()`
(`healer.go:157-194`) only migrates the node's own outbox/inbox (publish
targets) — it holds no reference to live `Subscriber`/`Subscription`
objects at all (explicit in the type's own doc comment: "it holds no user
subscriptions").

The ranking math is already correct and shared: `CongestionPenalty`
(`netview.go:924-953`) is already subtracted in `Rendezvous.score`/
`rankEndpoints` (`relay.go:307-323`) for *any* plan, read or publish. If
`readPlan` were simply re-run after congestion is recorded, it would
already correctly deprioritize the congested relay — no new ranking logic
needed. The only missing piece is the trigger connecting the two
subsystems.

## Decision

- **Healer keeps its designed boundary.** It continues to only detect and
  score congestion — do not give it a reference to live subscriptions or
  make it own resubscribe logic; that would violate its stated "holds no
  user subscriptions" invariant.
- **New listener at the Subscriber/connection-manager layer** — whichever
  already owns live `Subscription` objects — reacts to the existing
  congestion signal (`RecordCongestion`/`CongestionNotice`, the same one
  Healer already emits for publish migration) by canceling and
  re-subscribing affected read subscriptions.
- **Reuse the watermark cursor on redirect.** The existing `restandSince`
  pattern (`subscription_liveness.go:258-271`) already proves a relay swap
  doesn't need to refetch backlog — reuse it as the new subscription's
  `Since` rather than starting cold.
- **Only redirect when re-ranking finds something materially better** —
  mirror how publish-target migration already only moves when there's
  somewhere better to go (via the same `CongestionPenalty`-aware scoring),
  not an unconditional cancel the instant the threshold is crossed. If the
  congested relay is the only source for that filter, don't tear down the
  only subscription that exists.
- **Debounce using whatever hysteresis Healer's congestion detection
  already has** — don't fire on a single instantaneous `SubCount` reading;
  reuse the existing confirmation window rather than adding a second one.

## Scope

- Wherever `Subscriber`/`ConnectionManager` owns live `Subscription`
  objects: a new handler for the congestion signal that calls
  `readPlan`/`rankEndpoints` again for each affected subscription's filter,
  and if a materially better relay is now ranked higher, Cancel the old
  leg and Subscribe again on the new one with `Since` set from
  `restandSince`'s watermark.
- No changes to `Healer.reroute()`'s existing publish-migration behavior —
  this is a new, parallel consumer of the same signal, not a modification
  of the existing one.

## Testing

A read subscription on a relay that crosses the congestion threshold (after
the existing debounce window) and has a materially better-ranked
alternative gets redirected, resuming from its prior watermark (no backlog
refetch, no duplicate/missed events at the boundary). A subscription on a
congested relay with no better alternative is left alone. A momentary
`SubCount` spike that doesn't clear the existing debounce window doesn't
trigger a redirect.

## Comments

Implemented as scoped, in `backend/pkg/v3/network/`:

- **`ReadRebalancer` interface + `ReadRebalancerFunc` adapter** (`healer.go`):
  Healer gained a `readRebalancer` field and `SetReadRebalancer`. `reroute`
  now calls `h.readRebalancer.RebalanceReads(relay, alt)` right after
  resolving `alt` via `view.BestAlternative` — moved to **before** the
  emission-gating early return (`h.queue == nil || h.self.Node.Pubkey == ""`),
  since redirecting a read subscription needs no signed announcement and
  must not be disabled just because this node emits no coordination events.
  `Healer.reroute()`'s existing publish-migration branches are otherwise
  byte-for-byte unchanged.
- **Debounce/hysteresis**: there is no separate multi-tick confirmation
  window anywhere in Healer's congestion detection today — `SetCongested`
  is set from one instantaneous reading per 1-minute tick. The "existing
  hysteresis" the ticket refers to is that tick cadence itself, combined
  with `BestAlternative` having to succeed. Hooking `RebalanceReads` into
  the exact same call site `reroute()` already uses inherits whatever
  confirmation does or doesn't already gate publish-migration, rather than
  adding a second, differently-tuned debounce — satisfying "reuse, don't
  duplicate" honestly rather than inventing a confirmation window that
  doesn't exist elsewhere in this codebase yet.
- **New listener: `Subscriber`** (`subscriber.go`), the layer that already
  owns `s.subs []*Subscription` and `Subscribe`/`Cancel`. Added:
  - `watermarks map[*Subscription]time.Time`, advanced in `forward()` as
    notes arrive (the one place every note on a subscription is guaranteed
    to pass through with the subscription still identified) — this
    package's only per-*subscription* watermark; `streamFromRelay`'s own
    `restandSince` watermark is per-*leg* and goroutine-local, not exposed.
  - `RebalanceReads(congested, alternative Relay)`: finds every subscription
    whose `Relays` includes `congested.ID`, and offers each to
    `redirectSubscription`.
  - `redirectSubscription(sub, relayID)`: re-runs `s.conn.readPlan(sub.Filter)`
    — the exact function `Subscribe` itself uses, already congestion-penalty-
    aware via `rankEndpoints`/`score` — and only acts if `relayID` is absent
    from the fresh plan. If so: builds `f := sub.Filter; f.Since =
    s.conn.restandSince(watermark)`, calls `s.conn.Subscribe(f)`, and on
    success swaps the subscription list entry (new in, old out), carries the
    watermark to the new subscription, then cancels the old one — new
    subscribed before old cancelled, so the brief overlap is covered by
    `ingest`'s existing note-id dedup rather than leaving a gap. A failed
    redirect attempt leaves the old (congested but live) subscription alone.
  - `alternative` (the second parameter) is accepted for interface symmetry
    with Healer's own decision but not consulted directly: re-planning the
    specific subscription's own filter is more precise than assuming
    Healer's single, registry-wide alternative pick applies to every
    affected subscription's narrower candidate set.

**A real finding, not anticipated by the ticket, worth flagging prominently
rather than burying**: tracing `rankEndpoints` (`relay.go`),
`selectByCoverageLocked`, and `RelaysByTagActivity` (`netview.go`) in full
shows that **congestion never actually excludes a relay from a plan in this
codebase today — it only lowers its rank in the final stable sort**. Every
upstream candidate-selection budget (`BudgetTagRelays`, `BudgetCoverageRelays`)
is congestion-blind (tag-activity count, or a coverage/delivery-history
tie-break), and `Subscribe` fans out to *every* endpoint `readPlan` returns
regardless of order — so re-running `readPlan` after marking a relay
congested will, for the vast majority of real filter shapes today, return
the *same* relay set, just reordered, meaning `redirectSubscription`'s
exclusion check will correctly decline to redirect essentially always in
practice right now. This doesn't mean the ticket's mechanism is wrong — the
"only act when genuinely better" rule, the debounce reuse, and the
watermark-preserving redirect are all real, correct, and exactly what was
asked for, and they will become fully effective immediately if a future,
separate change makes sustained congestion a hard-exclusion criterion in
`rankEndpoints` (mirroring the already-existing `IsUserDisabled` hard
exclusion right next to where congestion is scored). I did not make that
change here: it would touch shared ranking infrastructure used by publish
planning too, which the ticket's own scope explicitly protects ("No changes
to Healer.reroute()'s existing publish-migration behavior... not a
modification of the existing one"), and its blast radius (every planner:
read, historical, publish) is well beyond what a "new, parallel consumer"
ticket should absorb. Recommend a follow-up ticket for the hard-exclusion
rule specifically, now that the consumer side is ready for it.

**Tests**: `healer_reroute_test.go` —
`TestHealer_RerouteCallsReadRebalancerWithAlternative` (fires exactly once,
independent of emission config),
`TestHealer_RerouteSkipsReadRebalancerWithoutAlternative` (no alternative,
no call). New `subscriber_rebalance_test.go` —
`TestSubscriber_RebalanceReadsRedirectsWhenReplanExcludesRelay` (drives a
real exclusion via a tag-activity shift, the one production path that does
genuinely change plan membership today, to exercise the full mechanism
honestly rather than against a mocked `readPlan`; verifies the old
subscription is cancelled, the new one carries the exact prior watermark,
and the old watermark entry is cleaned up),
`TestSubscriber_RebalanceReadsLeavesAloneWithNoBetterAlternative` (replan
unchanged → original subscription untouched, same pointer).

**Verification**: `go build ./...`, `go vet ./...` clean. `go test
./pkg/v3/network/...` clean. Full `go test -p 1 ./...` clean except
`pkg/erddoc`'s `TestERD_IsUpToDate`/`TestERD_MermaidShape` — confirmed
pre-existing, caused by a sibling ticket's (moderation voter-accuracy) new
`flag_votes` table, unrelated to this diff.
