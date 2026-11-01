# 04: WebRTC PeerDialer — direct event fetch on every tier

Status: open — stages 04a (the session layer) and 04b (the wire type, the
direct serve gate, demand dialling) landed 2026-11-01; 04c/04d, the leg and the
composition, are what stands the feature up
Blocked by: ticket 03 recommended (so the PeerManager has a real
ranking); tickets 01/02 recommended (so sessions are cheap to find)

## Problem

The direct-fetch path (ADR 0017, ticket 16) is designed, implemented and
tested — and inert: `SetDirectFetcher` is called only from
`backfill_directmode_test.go`; `PeerManager` has no production
`PeerDialer`; the engine wires only the relay-plane WSSDialer
(engine.go:1799). Meanwhile pkg/rtc already proves the transport: pion
WebRTC with a browser shim (engine_js.go), relay signaling on kind
21006, native+js parity — used for media blobs only (ADR 0038).
Generalising it into the peer plane gives direct, verified event fetch
on desktop AND wasm — the torrent-style "tracker over nostr" transfer
rung — without yggdrasil.

## Design

1. `pkg/rtc` grows a PeerConn-shaped session mode: ordered reliable
   DataChannel carrying the fetch protocol frames (ask ids → verbatim
   signed events), satisfying `PeerConn.Fetch`'s contract — every
   response content-hash/signature verified (directfetch.go's existing
   contract; a serving peer proves availability, never integrity).
2. New PeerDialer (peer.go interface) implementing Dial(PeerAddr):
   signals over the coordination/21006 fabric the media tier already
   uses; candidates ranked by ticket 03's Score.
3. Engine: instantiate PeerManager, register the dialer, and finally
   call `b.SetDirectFetcher(...)` — backfill then tries direct first and
   falls back to the relay want path on `ErrNoDirectSource`
   (backfill.go:636-660, already the designed semantics).
4. Wasm: engine_js.go seam exists; the js PeerConnection drives the
   page's RTCPeerConnection — no new browser work beyond plumbing.
5. Expected reality (ProbeLab): ~70% of pairs go direct; the rest fall
   back to the want-list path automatically. That is the point — the
   fast path opportunistic, the backbone never blocked on ICE.

## Where

- `pkg/rtc/` — session/frame layer reuse (signal.go, fetch.go, frame.go).
- `pkg/v3/network/peer.go`, `peermanager.go`, `directfetch.go` — the
  contract this implements; no changes expected beyond registration.
- `cmd/hyfae_ffi/engine.go` — composition (next to startWebrtcTier).

## Acceptance

- Two engine instances with relays *disabled* for content classes: a
  cold RequestByID resolves through a direct session, byte-identical to
  the relay path's result.
- With ICE forced to fail (LoopbackOnlyICE on one side), the same
  request falls back to the relay want path within the pending TTL.
- wasm tier runs the identical code path (engine_js shim; assert by
  build + shim-level test; live browser check noted as environment-gated
  verification).

## Tests

- Wire (doctrine 1): the two-node direct fetch above, asserting frame
  sequence and verbatim payloads byte-for-byte.
- Conformance (doctrine 2): a serving peer sending a tampered or
  wrong-id event is rejected and the next candidate tried (MaxHops cap
  respected — bounded, counted).
- Amplification (doctrine 3): signaling fan-out bounded — one fetch
  triggers offers only to the top-K scored candidates (default 3 =
  MaxHops/who-has discipline), never broadcast; assert counters.

## Implementation plan (2026-11-01)

Read first, before writing: the shape below is what the code says, not what
this ticket assumed. Three findings reshaped it.

1. **The blob ladder is the wrong dial.** `Manager.Fetch(ctx, sha, cid,
   candidates)` runs who-has → have → choose → offer → answer → ice → data
   → end: three coordination round trips before a byte moves, because a blob
   has no known holder. The peer plane's premise is the opposite —
   `DirectFetcher` asks only `PeerManager.Connected` peers, i.e. sessions
   that already exist. Riding the ladder would multiply coordination events
   per fetch (doctrine 3) for a discovery answer the ranker already has. So
   the peer plane dials: offer → answer → ice → OPEN/OK/DATA/END → end.
2. **Inbound offers are dropped today, on purpose.** `manager.go:194-197`
   accepts an `offer` only for a handle that holds a `serveSession`, which
   only exists because *we* answered a who-has. A peer dialing us has no
   such handle, so the peer plane needs its own accept path rather than a
   config flip on the blob one.
3. **Two protocols cannot share kind 21006.** `signalOps`
   (`media_signal.go:34`) is a closed vocabulary enforced at parse time, so
   new ops on 21006 are rejected by every existing node — and the media
   `MediaSignal` requires `isHex64(sha256)` on every op, which a dial
   (which names a handle and nothing else until OPEN arrives) would have to
   lie about. The peer plane therefore gets **kind 21008** (21000-21007 are
   taken), with its own p-tag/SeenOn/expiration rules copied from
   `media_signal.go` because those are the anti-reflection core, not
   blob-specific. "The 21006 fabric" in design item 2 is honoured as *the
   same relay subscription*, not the same kind: the leg stands one
   subscription over both kinds and routes inbound by `note.Kind`.

The consequence of item 1 plus `SourceSelector.Candidates` returning only
*connected* peers: with nothing dialled, direct mode is still inert after
this ticket unless something dials. So the ticket also lands the demand-dial
leg — `SourceSelector.Known` (who we could dial, ranked by ticket 03's
`PeerRanker`) and `DirectFetcher.Dial` (nil = today's sessions-only
behaviour). That is the piece ticket 16 left out, and the reason the feature
has been inert twice.

Fourth finding, not in the ticket: **the direct serve path bypasses ticket
05.** `AnswerFetch` (`peermanager.go:138-148`) reads the `ContentSource`
with no policy and no meter, so a stranger we accept a session from gets
unbounded bytes while the same stranger gets 4 MiB/hour over the relay plane.
Since this ticket is what makes a direct session reachable by anyone, the
gate has to move in with it: a `network.DirectServer` seam that composes
`ServePolicy` + `ContentMeter` + `ContentSource` (one author of the
serve/charge arithmetic, shared with `fulfiller.charge`'s rules), and
`AnswerFetch` kept as the source-and-suggest half it already is.

`PeerConn.Deliver` gets **no wire frame** in this ticket: nothing in the tree
calls it (only `directfetch_test.go`'s fake implements it), so a Deliver leg
would be speculative wire surface, which the spec forbids. The WebRTC conn
returns a stated error naming why, and the direct-delivery rung of ADR 0017
stays explicitly unwired.

Stages, each its own change so a reviewer can read one seam at a time:

| Stage | Lands | Where |
| --- | --- | --- |
| 04a | `rtc.PeerService`: dial/accept, one persistent session per peer, the frame pump, size caps, serve hook | `pkg/rtc/peer.go` + test |
| 04b | kind 21008 wire type; `DirectServer` (policy+meter+source); `DirectFetcher.Dial`; `SourceSelector.Known`; `Score = PeerRanker.Score` handoff (ticket 03) | `pkg/v3/network/` |
| 04c | the leg: one subscription over 21006+21008, signal↔note conversion, `network.PeerDialer`/`PeerConn` over `PeerService` | `pkg/rtc/relayleg/` |
| 04d | composition: `PeerManager` + selector + fetcher + `SetDirectFetcher`, the gate-checked serve hook, config flag, `nowebrtc` twin, boot proof | `cmd/hyfae_ffi/` |

Adapter placement: `pkg/rtc/relayleg`, not `cmd/hyfae_ffi`. relayleg's own
header gives the reason — "the fabric proof is worth nothing if it exercises
a copy" — and it is already the package that may know rtc, network and media
at once; `pkg/rtc` itself stays pion-and-stdlib, and `pkg/v3/network` keeps
never importing it.

Unmeasurable here, stated up front: acceptance 3's *live browser* leg (no
browser in this environment — only the build and the shim-level test), and any
after-run figure from `hyfsim run`, because no non-test hyfsim code stands an
rtc tier (`grep -rl "pkg/rtc" pkg/hyfsim` names only `webrtc_test.go`).

That last grep correction matters in the other direction too, and it is the
correction of an earlier sentence in this file, which claimed the grep was
empty: **`pkg/hyfsim/webrtc_test.go` is ADR 0038's fabric proof** — two
personas on different hubs, the shipped `relayleg.Stand`, real signaling
through real hubs, bytes on a pion channel, `get` naming `webrtc` as the
source, plus the p-scoping negative from a stranger hub. So stages 04c and 04d
are *not* confined to in-process fakes: the doctrine-1 and doctrine-3 legs of
this ticket have a real harness to ride, and extending it (a peer-plane fetch
between two personas, and the stranger hub watching 21008 the same way it
watches 21006) is the right shape for their acceptance tests. What stays
unmeasured is the browser and the simulation run, not the fabric.

### 04a — landed 2026-11-01

| File | What it now holds |
| --- | --- |
| `pkg/rtc/peer.go` (new) | `PeerService` (dial, accept, one session per peer, `Close`) and `PeerSession` (ask, pump, teardown); `peerChannelLabel`, `maxAskBytes`, `pendingFrames`, `maxPeerServe`, `ErrRefusedPeer`, `ErrPeerCapFull` |
| `pkg/rtc/peer_test.go` (new) | 13 tests: loopback dial+ask, no-rehandshake, miss-is-an-answer, bidirectional ask, serves-nothing-still-dials, ceiling refusal, a 7-row lying-server table, one-session-per-peer, serve cap, stranger's end, late candidates, unknown frame, teardown. One row of the table needs a dishonest peer, so the file writes one |
| `pkg/rtc/signal.go` | `PeerAsk` (names the *requester* — ticket 05's decision depends on who asked) and the `emitter` both planes now share |
| `pkg/rtc/manager.go` | `Manager` embeds that `emitter` (its private `emit` and its `self`/`out` fields are gone); the answer half of the wire promise extracted as `streamAnswered`, which both serve paths call; the blob plane's doc names the peer plane next to it |
| `pkg/rtc/config.go` | package doc now describes two planes over one codec. No behaviour change — no constant moved |

Decisions the plan did not settle:

1. **A session carries asks in both directions.** The plan implied one
   direction per session. It would have been simpler, and it would have
   thrown away half the value: a peer that dialled *us* handed over a working
   association, and 04c is going to register those inbound sessions with
   `PeerManager` — a `PeerConn` that can serve but never fetch would make
   every inbound dial a cost with no benefit, and the fetcher would fall back
   to the want path against a peer it is already connected to. So the pump is
   one dispatch loop: `OPEN` is an ask to answer, `OK/DATA/END` belong to the
   one ask we have out.
2. **An `ERR` frame ends an attempt, not a session** — and that had a wire-level
   consequence the first run of the tests caught. `frameSource.next` turns any
   `FrameErr` into a terminal error, which is right for a one-shot blob
   transfer and wrong for a session: routing a peer's "not held" through it
   retired the session, so three tests went red (`io: read/write on closed
   pipe` on the ask that followed a miss). An `ERR` now goes straight to the
   asker's channel, and the session stays up — which is what makes doctrine 2
   hold for a *miss* and not only for a hit. `fs.fail` still injects `FrameErr`
   into the pump's own channel, so a decode failure stays distinguishable from
   a refusal; that distinction is the reason the two channels exist.
3. **`register` is the single author of both accept-side bounds.** The first
   draft also pre-checked "already have this peer" inside `accept`; a mutation
   run (delete that clause, keep the suite green) proved the copy
   undetectable — `register` already refuses a taken peer slot — so the clause
   is gone rather than tested. `Config.MaxSessions` is deliberately *not*
   consulted on this plane: it caps two sessions per requesting peer, which
   would be looser than the one-per-peer invariant the map key enforces, and
   silently ignoring a config field deserves the sentence it now has.
   `maxPeerServe = 4` is stated next to the reason it is half the blob plane's
   8.
4. **`ServeTTL` is the idle bound in both directions.** An earlier draft let a
   session we dialled live until its transport died; that left a dialled
   session's lifetime bounded by nothing, which is the same mistake as a
   stranger holding a pion engine open on us, only self-inflicted. After an
   idle window the session retires and the next fetch re-pays one handshake —
   the blob plane's per-transfer cost, which this plane improves on rather than
   escapes, and symmetric bounds are the kind a simulation can predict.
5. **`Ask` returns unverified bytes, on purpose.** The blob plane hashes what
   it receives because a sha256 says nothing about what the bytes mean; here
   the receiver verifies the event's id and signature
   (`network.parseAndVerifyEvent`), which is strictly stronger. A second hash
   pass would be a second acceptance gate, and two gates disagree about
   nothing only while nobody edits either one.
6. **The ceiling is enforced against the promise *and* the wire:** a source
   claiming more than `maxAskBytes` is refused before a byte is queued, and
   `io.LimitReader` refuses to be bounded by that claim at all. Same reason the
   receiver checks `DATA` against the promised size before appending.
7. **A dead session answers with the reason it died** (`deadErr`), not with
   pion's closed-pipe text, and an ask drops whatever a peer queued while
   nobody was asking before sending its own `OPEN` — an honest fetch must not
   inherit somebody else's refusal.
8. **`PeerService.Close` exists** because `relayleg.Leg.Stop`'s
   drain-don't-kill reasoning does not transfer: every blob session is bounded
   by `ServeTTL` or `FetchCap`, and a pooled peer session is bounded by idle
   only, so teardown has to be stated.
9. **The candidate drainer takes no context.** The first draft started it with
   the dial's `FetchCap` context, which expires the instant `Dial` returns —
   silently un-applying every candidate that arrives after the answer, and
   candidates after the answer are the late-s gathered srflx ones, which is
   what decides whether a NAT'd pair connects. It is ticket 01's one-shot-drain
   bug re-created one file over, and no test caught it: the loopback pairs
   connect on host candidates alone, so the sessions worked and the bug was
   invisible. Found by reading my own dial path, not by a red test — which is
   why `drainCandidates` now stops on the session's own end channel and
   `TestPeerKeepsApplyingLateCandidates` exists to pin that somebody is still
   reading after the handshake. A test asserting the *mechanism* (the buffer
   drains) is all that is available without a NAT to point at; the connectivity
   consequence stays unmeasured here, and is the kind of thing only the
   ProbeLab pair counts of acceptance 3 would show.

Mutation-checked (each mutant applied, the named test run, the file restored):
`ERR` no longer routed to the asker → `TestPeerAskMissIsAnswered` fails; `DATA`
past the promised size unchecked → the lying-server row fails; `holder`'s
sender check dropped → `TestPeerIgnoresAStrangersEnd` fails; the serve cap
off-by-one, and the cap removed entirely → `TestPeerServeCapRefuses` fails;
`END` naming another ask accepted → its row fails; the one-session-per-peer
guard removed → `TestPeerOneSessionPerPeer` fails; the requester identity not
passed to the serving hook → `TestPeerAskLoopback` fails; the candidate drainer
made to stop reading → `TestPeerKeepsApplyingLateCandidates` fails. Nine
mutants, nine killed — and one earlier mutant survived (a duplicate
"already have this peer" pre-check next to `register`'s own refusal), which is
listed as decision 3 as the reason the duplicate was deleted rather than
tested: surviving meant the code held a copy of a rule instead of a rule.

Suite status: `go test ./...` exit 0, no `FAIL` line in the log; `go build
./pkg/rtc/...` clean under `GOOS=js GOARCH=wasm`; `gofmt -l pkg/rtc/` silent —
the one file it flagged mid-work was `manager.go` misaligned by this change's
own `emitter` embedding, a single hunk, and no pre-existing file was
reformatted to get there. Eleven of the thirteen tests need real pion sessions
and skip under js/wasm for the reason `manager_test.go` already carries; the
two that bound sessions without a transport (one-per-peer, serve cap) do not
skip, so wasm still exercises the accept-side arithmetic. Unmeasured, still:
any relay in these tests (the bus stands in), any browser, and any `hyfsim
run` figure.

For the next stages, from the shape of this one: an outbound peer offer carries
**no `SeenOn`** (nothing was seen), so 04c must fan it to its own subscription
relays exactly as a who-has is fanned; sessions retire on their own, so a
`PeerConn` must re-check for a live session rather than assume the one it
cached; and the serve hook hands its installer a `(requester, id)` pair, which
is where 04d bolts ticket 05's `ServePolicy` + `ContentMeter`.

### 04b — landed 2026-11-01

| File | What it now holds |
| --- | --- |
| `pkg/v3/network/peer_signal.go` (new) | `KindPeerSignal` (21008), `PeerSignal`/`ParsePeerSignal` over the ops `{offer, answer, ice, end}`, one p tag always, `h` + the inherited `SignalExpirationTTL`, no `x` |
| `pkg/v3/network/peer_signal_test.go` (new) | 6 tests: the relay-visible tag census, a round trip through all four ops, "exactly one recipient on every op", the two closed vocabularies rejecting each other's kind in both directions, the From-lie, and a test pinning that 21006/21008 are *not* coordination kinds |
| `pkg/v3/network/directserve.go` (new) | `DirectServer` (policy + meter + source + peer pool), `ServeFetch` returning `(io.ReadCloser, size, error)`, `ServeDeclined{Reason, Verdict}`, and `meteredBody` — the reservation as a `ReadCloser` |
| `pkg/v3/network/directserve_test.go` (new) | 9 tests (one a 5-row table): verbatim serve and byte count, the no-gate posture, the policy never consulted for absent content, the gate's own answer, windowed bytes-metered-at-`Close` (mid-read, unread, twice-closed), uncapped-serves-touch-nothing, a spent window, a nil source |
| `pkg/v3/network/directfetch.go` | `Fetch` is now two legs over a `fetchAttempt` (one hop budget, one tried set, one verification path); `visit` dials on demand and evicts on a stated death; `addressOf`; `tryPeer` is gone, folded into `visit` where the three failure classes get separate answers |
| `pkg/v3/network/directfetch_dial_test.go` (new) | 8 tests: dial-a-peer-with-no-session (plus pooling and no re-dial), never-dial-when-a-session-answers, dials-bounded-by-MaxHops (5 candidates, 3 dialled), a-failed-dial-costs-a-hop (both budgets), an-unaddressable-peer-costs-none, evict-when-told-gone, keep-when-refused, keep-when-bytes-are-bad, follow-a-suggestion-into-a-dial |
| `pkg/v3/network/sourceselector.go` | `Dialables` (the host's address book, nil = yesterday), `Known()` (sessions ∪ dialable, ranked once), `rank` as the single sort author; `Candidates` unchanged in meaning |
| `pkg/v3/network/sourceselector_test.go` (new) | 5 tests: union and de-dupe, undialable addresses dropped, addresses ranked *against* sessions by the ranker, nil-Dialables equals `Candidates`, and `Candidates` never leaking a dialable |
| `pkg/v3/network/peermanager.go` | `AnswerFetch` is a two-line shim over an uncapped `DirectServer`; `declineFetch` extracted as the one author of the decline-with-suggestion rule; `CanDial` |
| `pkg/v3/network/peer.go` | `ErrSessionGone`; `PeerAddr.Addr` documented as legitimately empty for `TransportWebRTC`; the stub-era header and `PeerConn`'s blob-only `Fetch`/`Deliver` docs brought up to date |
| `pkg/v3/network/serve_policy.go`, `fulfiller.go` | `legacyServing` — the pre-gate posture spelled once, called by `fulfiller.ask` and by `DirectServer` instead of being written twice |
| `docs/adr/0023-custom-kinds-registry.md` | rows for 21007 and 21008, plus the second finding below |

Decisions the plan did not settle:

1. **The receiver does not re-check the sender's recipient rule.** `SignedNote`
   refuses a peer signal that does not name exactly one recipient;
   `ParsePeerSignal` deliberately does not test it. A node that dropped a
   correctly-signed offer because a relay had mangled its tags would lose a
   session over metadata no safety claim rests on — and by the time the event is
   in hand, "p-tagged to me" is what *made* it arrive. `MediaSignal` applies the
   same asymmetry, which is the evidence that it is a rule rather than an
   oversight here.
2. **21008 is not in `IsCoordinationKind`/`CoordinationKinds`, on purpose**, and
   `TestPeerSignalIsNotACoordinationKind` pins the absence rather than trusting
   a comment. Those lists stand up the responder leg's subscription and the
   Mirror's no-re-broadcast rule; the rtc leg subscribes 21006 and 21008 itself,
   so listing either would hand the same events to two consumers. 21006 was
   already absent — the precedent existed before the need did, which is worth
   knowing because the obvious "fix" (add the new kind to the list, it looks
   like an oversight) is the bug. The cost of getting that wrong is worse than
   double-delivery, and this is where it is recorded: `Subscriber.ingest`'s kind
   switch has no `default` guard, so a kind it does not name falls through to
   `store.Put`, `mirror.Offer`, *and* the caller's delivery queue — one
   subscription listing 21008 would turn ephemeral ICE candidates into stored,
   re-gossiped notes in the feed. What protects the plane is that nothing stands
   such a subscription: the production subscriptions are
   `Filter{Kinds: CoordinationKinds()}` (`engine.go:2062`) and the per-module
   kind lists from `Engine.SubscriptionFilters`, REQ filters AND their fields per
   NIP-01 so a `#p`-scoped kind-4 DM sub cannot match 21008 either, and the rtc
   leg rides its own `Filter{Kinds: []int{KindMediaSignal}}`
   (`pkg/rtc/relayleg/leg.go:152`) — the shape 04c copies for 21008.
3. **`AnswerFetch` became a call to `DirectServer` rather than a second
   implementation.** That removes the "second, parallel serving mechanism" its
   own doc comment warned about, and it decided the nil-`Policy` posture: an
   uncapped `DirectServer` answers exactly as `AnswerFetch` did, so the plane's
   shipped behaviour is preserved and a host opts into the gate by passing the
   policy it already gave its fulfiller. The three `TestAnswerFetch_*` tests
   passed unedited across the rewrite, which is what made that claim checkable
   rather than asserted.
4. **Bytes are metered at `Close`, not at the promise.** The relay path can
   refund synchronously — `fulfiller.charge` knows the moment a send failed. On
   this plane the puller is rtc and it may stop early or be refused by its own
   size ceiling, so `meteredBody` counts what was read and hands the rest back
   when it is closed; the *item* comes back only if nothing was read, since an
   event of which any byte left has been served. The ceiling case is the common
   one: a trusted peer (uncapped by policy, so unbooked) versus a `maxAskBytes`
   the rtc layer enforces alone.
5. **A hop is spent on work, not on knowledge.** A peer with neither a session
   nor an address costs nothing (that is the bare-`PeerID` suggestion case the
   old code already guarded); a dial that fails costs a hop, because the
   signalling it sent was real. The consequence, asserted with five dialable
   candidates and a budget of three: **the amplification bound covers dialling,
   not just asking** — otherwise the address book is a fan-out with a bound on
   the wrong thing.
6. **`ErrSessionGone` instead of "evict on any error".** The naive rule
   (`conn.Fetch` failed → drop the session) is wrong on this plane in a way only
   ticket 05 makes visible: a serving gate with a window in it refuses an ask on
   a perfectly healthy session, twice an hour, forever. So the implementation
   says which it was — and the mid-stream read failure, which cannot be a policy
   answer, evicts on its own. Unverified until 04c: the real adapter must
   actually wrap its dead-session errors with this sentinel, or the eviction
   never fires in production and no test in *this* package can tell.
7. **`Known` ranks addresses *against* sessions; `Candidates` stays blind to
   them.** One Score over one list lets ticket 03's ranker say "dial her before
   you knock on the neighbour you have had open since boot", which is the
   honest ordering; keeping `Candidates` connected-only is what lets the fetcher
   try the cheap rung first, and `TestSourceSelector_CandidatesIgnoresDialables`
   is the test that keeps that boundary from being "tidied up" later.
8. **An address nobody can act on is not an address** (`CanDial`), filtered in
   `Known` and re-checked in `addressOf`, because otherwise the answer to
   "could we reach her" depends on which question was asked first.
9. **The address book hangs off the selector, not the fetcher** — the stage
   table's `DirectFetcher.Dial` landed as `SourceSelector.Dialables`. Not
   tidiness: `Known` has to rank dialables *against* sessions by `Score`, and if
   the book lived on the fetcher that ranking would have to be rebuilt there,
   giving the package two sorters that can disagree about who is first — the
   exact failure `rank` was extracted to prevent. The fetcher asks one question
   (`addressOf`, which consults the same `Dialables` under the same `CanDial`
   rule) and dials through `PeerManager.Connect`, which is where the pooling and
   the dialer lookup already live — so a `Dial` closure on the fetcher would have
   bought a second route to the same call, plus an address book in a type that
   does not rank anything.
10. **The stage table's fifth item — "`Score = PeerRanker.Score` handoff
    (ticket 03)" — needed no code in this stage, and adding any would have been
    wrong.** The seam already shipped with ticket 03 and is tested there
    (`peerrank_select_test.go` assigns `s.Score = rank.Score`, twice, with an
    absent ranker as a third case); `SourceSelector.Score` was built as a swap-in
    field back in ticket 16. The *production* assignment is not this package's
    business either — it happens where both objects are constructed, which is
    `cmd/hyfae_ffi` in 04d, next to the `ServePolicy` that same stage must hand
    to `DirectServer`. Recorded so 04d does not read the row as unfinished work
    and build a third way to connect two values that are already connected in
    every place that owns them.

Two findings outside the code:

- **21007 was never in the kinds registry.** `KindReferral` shipped with ticket
  02 and reached ADR 0023 only when this stage went looking for a free number —
  the same invisibility the ADR's own renote describes for 21003/21004/21005,
  one ticket after that note was written. Both rows are in now.
- **The seeder module's kinds (20094, 10094, 30094) are also unlisted**, in a
  subsystem nothing here reads. Recorded in the ADR, not fixed: classifying
  three kinds written by another module is a decision this ticket is not
  competent to make, and quietly filing them under a guess would make the
  registry less trustworthy than an admitted gap.

Mutation-checked (each mutant applied by script, the named test run, the file
restored): 20 mutants, 20 killed — the recipient rule, the closed vocabulary,
the From stamp, the two p tags, listing 21008 as a coordination kind, the policy
check ignored, the meter charged for an uncapped answer, `Close` made
non-idempotent, the promise metered instead of the bytes, the item refunded
regardless of delivery, a spent window serving anyway, a failed dial free, an
unaddressable peer charged, a dead session kept, a refusal killing a session,
the dial leg removed, the two legs merged, the hop budget ignored, an undialable
address listed, and dialables leaked into `Candidates`.

**One mutant survived the first pass**, and it is the most useful thing in this
section: merging the two legs (dial-first) left
`TestDirectFetcher_NeverDialsWhenAStandingSessionCanAnswer` green, because its
fixture had one session and one address, no Score, and `bob` sorts before
`carol` — the test passed on alphabetical luck and asserted nothing about
ordering. The fix was in the test, not the code: the address-booked peer now
carries measured serving history (so she is genuinely first in `Known()`, which
the test asserts about the *fixture* before it asserts anything about the
fetcher), and the two peers hold two different events so the answer identifies
its author. The same test then also checks the flip side — the content bob does
not hold costs exactly one dial — because a version of it that never dialled
anyone would have passed the first half.

Suite status, reported in both runs rather than the convenient one:
`go test ./pkg/v3/network/` clean, `go vet` clean,
`GOOS=js GOARCH=wasm go build ./pkg/v3/network/` clean; `gofmt -l` silent on
every file this stage touched (the one file it flagged was
`sourceselector_test.go`, new in this change and fixed; the ~10 pre-existing
dirty files in the package were left alone). The first full `go test ./...` had
**one** failure — `TestInitDoesNotBlockOnPumpDials`
(`cmd/hyfae_ffi/engine_test.go:1524`, "ShutdownEngine blocked behind an
in-flight pump start — the mid-dial shutdown handshake broke", 5.24 s). The
second full run, taken after every edit in this change was in place, had no
`FAIL` line anywhere and passed that same package in 19.2 s; the failing test
also passed twice solo (`-run TestInitDoesNotBlockOnPumpDials -count=2`) on this
change. Nothing 04b touched is on its path: `cmd/hyfae_ffi` builds no production
`PeerDialer` and no `DirectServer` (both arrive in 04d), and the only behaviour
it could observe is `fulfiller.ask` delegating its yes-branch to `legacyServing`
— which is the deleted five lines moved verbatim, field for field. So this reads
as a timing-sensitive shutdown test that lost a race once, not as this stage's
breakage; recorded here anyway, because "the suite is green" written over a run
that was not green is how a flake becomes invisible until it is a regression.
Unmeasured, still: any wire — there
is no relay and no pion session in these tests, so what 21008 looks like
crossing a hub is 04c's fabric proof; the p-scoping of the new kind against a
stranger hub, likewise; and anything a `hyfsim run` figure would say, since the
plane has no production dialer until 04d.

Open question for 04c, recorded rather than resolved: **a decline-with-
suggestion cannot cross the peer wire today.** `AnswerFetch` produces
`NotHeldError{Suggest}`, `DirectFetcher` acts on it, and `rtc`'s `ERR` frame
carries a free-text reason and nothing else — so a peer that dials us learns
*that* we declined, not *who to ask next*. Two honest shapes, and the choice
belongs to whoever is writing the adapter, not to this stage: give the ERR frame
a machine-readable `suggest` field and let `pkg/rtc` define its own refusal type
that the adapter maps to `network.NotHeldError` (a wire change, one field,
currently demanded by no other rung), or accept that suggestion-hopping is an
in-process capability and say so in ADR 0017's own text. What would be worst is
smuggling it through the reason string.

