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
   about the fixture, not the code.

Two doc comments written earlier in this change were also wrong and are corrected in
place: `PeerAddr`'s zero `Transport` **is** `TransportWSS` (so a transport-less
address is not "filtered out as unknown", it is silently treated as a WSS address
that no peer dialer has registered), and `SetPeerCapability`'s monotonic check
compares stamps, not a `known` flag.

## Open questions, left where they can be answered

1. **The switch is not wired.** `SetPeerPlaneEnabled` has no caller outside its own
   tests (`grep -rn "SetPeerPlaneEnabled" --include="*.go" pkg cmd`), so every real
   node is in the silent branch. Ticket 04d owns the flag
   (`config.mediaWebrtc.peerPlane`, default on, with the `nowebrtc` twin) and
   `rendezvousMod.SetPeerPlaneEnabled(...)` next to `startWebrtcTier`. Until then the
   ADR's claim is prospective and ADR 0041 says so.
2. **The same fact keeps `pkg/hyfsim` untouched** — nothing in that package
   references the kind, and no persona installs the switch, so the byte-identical
   fabric requirement is intact. The moment item 1 lands, every sim persona publishes
   one 11003 per cadence: that is the figure ticket 07 must start carrying, and the
   reason the ratchet is named here before it is needed.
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

`go test ./pkg/v3/network/ ./pkg/v3/modules/rendezvous/ ./pkg/rtc/relayleg/`
all ok (4.35 s / 3.53 s / 0.03 s); `go vet` clean on those three plus
`cmd/hyfae_ffi`; `gofmt -l` empty on every file this change touched. Not a
whole-tree figure: the concurrent session editing `cmd/hyfae_ffi` and `pkg/hyfsim` is
live in this working copy.
