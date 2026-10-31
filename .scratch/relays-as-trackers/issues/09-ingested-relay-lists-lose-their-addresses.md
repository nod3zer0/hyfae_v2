# 09: Ingested relay lists strip the addresses off the relays they name

Status: open — found while building ticket 01 (2026-10-31), measured, not inferred
Blocked by: none
Blocks: 02 (a referral naming an undialable relay is not a referral), and any
"who holds this author" read that goes through the planner

## Problem

`ingestRelayList` builds the view's entry for every peer-advertised relay as
a bare `network.Relay{ID, Type}` with no `Addresses`
(`pkg/v3/modules/rendezvous/rendezvous.go:1040`, the build at `:1059`), and
hands the slice to `NetworkView.SetRelayList` (`netview.go:249-256`) — which
writes that bare value over `registry[id]`, so ingesting a list *removes*
the address the relay module registered when it pinned or dialled the same
URL.

The planner then cannot use the entry. `rankEndpoints` (`relay.go:266`)
hands each candidate to `bestEndpoint` (`:324`), which returns false unless
the relay carries an address on a usable transport — and it marks the ID
seen (`:279`) *before* that call, so the address-less entry also shadows
every later copy of the same relay in the candidate list.

Measured with a throwaway test in `pkg/v3/network` (deleted after the
reading; reproduce by pinning `wss://p.example` with a WSS address, then
`view.SetRelayList("peer", []Relay{{ID: "wss://p.example", Type:
RelayOutbox}})`):

```
pin only, publish plan:                       [wss://p.example]
after bare SetRelayList, publish plan:        [wss://p.example]   # pin survives here…
optimal relays for that peer:                 []                  # …this leg is dead
registry entry addresses after the write:     []                  # addresses erased
same list WITH an address, optimal relays:    [wss://q.example]
```

So today: **the author-outbox leg of `GetOptimalRelays` and
`GetHistoricalRelays` is empty for every relay we learned about from a
kind:10002** — which is to say, for every relay we did not already pin.
Ticket 01's self-seed wrote the same bare shape and took the user's own
relay out of every publish plan (found by mutation:
`TestRelayListPublish_SeededOutboxIsDialable` fails with an empty plan);
that half is fixed on the self path only. The peer path is open.

## Fix

`SetRelayList` should merge with what the registry already knows rather than
replace it: for each incoming entry, keep the registry's `Addresses` when the
incoming one has none, and keep a **pinned** relay's own `Type` (the user's
classification outranks a peer's claim about where the user publishes) while
taking the incoming `Type` otherwise. The stored `nodeRelays` rows are the
durability half and stay as they are — this is about the live view.

That is the whole fix; `ingestRelayList` should not be touched, because "the
wire told us an ID" is exactly what the registry merge exists to repair. If
a second caller needs the same repair, the merge belongs in the view, not in
its callers.

Do *not* fix this by making `bestEndpoint` synthesise a WSS address from the
ID. It would work for today's WSS-only relays and it would silently launder
any future non-WSS relay into the wrong transport; the address belongs to the
registry, which is the thing that knows it.

## Where

- `pkg/v3/network/netview.go:249-256` — `SetRelayList`, the merge.
- `pkg/v3/network/coverage_test.go` — where the view's relay-set tests
  already live (`TestPinRelay_RoundTripsAndIsIDOrdered:110`,
  `TestGetPublishRelays_PinnedRelaysFillEmptyDayZeroPlan:154`,
  `TestRankEndpoints_HealthOrdering:199`); this is a fix to an existing
  concern, so its tests join them rather than opening a new file.
- `pkg/v3/modules/rendezvous/rendezvous.go:1040` — read-only reference; the
  producer stays as it is.

## Acceptance

- Ingesting a peer's kind:10002 that names a pinned relay leaves that
  relay dialable: `GetOptimalRelays(Filter{Authors: [peer]})` names it.
- The same ingest leaves `PinnedRelays()` unchanged in type and address — a
  peer's list cannot demote the user's own classification.
- A relay known only from a 10002 stays unresolvable (no address invented),
  and is *not* dropped by any leg that could otherwise use it once it is
  dialled — i.e. the registry keeps the first address the dialer learns.

## Tests

- View-level: pin with an address → `SetRelayList` a bare entry for the same
  ID → assert the registry entry still carries the address and
  `OutboxRelays(peer)` resolves through `RelayByID`.
- Planner-level (the measured failure above, as a regression): the
  `GetOptimalRelays` authors leg returns the relay, not `[]`.
- Shadowing: a candidate list carrying the bare entry *before* the pinned
  copy still yields the endpoint once — the shape that ticket 01's self-seed
  produced.
- Classification: a pinned outbox relay named as `read` in a peer's list
  keeps `RelayOutbox` in the view (and the test says why: the user's own
  verdict outranks a third party's).
