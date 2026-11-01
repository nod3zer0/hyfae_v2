# 10: The peer-capability announcement (kind 11003)

Status: implemented and tested on both sides of the seam (2026-11-01), **silent on
the wire** — no composition root installs the switch yet, so no production node
publishes one. That gap is the remaining work, and it is why this is its own file
rather than a paragraph in ticket 04: the kind has its own acceptance (a peer can
decide "shall I dial her" from a read), its own disclosure question, and its own
line in ticket 07's amplification ratchet.
Blocks: 04d's dial path (a dialer needs to know whom to dial), 07 (one more
published event per author per cadence to count).
Decision record: ADR 0041 (peer discovery is a published claim, not a probe). Kind
row: ADR 0023, the new "Public, regular replaceable" class.

## The gap, in one paragraph

A WebRTC session opens by publishing signaling addressed to a pubkey over relays
BOTH sides already listen on, and kind 21008 is p-tagged and ephemeral — the same
privacy scoping that stops an offer reaching a bystander makes peer-plane silence
indistinguishable from absence of interest. So a fetcher deciding whether to dial
is guessing, and a wrong guess costs a hop plus up to `Config.FetchCap` of waiting.
Kind 11003 turns the guess into a read: one replaceable event per author, saying
`{"v":1,"listen":[…]}`, whose `from` is the signer and nothing else.

## What landed

| File | The one concern |
| --- | --- |
| `pkg/v3/network/events.go` | `KindPeerCapability = 11003`, and its row in `CoordinationKinds()` — which is how a stranger's announcement arrives over bootstrap on a connection that already exists |
| `pkg/v3/network/peer_capability.go` | the claim, `NormalizeListen` (the single cap: valid URLs, normalized, deduped, order kept, cut at `BudgetCapabilityRelays`), `ToNote`, `ParsePeerCapability`, `DialAddrs` |
| `pkg/v3/network/netview.go` | the address book: `SetPeerCapability` (monotonic by stamp, folding rather than overwriting the registry), `PeerCapabilityOf` (silent past `ReferralFreshnessFloor`), `HyfaePeers` |
| `pkg/v3/network/subscription_plan.go` | `SignalFilter` (the peer leg's filter as one value), `readPlan` (the plan `Subscribe` dials, extracted not restated), `StandRelays` |
| `pkg/v3/modules/rendezvous/peer_capability_publish.go` | our own edition: build, dedupe on content, stage — riding the relay-list leg's deadline and ticker, with `SetPeerPlaneEnabled` as its precondition |
| `pkg/v3/modules/rendezvous/relaylist_publish.go` | the two kinds staged as **independent** decisions at the deadline fire, and both questioned by the reconcile tick |
| `pkg/v3/network/netstate.go` | `RequestCounts.PeerCapabilities` (emitted only — received is not counted, and the reason is in the field comment) and `IndexingPanel.HyfaePeers` |
| `pkg/rtc/relayleg/leg.go` | the leg subscribes through `network.SignalFilter`, so the announcement and the subscription are one value rather than two that can drift |
| `cmd/hyfae_ffi/engine.go` | the redelivery hook's list gained `CurrentPeerCapability()`, so a wiped relay re-seeds today's edition |
| `pkg/v3/network/budgets.go` | `BudgetCapabilityRelays = 3`, the same figure `BudgetReferralsPerWant` spends, in both directions |

## Proof, and what each assertion cannot prove

`pkg/v3/network/peer_capability_test.go` — wire shape: round trip through
`SignNote` → `parseAndVerifyEvent` → `NoteFromEvent` → `ParsePeerCapability`; a
table of accepted and rejected shapes, each with its reason (wrong kind, non-JSON,
`v` absent, a higher version with an unknown field **accepted**, five relays cut to
three, `https://not-a-relay` dropped because `NormalizeURL` would happily rewrite
it as `wss://`); a payload naming *another* pubkey still parsing to the author.
It cannot prove a peer acts on the answer — that is 04d's dial path.

`pkg/v3/network/peer_capability_view_test.go` — the write: a peer's bare claim does
not delete an address our own pin recorded (issue 09's lesson applied to a new
writer), a stale edition neither replaces the current listen set nor resurrects the
previous one, expiry answers silence, `HyfaePeers` is sorted and skips the stale.
`HyfaePeers_IncludesOurOwnAnnouncement` is written as a pin on the *shape*, with a
comment saying to delete the guard if self-exclusion is ever added to the view.

`pkg/v3/network/sourceselector_test.go` — the composition the dial path will use:
an announcement becomes a `Dialables` entry that `Known()` offers, exactly once, and
not again after the peer registered a live conn.

`pkg/v3/modules/rendezvous/peer_capability_publish_test.go` — six cases: the
published payload **equals** the plan (`StandRelays` for the leg's own filter, not a
restatement of it); a seven-relay plan publishes three, and the three are the
*prefix* of a ranked plan; the plane-down host publishes no 11003 while its 10002
still goes, and the redelivery hook and the diagnostics read answer the same way; a
burst of six signals produces one edition of each kind; a view write no host signal
reports is caught by the reconcile pass; `CurrentPeerCapability` reflects a plan that
moved after the last publish.

`TestPeerCapabilityPublish_NoPinsStillAnnounces` is the one that came out of a
mutation run rather than the plan: an empty listen set is a real announcement,
because a pin-less node's peer plane reads on the bootstrap fallback and `listen` is
optional exactly so that node can speak.

## Mutation runs

Every run below is the line it guards mutated, then restored.

| Mutation | Failed |
| --- | --- |
| `!r.peerPlaneOn()` dropped from `ownPeerCapability` | `…_SilentWhileThePlaneIsDown` (all four of its assertions) |
| `markPeerCapQueued`'s compare disabled | `…_QuietOnceTheSetIsKnown` |
| `\|\| r.peerCapabilityChangedSinceQueue()` dropped from the reconcile tick | `…_ReconcileCatchesAnUnsignalledPlanChange` |
| the capability stage nested inside the relay list's queued branch | `…_NoPinsStillAnnounces`, and the reconcile test |
| the announcement's filter spelled out a second time, without `GraphScoped` | `…_AnnouncesThePlanItWouldDial`, `…_CurrentEditionIsTheCurrentPlan` |
| `CurrentPeerCapability` memoised (replays the first edition) | `…_CurrentEditionIsTheCurrentPlan` |
| `case "peerCapability"` deleted from `addRequestCount` | `TestNetState_CountersAreTheSingleSource` |
| `HyfaePeers` read before the store panel merges | `TestNetState_HyfaePeersIsReadOffTheView` |
| publication handoff run synchronously (the `go` deleted from `deliverAsync`) | `TestPublishDelivery_ShutdownDoesNotWaitForAHungRelay`, 5.04 s — the dead-relay logout latency, reproduced |

**Two runs that did not fail, which is the part worth keeping.**

**Two runs that did not fail, which is the part worth keeping.**

1. Deleting `ownPeerCapability`'s own `NormalizeListen` call changes nothing:
   `ToNote` normalizes on the way to the payload, so the published length is capped
   either way. The cap therefore has one owner (`NormalizeListen`) and the
   publisher's call exists only to keep the *dedupe body* identical to the payload —
   the test's doc now says so rather than claiming the seam enforces it.
2. The first attempt at the `HyfaePeers` ordering mutation passed, because that
   test's only `IndexReader` **failed**, and a failing reader never replaces the
   panel — so read order was unobservable. The test gained the succeeding-reader
   case (`NodeRelayRows: 9` arrives *and* `HyfaePeers` survives the merge), after
   which the mutation fails as it should. A passing mutation run is a statement
   about the fixture, not the code. A later near-miss sharpened the same point:
   the first `deliverAsync` mutation silently edited the *op* path's handoff
   (the same line shape on a different goroutine) and the shutdown test passed
   against it — verify the mutated line is the one the test exercises before
   reading the verdict off the exit code.

**The hazard the default-on announcement exposed (fixed in ticket 04's 04d
stage, 2026-11-01).** Making the announcement default-on made a pre-existing
hazard reachable on every boot: a pin-less node's 11003 still publishes (the
boot-fallback listen), `DeliveryQueue.Enqueue` runs the immediate attempt on
its *caller's* goroutine by contract, and every one of this module's callers is
on Shutdown's path — Run waits for the relay-list leg (`<-relayListsDone`),
engine.Shutdown waits for Run. An unreachable relay at boot turned logging out
into a dial timeout (`TestInitDoesNotBlockOnPumpDials`: 5.2 s standstill,
reproduced deterministically). The fix is `deliverAsync` in
`relaylist_publish.go`: delivery is handed off per publication, what the
handoff gives up stated in the doc (a publication may be in flight when
Shutdown returns — unfixable by waiting, since the wait *is* the latency),
nothing started once the cycle is gone. All three callers converted: both leg
handoffs and Run's watermark tick, each conversion commented with which
goroutine it rescues. Pump test: 5.2 s → 0.23 s. One caveat kept honest: the
nowebrtc *full-suite* run hit the pump test's 5 s bound once in three runs
(passes standalone in both tag sets and in the plain build's full suite) —
read as suite-load timing against a wall-clock bound, not chased as a code
path.

Two doc comments written earlier in this change were also wrong and are corrected in
place: `PeerAddr`'s zero `Transport` **is** `TransportWSS` (so a transport-less
address is not "filtered out as unknown", it is silently treated as a WSS address
that no peer dialer has registered), and `SetPeerCapability`'s monotonic check
compares stamps, not a `known` flag.

## Open questions, left where they can be answered

1. **Answered (2026-11-01, ticket 04d).** The switch is wired:
   `config.mediaWebrtc.peerPlane` (own sub-flag, **default on**), forced off
   when the WebRTC tier itself is off — the disclosure relation, so a node
   that disables WebRTC also stops inviting dials — pinned in
   `wire_webrtc_test.go` (both meaning-bearing rows) and `wire_webrtc_stub.go`
   for the `nowebrtc` build. `rendezvousMod.SetPeerPlaneEnabled` is installed
   as a closure, not a captured bool, because the module's Run goroutine reads
   it. ADR 0041's claim is no longer prospective.
2. **Answered (2026-11-01, ticket 04d), with one deliberate difference.** The
   sim now touches the kind — `PersonaConfig.PeerPlane` opts a persona into the
   same `SetPeerPlaneEnabled` call the root makes, and
   `TestPeerCapabilityFabricDiscovery` proves the wire path end to end (two
   personas on a shared bootstrap hub learn each other from the wire, both
   directions). The ratchet premise is *narrower* than this question stated it:
   the switch is per-persona **opt-in in the sim**, not a world-wide default —
   existing runs announce nothing, so the "every persona publishes one 11003
   per cadence" figure ticket 07 must carry arrives only with the first
   scenario that opts personas in, which is ticket 07's own decision to make.
3. **`Indexing.HyfaePeers` counts our own announcement.** The view includes self by
   design (`HyfaePeers_IncludesOurOwnAnnouncement` pins it, because self-exclusion is
   the dialer's job) and the panel reports the view's length, so a node with three
   peers and its own announcement reads four. Either the panel subtracts self or it is
   renamed "hyfae nodes"; a panel that quietly means something else is the failure
   mode this suite exists to catch, so this wants the one-line decision, not a
   comment.
4. **Ingest is ungated on purpose** — any hyfae coordination traffic is treated as
   evidence a peer runs the client, and a stranger's announcement is accepted without
   a graph relationship. The order for later is recorded in ADR 0041: accept every
   announcement, then filter measured misbehaviour, and only under load prefer the
   follow graph / WoT — as **ranking, never as eligibility**. Anyone implementing a
   filter that gates eligibility is reading the ADR wrong.
5. **A false claim costs one dial.** Nothing yet penalises a pubkey that announces a
   relay it does not read on; the requester's own failed hop is the whole punishment,
   and `PeerRanker` (ticket 03) is where a measured penalty would go if runs show it
   matters.

## Suite status

`go test ./pkg/v3/network/ ./pkg/v3/modules/rendezvous/ ./pkg/rtc/
./pkg/rtc/relayleg/` all ok (4.21 s / 3.23 s / 8.19 s / 0.03 s);
`go test ./pkg/hyfsim/` full ok (78 s, including the two new fabric tests);
`go vet` clean on those plus `cmd/hyfae_ffi`; `gofmt -l` empty on every file
this change touched. The `cmd/hyfae_ffi` full suites pass in both tag sets
except `TestRelayModuleFfiRoundTrip`, which fails in every full run and passes
standalone in both — a pre-existing, real-network-dependent flake this change
does not touch. Updated at 04d close (2026-11-01); earlier figures are in the
section history above.
