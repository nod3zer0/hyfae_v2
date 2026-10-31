# 01: Publish own NIP-65 relay list

Status: implemented (see Implementation notes; the two sim-side acceptance
items are confirmed by ticket 07's run, not here)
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
  assert one publish after first stand, none before. *(Superseded — see
  Implementation notes 2: there is no persisted "last published list", so
  the boot assertion is one publish when the set is non-empty and none when
  it is empty.)*
- Amplification: tick convergence churn K times, assert publish count
  stays bounded (doctrine point 3).

## Implementation notes

Built in `pkg/v3/modules/rendezvous/relaylist_publish.go` plus the module's
own `Run`/op wiring, not in `cmd/hyfae_ffi` as this ticket's "Fix" heading
said. The heading and the Where section disagreed; the mechanism went where
Where pointed — beside `ingestRelayList`, so the builder and the parser share
`parseRelayListTags` and a list we publish can never be a shape we would
refuse to ingest. The composition root keeps exactly the two lines the spec's
Code-shape section assigns it: `wireOwnRelayList` in
`cmd/hyfae_ffi/wire_coordination.go`, and one entry in
`startRelayRobustness`'s state-event closure (engine.go:2064) so a wiped relay
gets the directory entry back with the profile, follow list and watermark.

Six departures from the ticket's letter, each with the rule or the
measurement behind it.

1. **No "after the first healthy relay stands" gate.** `DeliveryQueue`
   already retries a failed publish 10× within 24 h, so a boot with every
   relay down still delivers on the first successful dial. Putting a gate in
   front of that would create a second owner of a retry rule the queue
   owns. Amended acceptance: publish at boot; delivery is the queue's
   business.
2. **The dedupe record is in memory, not a persisted "last published
   list".** Its only job is to stop one set being signed twice in a session,
   which is what the burst and reconcile paths need. A persisted ledger
   would need a new table or column to save one small replaceable event per
   boot. The consequence is chosen rather than tolerated: **every boot
   with pins publishes once**, which doubles as a re-assertion to relays that
   dropped the list.
3. **A reconcile cadence the ticket did not ask for**
   (`RelayListReconcileCadence`, 15 min). `relay.OnPinsChanged` — the only
   signal the host offers — fires on add and remove, while `relay.set_type`
   and `relay.set_enabled` also change what is advertised. Watching the one
   signal the host gives would leave the published list a generation behind
   on both; `ReconcileCatchesWhatTheHookMisses` proves the case the hook
   cannot see (a role flip with no listener call at all).
4. **An unclassified pin advertises `write`, not NIP-65's unmarked
   "both".** `relayListRoleForType` carries the argument; the short form is
   that this node writes to every pin (`GetPublishRelays` appends
   `PinnedRelays()` unconditionally) and this tree has no "both" bucket —
   an unmarked entry degrades to `RelayUnknown`, which would leave a peer's
   `OutboxRelays(us)` empty. A user who did mark a relay inbox is not
   overridden.
5. **Self's `NetworkView` seed happens in `Run`, not `Provision`.** All
   Provisions finish before any worker starts (engine.go:226-250), and the
   relay module's `Provision` is what canonicalises malformed stored URLs
   (`relay.go:150-167`); reading the table during our own Provision would
   race that repair and could advertise a row about to be healed or dropped.
   Two findings came out of writing this seed, both measured rather than
   reasoned:
   - the entry must carry a **WSS address**, not just an ID.
     `rankEndpoints` hands each candidate to `bestEndpoint` and marks the ID
     seen *before* that call, so an address-less entry — the shape
     `ingestRelayList` writes for every peer — does not merely fail to plan,
     it shadows every later copy of the same relay. `SeededOutboxIsDialable`
     fails with an empty plan if the address is removed (verified by
     mutation).
   - the seed is what closes the documented corner at `relay.go:173-177`:
     `OutboxRelays(self)` had exactly one legitimate writer and that writer
     never wrote, so it was empty in every production boot.
6. **The revocation clears self's view too.** The last pin leaving must stop
   the planner naming it, not merely tell peers we publish nowhere;
   `EmptySetRevokesOnce` asserts both halves.

### Adversarial-review outcomes worth keeping

Three HIGH/MEDIUM findings were checked against the code and did not
survive; they are recorded so nobody re-litigates them from the same
reading.

- *"After a restart with unchanged pins, nothing is ever published again."*
  False: the record starts empty each process, so the first comparison at
  boot is always a difference. Every test's opening `relayListNote(t, env, 1)`
  is that publish.
- *"Every relay wipe re-signs the list, so a flapping relay republishes it
  every 1–3 minutes."* False: `Redeliverer.Redeliver` publishes to the wiped
  relay only (`redelivery.go:113`, `FulfillOn(notes, []string{relayID}, nil)`)
  behind `RedeliveryCooldown = 24 h` per relay, and re-pushing an identical
  list to the relay that lost it is the point of the hook — the profile and
  follow modules in the same closure do the same with no body guard.
- *"A `RelayListChanged` between `Provision` and `Run` is lost."* Not a loss
  as written (the trigger channel is buffered and the fire re-reads the set,
  so a change in that window is folded into the boot publish) — but the leg
  now arms a zero deadline on entry instead of relying on those two facts
  three files away, and `publishAtBoot`/`window` disappeared with it.

Real, and fixed: the address-less seed above; the empty-set case leaving
self's view stale; the burst test's `≤2` bound passing vacuously (now
`== 2`, re-asserted after the window closes); the view-side off-verdict
having no test of its own.

### Residual risks, not fixed here

- `ownAdvertisedRelays` asks `view.IsUserDisabled(row.URL)` with the row's
  raw URL while the view keys by canonical form. Harmless in every path that
  exists today (`relay.Provision` canonicalises rows and re-persists them
  before anything reads them), but a hand-edited row could advertise a relay
  the user switched off.
- A relay the user disabled can still appear under *some other node's* list
  in `NodeRelayListView` — that read takes the stored list verbatim, as it
  must. It never reaches a plan: `rankEndpoints` drops `IsUserDisabled`
  from every candidate.
- With `RelayListReconcileCadence ≤ 0` (a test-only setting) a publish that
  failed before the record was written waits for the next signal. The
  production default is 15 minutes.
- Peer-ingested lists lose their relay addresses
  (`ingestRelayList` writes bare `Relay{ID, Type}`, and `SetRelayList`
  overwrites the registry entry). Pre-existing, out of this ticket's scope,
  and load-bearing for ticket 02: filed as
  `issues/09-ingested-relay-lists-lose-their-addresses.md`.
