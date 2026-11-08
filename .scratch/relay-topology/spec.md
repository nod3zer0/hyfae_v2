# hyfsim on a real relay fabric — testing rendezvous at scale

Status: open

## Problem

The network substrate — rendezvous/convergence, topic→relay signaling
(kind:30002, ADR 0013), wantlist backfill (ADR 0015/0017), watermarks —
has unit tests and an in-memory multi-relay hub inside
`pkg/v3/network/e2e_test.go`, but **no run has ever exercised it with
real traffic**. hyfsim runs 50 real engines over one `enginetest.FakeNetwork`
single bus; `world.go` builds each persona's `NetworkView`/`ConnectionManager`
only to satisfy the relay-host interfaces, pinning them to "a permanently
unreachable relay" and routing every actual byte through the FakeNetwork
publisher. Everything the thesis claims about relay self-organization is
currently evidenced by unit tests of parts, never by a whole running at
scale.

## Verified starting point (2026-10-22)

- Production composition root: `cmd/hyfae_ffi/engine.go` —
  `newNetworkPublisher(pubkey)` owns `NetworkView`, `ConnectionManager`,
  `social.FollowGraph`, `DeliveryQueue`, `Convergence`; registers the real
  `network.WSSDialer` through the injectable `peerDialer`; publishes via
  the resulting `EnginePublisher`.
- `pkg/testbench/localrelay.Start("127.0.0.1:0")` runs a real khatru
  relay (slicestore) on an ephemeral port; the testbench e2e harness
  already dials one.
- `network.DefaultBootstrapRelays` points at three internet relays — a
  sim run must never touch them; views must be seeded with localrelay
  URLs only.
- The rendezvous module exposes `coverage.get` (following × relay-lists
  coverage ratio, perRelay[]) and `wantlist.broadcast`.
- hyfsim's `PrepareRun` is used by the whole test suite and relies on
  FakeNetwork's synchronous delivery.

## Design decisions

- **D1 — Real relays, local sockets.** The fabric is N in-process
  `localrelay` hubs on 127.0.0.1 ephemeral ports: real websocket wire,
  no external network, restartable determinism.
- **D2 — Opt-in, config-gated.** `net: relay` in the run config switches
  the publisher path; the default stays FakeNetwork so every existing
  test and run keeps synchronous delivery. No global rewrite.
- **D3 — Per-persona production composition.** In relay mode each
  persona gets the FFI root's shape: own Rendezvous/NetworkView/
  ConnectionManager (WSSDialer registered), FollowGraph, DeliveryQueue,
  Convergence, EnginePublisher — seeded with its pinned localrelay URLs,
  no bootstrap relays.
- **D4 — Topology in config.** relay count + persona→relay pin map, with
  one default topology: two community relays plus one bridge relay, seed
  follows crossing them (the factcheck3 cast reused).
- **D5 — The measurements are the point.** Report section: per-persona
  `rendezvous.coverage.get`, per-relay stored-event counts, cross-relay
  delivery lag (publisher's act turn vs the reader's first feed
  sighting), wantlist/backfill traffic, and — the ADR 0035 loop closing —
  whether kind:30007 attachments reach non-attacher readers across
  relays.
- **D6 — Deterministic relay faults.** `relayfault.go` decorates the real
  WSS dial/connection boundary. Scenario beats support stop/start, delay,
  deterministic per-direction drop, partition/isolation and heal. Hubs retain
  their stores, so reconnect tests exercise history recovery rather than a
  fresh empty relay. An omitted `peerHub` is the wildcard; hub indexes refer
  to configured relay order. See `relayfault_test.go` and
  `cmd/hyfsim/relayfaults.yaml`.

- **D8 — Relay-set migration is content migration too.** `relay.add` pins and
  connects the destination, then targeted redeliver copies the author's own
  recent signed history only to that destination. `relay.remove` completes
  the cutover; readers learn the replacement NIP-65 list through the ordinary
  pump and recover old posts through historical reads/backfill. The migration
  scenario separately asserts original, destination and unrelated hub stores,
  proving this is not publish-everything-everywhere. `RelayFabric.PostPlan`
  records the measured author-scoped read topology alongside hub ledgers.
  Dynamic scripted `follow.add`/`follow.remove` exercises actual replan.
- **D7 — The fabric must be able to *fail* a subscription.** Ticket 04's
  run turned the sim's most valuable output into a negative result: the
  control-plane REQ planned nothing, so every node read only its own hub.
  The sim therefore mirrors the app's pump shape exactly — same directive,
  same replan trigger — and reports each node's control fan-out
  (`hubs per node`), so a future narrowing shows up as a number in the
  report rather than as a run whose results look fine. See ADR 0036.

## Success

A scripted (no-LLM) smoke proving cross-relay delivery through real
sockets; a rendezvous verification run whose numbers (coverage ratio,
lag, backfill volume) enter the thesis as the substrate chapter's
evidence; check-attachment federation (ADR 0035) demonstrated over the
real wire, not the FakeNetwork.

All three were met by tickets 01-05 and are in the repo: the scripted
fabric tests (`pkg/hyfsim/relayfanout_test.go`, `relayverify_test.go`),
the verification run (`runs/relayverification`, ticket 03), and the
fabric runs with their numbers (`runs/relayrun` for the pinned-plan
before-figure, `runs/relayfanout` for the graph-scoped after-figure -
cross-hub attachments 0 -> 5,904, check-reach 3/68 -> 98/100). What
remains open is the half this spec deliberately excluded: content a
reader can only get by pulling, which is ticket 06.
