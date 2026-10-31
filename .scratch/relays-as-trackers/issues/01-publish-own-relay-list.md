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

Eight departures from the ticket's letter, each with the rule or the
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
   signal the host offers — covers three of the five ways the set changes
   (add, remove, `set_enabled`: `relay.go:682` fires there too). Two it
   cannot report: a **`relay.set_type`** role flip, which never fires, and an
   **add whose dial failed**, because `handleAdd` returns at `relay.go:586`
   before its fire at `:594`. Watching only the signal the host gives leaves
   the published list quietly wrong until the next pin;
   `ReconcileCatchesWhatTheHookMisses` proves the case the hook cannot see
   (a role flip with no listener call at all).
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
7. **Self's view syncs on *every* change, not only on a publish.**
   `RelayListChanged` re-reads and seeds the view immediately, then signals
   the debounced leg. Deferring the view to the debounce would leave a window
   in which the network is told one set and our own planner plans from
   another — the same disagreement in the other direction as the revocation
   case above, and cheaper to close at the signal than to reason about.
   Two small things fell out of the same review pass: `ownAdvertisedRelays`
   now dedupes by `nostr.NormalizeURL`, so two rows spelling one relay cannot
   sign one list with the same URL twice, and the leg's trigger channel is
   created on first use under `relayListMu` rather than in `Provision`, so a
   signal that arrives before `Run` has somewhere to go without the boot path
   having to know about it. Deliberately **not** done, from the same round:
   flushing a publish on `ctx.Done()`. Shutdown intent is not observable here
   (`Run`'s context is the engine's, cancelled in teardown alongside every
   other leg), the write would race the connection manager's own shutdown, and
   the boot republish of note 2 already covers the only case it would save.
8. **An inbox-classified pin is two entries in self's view and one `read` tag
   on the wire.** `network.RelayType` has no "both" bucket, so naming the
   entry `RelayInbox` left `GetHistoricalRelays`' author leg — which reads
   `OutboxRelays(author)` — unable to name our own archive for a user whose
   only relay they classified as read. Locally we may hold both buckets for
   one relay; broadcasting "I publish here" when the user said we do not is a
   claim about them, so the wire keeps `read`. The write→read direction gets
   no copy (nothing reads self's inbox list — `GetPublishRelays` reads each
   *recipient's*), and the extra entry is emitted before the faithful one
   because `SetRelayList` writes every entry into the dial registry with
   last-write-wins (`netview.go:253-255`): ending on the inbox copy keeps
   `RelayByID(id).Type` the user's verdict. `InboxPinIsStillOurOwnArchive`
   pins all three properties; the ordering claim was verified by swapping the
   passes and watching the registry assertion fail.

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

**Second round** (aimed at the tests rather than the mechanism) found four
things worth keeping and one claim to refuse:

- The fixture overwrote a debounce the caller had set *before* calling it, and
  restored what it found rather than what the binary ships — so a test's clock
  could leak into whichever test ran next. The window is now a parameter
  (`relayListSetupTiming`) and cleanup restores a snapshot of the production
  values taken at package init, before any test can reach them.
- `relayListNote` waited on the publisher's *total* count, which the engine's
  watermark and profile legs also bump; it now waits on `countOfKind`.
- Three wall-clock `time.Sleep`s stood in for assertions. Replaced with
  `assert.Never` on the kind counter — same evidence, and it names the surplus
  publish the moment it appears instead of after the window.
- **Nothing tested the wiring.** The module's suite stands a fake host and
  calls the hook itself, so a `cmd/hyfae_ffi` that never registered it would
  have shipped green. `TestWireOwnRelayList_PinReachesTheWire`
  (`cmd/hyfae_ffi/wire_coordination_test.go`) boots the real engine, sends
  `relay.add` through the request path and waits for a signed 10002; emptying
  the adapter's body makes it fail (verified by mutation).
  `TestRelayListPublish_OpPublishesARealChange` covers the op's other branch —
  `Published: true` on a set the node has not advertised yet, and the
  following leg pass costing nothing.
- Refused: *"persist our own advertised list so the dedupe survives a restart"*.
  Same reasoning as note 2, restated because it came back: a persisted record
  suppresses the boot republish that re-asserts our list to relays which
  dropped it, and buys back only a cross-restart revocation, which matters to
  exactly the user who has no pins left to advertise.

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
