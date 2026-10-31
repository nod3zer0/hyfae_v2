# 09: Ingested relay lists strip the addresses off the relays they name

Status: resolved 2026-11-01 — found while building ticket 01 (2026-10-31), measured, not inferred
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

## Implementation notes (2026-11-01)

Landed as one fold plus one resolution, in the view, as the Fix section
predicted — plus two places the same rule was needed and this ticket had not
counted.

- **`foldedLocked` (`netview.go`)** is the fold: called by `SetRelayList` before
  it writes `registry[id]`, so an entry that names an ID keeps the address a pin
  or a dial recorded. Three clauses, one rule (what a wire source did not say is
  not evidence that it is not so): no addresses → keep the registry's; type
  `RelayUnknown` (an advertised "both", which has no bucket here) → keep ours;
  pinned → the user's type, always last, over both.
- **`withKnownAddresses` (`netview.go`)**, applied in `relaysOfType`, is the
  resolution: `InboxRelays`/`OutboxRelays` hand the planner an entry per
  (pubkey, relay), and the *role* is exactly what that pair owns — so the entry
  keeps its own type and gets its address from the registry.
  `selectByCoverageLocked` had resolved through `relayByID` since it was written;
  the two role reads were the last callers returning the bare claim.
- Read-time, not only write-time, because the address can arrive after the list:
  the user pins a relay in settings some time after a friend's 10002 named it, and
  a list folded once at ingest would name a relay we still cannot dial. The last
  test drives precisely that order.
- **The same fold was added to `SetDiscoveredRelays`.** A kind-30002 signal names
  IDs exactly like a 10002 and was clobbering the registry the same way; the
  ticket counted one writer because it measured one. Folding there also puts the
  address on the adopted entry that `DiscoveredRelaysByTag` hands to the planner,
  which fixes that read path without touching it.
- **`rankEndpoints` no longer marks a relay seen before it resolves**
  (`relay.go`). The dedup was keyed on the first *mention* of an ID, and
  `bestEndpoint` ran after it — so an address-less copy in front of a dialable
  copy produced an empty leg, which is the shadowing case the Tests section
  named. Dedup now happens between relays that made it into the plan.

Nothing in `ingestRelayList` changed, as decided: "the wire told us an ID" is
what the view's merge exists to repair. No address is synthesised from an ID
anywhere; an unheard-of relay stays unresolvable and the test says so.

Deviation worth flagging for review: this widens the registry's meaning from
"last write wins" to "claims accumulate, ours outranks theirs on the fields we
know better". `RelayByID` is the reader that could feel it — it now returns an
entry whose addresses may come from a pin rather than from the list that surfaced
the ID. That is the point (the caller wants to dial the relay), but it is a
semantic change and the three fold tests are what pin its edges.
