# 01: Publish own NIP-65 relay list

Status: open
Blocked by: none

## Problem

The rendezvous module consumes every peer's kind-10002 relay list
(ingest into `nodeRelays`, seed `NetworkView`, converge on arrival —
rendezvous.go:70/159-179/924, convergence.go:107) and fetches lists on
demand (`relayList.fetch` op with `FallbackToBootstrap`), but nothing in
the tree ever *publishes* our own list. Verified by grep: no emitter of
`KindRelayList` exists. Consequences: peers cannot find us as a
fulfiller/want-answerer, the relay directory is one-way free-riding, and
the documented cold corner (relay.go:176, "a first post with no
kind:10002 list and no followers") is permanent for fresh identities.

## Fix

Composition-root change (cmd/hyfae_ffi):

1. Build-and-publish a kind-10002 (NIP-65, replaceable) listing our
   current write+read relays, signed with the device identity, whenever
   the effective relay set changes — PinRelay/UnpinRelay paths and the
   convergence-driven churn do NOT each republish (debounce: republish
   at most once per N minutes, and on shutdown-intent if dirty).
2. On boot: if the persisted published list differs from the effective
   set (or is missing/stale beyond a floor), publish after the first
   healthy relay stands.
3. Publish target: our write relays per GetPublishRelays' existing
   discipline.

## Where

- `pkg/v3/modules/rendezvous/rendezvous.go` — ingest/reference shape of
  a valid list (`ingestRelayList`, KindRelayList at :907); add the
  builder near it so the two can never drift.
- `cmd/hyfae_ffi/wire_coordination.go` (new composition-root file, per
  the spec's Code shape section) — the wiring; engine.go's body stays out
  of it. Relay module ops and pump/stand events know when the effective
  set changes.
- `pkg/v3/network/budgets.go` — `PublishRelayListDebounce` (the window
  below) and the boot staleness floor, as named constants.
- `pkg/v3/network/netstate.go` — expose our own published list's content
  and age in the snapshot (ticket 08's "Indexing" panel), so "is this
  node even findable?" is one screen read.
- `pkg/v3/network/relay.go:176` — close the documented corner.

## Acceptance

- Adding a relay in the UI yields (within the debounce window) a signed
  kind-10002 on our write relays carrying exactly the effective set.
- A second device reading that relay can resolve us via
  `relayList.fetch` with no other prior contact.
- No publish storms: M relay toggles inside the debounce window produce
  ≤2 publishes.

## Tests

- Engine-level test with a fake conn fabric: toggle pin, advance fake
  clock past the debounce, assert exactly one signed 10002 with the new
  set; assert tag order/shape matches `ingestRelayList`'s parser
  (round-trip through our own ingest as the conformance check).
- Boot-staleness test: seed a persisted list ≠ effective set, boot,
  assert one publish after first stand, none before.
- Amplification: tick convergence churn K times, assert publish count
  stays bounded (doctrine point 3).
