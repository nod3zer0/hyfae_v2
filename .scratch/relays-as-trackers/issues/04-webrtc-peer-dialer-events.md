# 04: WebRTC PeerDialer — direct event fetch on every tier

Status: 04d landed 2026-11-01 — the composition, the switch, and both fabric
proofs are in; what remains of this ticket is the run-side evidence (ticket 07
owns the figures) and the decisions recorded at the end of the 04d section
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

Open question for 04c, recorded rather than resolved **(resolved in 04c below,
shape one — with the reasoning reversed once in review, recorded there because the
first answer was written down and argued for)**: **a decline-with-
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


---

## Stage 04c — the leg carries both planes (landed 2026-11-01)

What the stage had to make true: a node that dials peers and a node that answers a
dial speak 21008 over the same subscription, signer and pumps that already carry
21006, and a refusal arrives on the fetch side as a *type* the fetcher can branch on
rather than a sentence it would have to read.

### Decisions this stage had to make

1. **The `ERR` frame grew two fields, and the first draft of this ticket argued
   against both.** The reversal is worth recording because the wrong argument was a
   good-looking one: a suggestion seemed pointless because "the fetcher's candidate
   list already contains every peer it has an address for". That is true and
   irrelevant — the marginal candidate on this plane is not free, it is the peer nobody
   is connected to yet, and reaching it costs an offer, an answer and a trickle
   exchange through a hub. A name that moves that peer from sixth to first is the
   difference between a hop and five. The correction was made in review of this stage;
   no name goes with it, because the reviewer did not make the argument I was wrong
   about.

   What did *not* change is what the field may claim. `declineFetch` picks the first
   connected peer that is not the asker, in the order a map range happens to give, and
   reads no holdings index of any kind, so a suggestion means "I can reach this one" —
   ADR 0017's *might* — and never "this one has it". `directfetch.go`'s queue-jump
   comment used to say the peer had "specific, current knowledge"; it now says what is
   actually true, because a comment that asserts knowledge the machine does not have
   is how the next stage comes to depend on it.

2. **`Refusal` stays three fields: `Code`, `Reason`, `Suggest`.** Three codes, each
   with a producer in this tree — `not_held` (we do not have it), `declined` (we do,
   and will not hand it to you on this ask), `unavailable` (this node serves nothing,
   or the event is past the ceiling) — and no fourth. A vocabulary with a code nobody
   emits is a claim about a state the machine cannot reach, which is the same objection
   this ticket raised against speculative wire fields in the plan.

3. **The suggestion is shape-checked at the frame boundary, in both directions.**
   64 lowercase hex or nobody was named. Lowercase-only rather than the network
   package's hex64 is deliberate: a suggestion is consumed by comparing it byte for
   byte against peer ids this node holds, every one of which is lowercase, so an
   uppercase one would be accepted at the wire and then match nothing forever — the
   worst possible outcome, since it looks like a miss. `EncodeRefusal` drops a
   malformed suggestion and `DecodeFrame` drops it again; the decode gate is the one
   that matters (a stranger's bytes), the encode gate is the one that stops *this* node
   emitting a suggestion its own table could never match.

4. **One subscription, two kinds, one router.** A second subscription would be a
   second REQ per relay per node answered with the same events, and a second place to
   get the anti-reflection rule right. The isolation that matters is the kind list, not
   the connection: a node that runs no peer plane never subscribes 21008, so an offer
   cannot reach it, summon anything on it, or cost it a byte. `dispatch` routes on
   `note.Kind` and nothing else, which is total because the two op vocabularies are
   closed and disjoint — no payload parses under both.

5. **Two pumps over one `pumpPlane`.** The planes' channels stay separate because a
   peer-plane burst (an offer plus every gathered candidate) arriving during a media
   transfer is exactly the interleaving a shared buffer gets wrong, and the one signal
   that cannot be re-sent is an ICE candidate — trickle has no retransmit. What is
   deliberately not duplicated is the sign-and-publish sequence and its three log
   lines, because a second copy of those is where a fix lands on one plane and not the
   other.

6. **The peer plane's empty-provenance rule is the opposite of the blob plane's, and
   the difference is the p tag.** On the blob plane an un-sourced non-who-has is a bug
   and gets dropped, because those signals fan to a candidate set and publishing one
   somewhere speculative hands a stranger's SDP to a crowd. On the peer plane every
   signal carries exactly one addressee before it leaves the package, and a dialer's
   own offer *and* its trickle candidates legitimately carry no provenance — nothing
   was seen yet. Dropping them would not refuse a fetch; it would silently prevent the
   session from ever connecting.

7. **`Leg.Stop` cancels a leg context, and only the peer plane needs one.**
   `PeerDialer.Dial(addr)` takes no context, and a peer session we dialled has no
   `ServeTTL` or `FetchCap` of its own — outliving its first ask is its purpose. So the
   leg owns the only thing that can end those sessions, and `Stop` kills it. Blob
   sessions do not ride on it; each already ends inside its own deadline, which is why
   `Stop` has always been able to leave transfers in flight.

8. **The adapter produces `network`'s types, and that is the whole file.**
   `relayleg.PeerServe` maps `*network.NotHeldError` → `not_held` (carrying the
   suggestion) and `*network.ServeDeclined` → `declined` with the verdict word beside
   the policy's own reason; `fetchError` maps `rtc.ErrSessionClosed` → a wrap of
   `network.ErrSessionGone` (both wrappings kept, so the pool matches on one and a log
   line reads the other), a refusal → `*network.NotHeldError` / `*network.ServeDeclined`
   with `VerdictUnknown`, and anything else → unchanged. Without the first half, a host
   wiring this plane ships a peer plane whose refusals all arrive codeless: the
   fetcher's `errors.As` never fires, and a spent welcome window looks exactly like a
   peer who never heard of the event. Nothing on the wire would show it.

9. **`Deliver` states that there is no unsolicited-note leg, and returns no nil.**
   `network.PeerConn` demands an error rather than a silent success for exactly this
   case. Inventing the leg would need its own op vocabulary, its own flood bounds and
   its own privacy argument, and nothing in this tree asks for it yet.

10. **`PeerDialer()` returns nil rather than a dialer that always fails.**
    `PeerManager.Register` keys by transport, so a nil there is a panic in the pool —
    and the check is the same condition as the flag that stood the plane, seen from the
    other end. A dialer that always errored would instead look like a node that tries
    and fails.

### A reach limit found while writing this, deferred deliberately

The leg's subscription is `GraphScoped`, which is a *planning* directive: it adds the
outbox relays of the pinned set and the authors this node follows. So **a dial can only
ever be initiated toward a peer that shares at least one hub with our plan** — a
referral-named stranger we do not follow is not listening anywhere we publish, in
either direction.

It is the initiation and not the conversation that is limited: every reply rides the
relays its request arrived on, which are by construction a subset of the relays our own
ears are already on. The gap is total for a graph-disjoint peer only because
`PeerAddr.Addr` is legitimately empty on this transport, so the relay plane is the only
rendezvous there is.

Two candidate fixes were weighed and neither is taken here: `FallbackToBootstrap` on
the shared filter (it silently widens the **media** plane's REQ set as a side effect of
a peer-plane flag, which is an amplification change smuggled into a config flip), or a
second, differently-planned 21008 subscription (correct scoping, at the cost of the
one-subscription decision above). The referral — kind 21007, the thing that would say
*where* to listen — is the data that should decide this, and 04d is the first stage that
holds one.

### What is tested, and what it was shown to be able to fail

`pkg/rtc`: 32 top-level tests, 4.29 s. New since 04b: the ERR frame's code and suggestion in both
directions (`TestRefusalCodeRoundTrips`, `TestRefusalSuggestIsShapedBeforeAnyoneDialsIt`,
including a pre-code frame decoding as "" rather than as a kind), a refusal crossing a
live pion session with its kind intact through the wrapping a composition root writes
(`TestPeerRefusalNamesItsKind`, 4 cases), and an ask on a closed session stating its
death instead of returning `(nil, nil)` (`TestPeerAskOnAClosedSessionStatesItsDeath`) —
that last one was a real bug found while writing the adapter's eviction rule, not a test
written around behaviour.

`pkg/rtc/relayleg`: 17 tests, of which 14 are new. `TestFetchErrorSeparatesADeathFromADecline`
is the one that pays for the file: a healthy session that was refused must not match
`ErrSessionGone`, or every refused fetch costs the pool a handshake to rediscover a peer
that was perfectly reachable. `TestDispatchRoutesByKindOnly` proves the router hands a
21008 offer to the `PeerService` (a session appears) and that a media payload cannot
reach it. `TestSubscriptionKindsIsolatesThePeerPlane` is the externally visible half of
the isolation claim: the REQ a media-only node sends does not name 21008.

`pkg/hyfsim/pescoping_test.go` — `TestPeerSignalFabricPScoping`, 1.6 s, against three
real khatru hubs:

```
21008 on the stranger's hub: unfiltered=1 #p=ivo=1 #p=nils=0
```

The shape is the point. mira signs one offer to ivo and publishes it to **all three**
hubs, including nils's home, and the three watchers all sit on that one hub. Two of them
are `#p`-scoped, differing only in the pubkey inside the filter. So the zero is not "the
note never arrived" — the unfiltered watcher on the same hub counted it, and the
addressee's filter on the same hub matched it. An earlier draft of this test would have
homed the stranger on a hub nobody published to, which produces the same zero for a
reason that has nothing to do with the p tag: a hub that receives nothing fails every
filter equally. That trap was found while arguing about the `GraphScoped` limit above,
which is the one useful thing to say about an ordering mistake.

Mutation runs (each reverted): deleting the decode-side shape gate makes
`TestRefusalSuggestIsShapedBeforeAnyoneDialsIt` fail on the uppercase case; dropping the
suggestion in `fetchError` makes `TestFetchErrorCarriesASuggestionAsItsOwnType` fail;
re-addressing the fabric test's offer to the stranger fails the addressee control while
the unfiltered watcher keeps counting.

### Cut, named and dated

**04c ships a wire kind whose scoping is proven and whose consumption is not.** The
persona-to-persona fetch — mira holds an event, ivo dials her over 21008 and takes it
through `Backfill`'s direct rung — is not in this change, because standing it needs the
composition (`PeerManager` + the ranked `SourceSelector` + `DirectFetcher` +
`SetDirectFetcher` + the gate-checked serve hook) and that composition must be the one
the app root runs. A harness that assembled its own copy would be testing the harness,
which is the reason `relayleg` exists as a package at all. It is 04d's deliverable.

Also untested by this change, so nobody has to rediscover the list:

- the adapter's **success path**: `peerConn.Fetch` returning bytes, and
  `PeerDialer.Dial` succeeding, need a live session, and a live session through a stood
  leg needs the 04d composition. Its error table is tested case by case, which is the
  half that was easy to get silently wrong. *(Superseded the same day: the claim was
  wrong about what a live session needs — see the follow-up below.)*
- `Leg` exposes no read side, so "the addressee's leg received it" has no observation
  point from `pkg/hyfsim` — `dispatch`, `peers` and `peerOut` are unexported and
  reachable only from in-package tests. The honest place to add one is ticket 08's
  diagnostics surface, where a read side of the leg is product rather than a test hook.
- the `suggest` path end to end: nothing in this change has a live `PeerManager` pool to
  suggest from, so the field ships produced-by-one-call-site and consumed-by-one-call-
  site with no run in between.
- any `hyfsim run` figure: the plane still has no production dialer.

### Suite status

`go test ./pkg/rtc/ ./pkg/rtc/relayleg/ ./pkg/v3/network/` — all ok (4.29 s / 0.01 s /
4.39 s), and `go vet ./pkg/hyfsim/` clean with the new test present. `gofmt -l` empty on
every file this stage touched.

A full `go test ./...` was deliberately **not** run as this stage's evidence: a second
live session is editing `pkg/hyfsim`, `pkg/pinstore`, `pkg/localrelay` and
`cmd/hyfae_ffi` in this same working copy while 04c was being written, so a whole-tree
result could not be attributed to either change (one unrelated package failed mid-session
and passed later with no edit from here). The green claim above is scoped to the three
packages this stage touched plus the fabric test it adds.

## Stage 04c review follow-up (landed 2026-11-01)

A read-only audit of the stage above turned up six findings. Five were real; all five are
fixed here. The sixth was a code suggestion, and it is rejected below with its reasoning,
because the reasoning is the kind that gets adopted on authority rather than on a grep.

The pattern in the five is worth naming before the list: **the code was mostly right and
the prose was wrong.** Four comments described a teardown mechanism that `pkg/rtc` does
not implement, one described a capability nothing in the tree delivers, and one test was
named for a guarantee it could not fail to hold. That is the same failure as the
`directfetch.go` comment this stage rewrote — prose asserting a machine property the
machine does not have — arriving a second time in the same change, which is the argument
for grepping a claim out of the file it lives in rather than trusting how it was arrived
at.

1. **The leg context ends no sessions.** `leg.go` (the `ctx` field, and `Stop`'s closing
   line), `peerconn.go` (`PeerDialer`'s doc) and `TestPeerLegCancelsItsContext`'s
   rationale all said sessions the dialer opened are children of the leg's context, and
   that the context is "the only thing that can end one". It is not: `PeerService.Dial`
   wraps the passed ctx in a `FetchCap` timeout it cancels itself and starts its pump on
   `context.Background()`, so the ctx is never stored on a session. What ends them is
   `PeerService.Close()`, which closes everything in `p.live` — and a dialer-opened
   session *is* in `p.live`, because `Dial` registers before the handshake completes, so
   in-flight dials are covered too (their `<-s.done` arm returns). The context's real jobs
   are narrower: abort a handshake in flight, and make a dial attempted after `Stop` fail
   at once. Kept, and now stated as such. This mattered forward rather than
   cosmetically: 04d's likeliest refactor gives `PeerService` a lifetime of its own, at
   which point a per-leg `Close` stops existing and the four comments would have pointed
   the next reader at a safety net that was never there.

2. **The teardown claim is now tested where it can fail.**
   `TestLegStopEndsADialerOpenedSession` dials for real, stops the leg, and asks the
   adapter — through `Fetch`, the path the fetcher uses — whether the session is dead.
   Mutation: replacing `peers.Close()` with `if false` fails it with *"a session that
   outlived its leg answered `<nil>`"*, which is the truth and the whole reason the
   assertion exists. The test it replaces asserted only that a context it had installed
   itself was cancelled, and stayed green while every pion engine leaked.

3. **The success path is tested, and the claim about a live session was wrong.** A leg
   pair (`dialPair`) stands in-process with each leg's `peerOut` fed to the other's
   `Ingest` — the same ferry `pkg/rtc/peer_test.go` uses, wrapped in legs because the
   dialer and the adapter do not exist inside `pkg/rtc`. `TestPeerDialerStandsAUsableSession`
   dials with a **decoy address** in the addr, fetches, and compares bytes; the assertion
   says what it proves (the address was not *needed*) and what it cannot (that it is never
   opened — a dialer trying both would pass). The pair runs in ~10 ms, so the earlier
   "needs the 04d composition" was wrong: it needed two legs and a ferry, not the
   composition. Skips on `js`, as `pkg/rtc` does.

4. **`peerConn.Peer()` asserted a capability the tree does not have.** A session accepted
   from an inbound offer becomes findable by `Connected(peer)` only once something calls
   `PeerManager.Register`, and `Register` has **no non-test caller anywhere in `pkg` or
   `cmd`** — same for `PeerManager.RegisterDialer`, `relayleg.PeerServe` and
   `Leg.PeerDialer`. So today a peer who dialled *us* appears in neither of the
   selector's queues and our own fetches never think to ask them: not an error, just
   `ErrNoDirectSource`. The doc states the tense and names the missing bridge instead of
   describing it as present.

5. **The suggested pubkey crossed the wire twice, and the duplicate was unread.**
   `refusalOf` set `Reason: notHeld.Error()`, whose text ends `"suggests <hex>"`, beside
   `Suggest: <hex>` — the same key as a field and as prose, which is the reasoning
   `Refusal.Error()` already applies to that key one file over. Worse, the only consumer
   drops it (`fetchError` rebuilds a `*network.NotHeldError` from `Suggest` alone), so the
   duplicate was not even read. Now the reason states the fact without the key, and the
   table gained an inverse assertion: `wantNoReason` pins that the hex does **not** appear
   in the reason. Mutation: restoring `notHeld.Error()` fails
   `TestRefusalOfIsTheWholeMapping/a_decline_that_names_someone`. The adjacent
   overstatement — "the policy's own Reason verbatim", beside code that prepends
   `Verdict.String()` — is corrected in the comment rather than the code, and the comment
   now states why this plane departs from `DirectServer`'s verbatim rule (the frame has no
   verdict field and `declined` covers both wait and give-up) and what that costs (the
   asker gets the peer's verdict as prose it cannot switch on).

6. **A test renamed to what it proves.** `TestPeerDialerNeverConsultsTheAddr` was built on
   `&Leg{}`, so `dialPeer` returned `ErrNoPeerPlane` *before reading any field of the
   addr* — an implementation dialling `addr.Addr` would have failed there identically, and
   the empty-peer assertion could not fail either (rtc refuses an empty pubkey too). It is
   now `TestPeerDialerReportsAMissingPlane`, keeping only the assertions that hold, with
   the weaker reason for the empty-peer case written down; the address question moved to
   test 3, where a real dial can answer it.

**Rejected: the `suggested == PeerID(ReasonExhausted)` guard in the fetcher's
queue-jump.** Offered as a fix for a third producer of `*NotHeldError` that parses a
reason string into `Suggest`. That producer is not in this tree — `grep -rn "fetchFrom"
--include="*.go" pkg cmd` and `grep -rn "ErrTooBig" --include="*.go" pkg cmd` both return
nothing — and the three that do exist are `declineFetch` (suggests a value read out of
`ConnectedPeers()`), its own bare `&NotHeldError{}`, and `relayleg.fetchError` (a frame
field already gated to 64 lowercase hex). So the guard would compare a 64-hex id against
the 19-character literal `"allowance-exhausted"`, unfalsifiably, while teaching the next
reader that a reason token is legal inside a `PeerID` — a worse contract than the one it
protects, for a log signal whose behavioural cost the reviewer itself conceded is nil (a
junk suggestion costs no hop and is skipped). If a prose-parsing producer is ever added,
the fix belongs on its side of the line. Recorded because this is the **second** invented
anchor from that source in this ticket's lifetime — the first was `fetchFrom`/
`fetchFromAny`/`store.accept`, also grepped, also absent — and a "verified, one line"
finding from a reviewer is exactly as unverifiable as one from a subagent.

### The fabric test's third assertion was a vacuous zero

`TestPeerSignalFabricPScoping` reads `#p=nils` on the *dialer's* hub and expects zero, but
its only positive control — an unfiltered watcher — sat on the other hub, and the
re-publish loop keyed on that one alone. So `atHome == 0` could have meant "that hub got
nothing yet", which is the exact shape this test exists to avoid, relocated rather than
fixed. Now there is a `#p=ivo` watcher on both hubs, the publish loop waits for **both**
controls, and the guard prints both counts. Measured, after:

```
21008 on the stranger's hub: unfiltered=1 #p=ivo=1 #p=nils=0
21008 on the dialer's hub:   #p=ivo=1     #p=nils=0
```

Mutation: addressing the offer to the stranger instead of the addressee fails at the new
guard — `unfiltered on the stranger's hub=5, #p=ivo on the dialer's hub=0` — after five
re-authored publishes, so the zeros below it would never have been read.

### The 04d shape, pinned before writing it

Worked out while the collision risk was being assessed, so the next pass starts from a
decision rather than a survey.

**The composition lives in `relayleg`, as one function both roots call.** `relayleg` is
already the only package allowed to know both vocabularies, and the stage's own argument
against a harness copy ("a harness that assembled its own copy would be testing the
harness") applies equally to a copy inside `cmd/hyfae_ffi`: the app root and `hyfsim` must
run the *same* lines, so the lines go where both can reach. Order it needs, because two of
the traps below are ordering:

1. root builds `*network.PeerManager` **first**, then
   `relayleg.PeerServe(src, policy, meter, pm)` → `Deps.Peers = &relayleg.PeerDeps{Serve: …}`
   → `relayleg.Stand(deps)`. (`PeerServe` snapshots its four arguments.)
2. after `Stand`: `if d := leg.PeerDialer(); d != nil { pm.RegisterDialer(d) }`. The nil
   check is load-bearing — `RegisterDialer` calls `d.Transport()` on the map key.
3. **the accept hook is one optional callback in `pkg/rtc`, not a field.** `rtc` must not
   learn that `network.PeerManager` exists, so `PeerService` grows something like
   `OnAccept func(*PeerSession)`, fired in the answering path immediately after
   `<-s.opened` (`peer.go:688`, before that side's `p.pump` starts — the session is
   standing there and about to be useful). `relayleg` installs the one wrapper that knows
   both: `peers.Register(&peerConn{sess: s})`. This is the item that makes the plane
   bidirectional from the fetcher's side; today `Register` is called by no production code
   at all.
4. selector wiring: `network.NewSourceSelector(pm)`, `Score` from ticket 03's ranker, and
   `Dialables` returning `PeerAddr{Peer: …, Transport: network.TransportWebRTC}` **with the
   transport written explicitly** — the zero transport is filtered out by `CanDial` in both
   `Known` and `addressOf`, which reads as a direct tier that never engages. Then
   `network.NewDirectFetcher(pm, sel)` and `backfill.SetDirectFetcher(f)`.
5. **no second eviction path.** An inbound session that dies stays pooled until some fetch
   gets `ErrSessionGone` from it and `visit` calls `Disconnect` — one wasted hop, which is
   the design that already exists and is already tested. Resist adding a death callback.

**Proof, when it lands:** a persona-to-persona fetch in the fabric (mira holds an event,
ivo dials over 21008, `Backfill`'s direct rung returns it) rather than another unit-level
assertion; `peers.CanDial(network.TransportWebRTC)` true at the seam after registration;
and the `nowebrtc` twin asserting the plane is absent there, which `wire_webrtc_stub.go`
already makes easy since its `webrtcTierEnabled` answers false whatever the config says.

**File collision, recorded because it is the reason this is a note and not a change:** the
two files 04d must edit — `cmd/hyfae_ffi/wire_webrtc.go` and `cmd/hyfae_ffi/engine.go`
(`webrtcOn := webrtcTierEnabled(config)` at engine.go:403) — are in the set a second live
session is editing in this working copy. `pkg/rtc`, `pkg/rtc/relayleg` and the hyfsim
fabric test are not, so 04d starts at item 3 (the hook) and item 1 (the function), and
touches the root last.

#### Item 3 landed the same day (2026-11-01); the root has not picked it up

The accept hook exists and is tested, on the collision-free side of that line:

- `rtc.PeerService` gained `onAccept func(*PeerSession)` + `OnAccept(...)`, fired in the
  answering path immediately after `<-s.opened` and before that side's `p.pump`. Inbound
  only, by construction: a dialled session already reached the caller that pools it.
- `relayleg.PeerDeps` gained `Pool *network.PeerManager`, and `installAcceptHook` is the
  one wrapper (`peers.Register(&peerConn{sess: s})`) — named rather than inlined into
  `Stand` so a test installs the production line instead of a copy of it.
- `TestAcceptedSessionReachesThePool` dials, then fetches **in the accepted direction**:
  the node that accepted the dial asks the peer that dialled it, over the conn the pool
  handed back. Mutation — the `hook(s)` call silenced — fails it with *"the peer who
  dialled us never reached the pool"* after the full 5 s wait. `dialPair` now serves on
  both legs, which is what makes that direction testable at all.

**Still inert in production**, and stated so nobody reads this as done: no root passes
`Pool` yet, so `installAcceptHook` returns at its nil check on every real node until
`wire_webrtc.go` fills in `PeerDeps{Serve: relayleg.PeerServe(...), Pool: peers}` — which
is item 1, and item 1 needs `cmd/hyfae_ffi`. `peerConn.Peer`'s doc now describes both
halves honestly (the hook exists; a leg stood without a Pool still forgets inbound
sessions). Remaining for 04d, in order: the composition function itself (items 1, 2, 4),
the root's two files, the persona-to-persona fabric proof, the `nowebrtc` twin, and the
`GraphScoped` dial-initiation question left open in the 04c stage above.

### Added to the 04d list

- **The accept hook.** Nothing hands an inbound peer session to `PeerManager.Register`,
  so the plane is dial-out only from the fetcher's point of view. One hook, one test that
  a peer who dialled us is fetchable.
- **`PeerServe` snapshots its four arguments** into one `DirectServer` at construction, so
  a root that builds the `PeerManager` *after* calling `PeerServe` gets `Peers == nil`
  forever and every not-held answer silently carries no suggestion. Ordering bug, one
  line, invisible on the wire — assert `Dialables`-shaped output at the seam instead.
- **`RegisterDialer(nil)` panics** on `d.Transport()`, which is why `Leg.PeerDialer()`
  returns a nil interface rather than a failing dialer; the nil check at the call site is
  load-bearing, not stylistic.
- **A `Dialables()` entry with the zero `Transport` is unreachable with no hop, no error
  and no log** (`CanDial` pre-filters it in both the fetcher and `Known`), which looks
  like a direct tier that never engaged. 04d's wiring assertion should be
  `peers.CanDial(network.TransportWebRTC)` after registration.
- **1 MiB transport ceiling vs the ticket-05 window**: `maxAskBytes = 1 << 20`, so an event
  between 1 MiB and the policy's cap is servable by policy and refused by transport with
  `unavailable` — bounded by `MaxHops`, not a bug, but the reason a large event may never
  arrive direct.
- **A session whose death surfaces as a deadline is never evicted**: `Ask`'s timeout arm
  returns `context.Cause(ctx)`, `fetchError` passes it through, and `visit` returns
  without `Disconnect` — so an ICE blackhole after connect costs one hop per fetch forever
  rather than once. Judgement unchanged; the cost is now written down.
- The reservation-refund ordering inside `answerAsk` (`defer rc.Close()` sits *above* the
  `size > maxAskBytes` check, so the too-big refusal refunds what `ServeFetch` reserved —
  an ordering dependency two lines from a bug that would charge a stranger a full event
  for refusing them). Worth a test in 04d; it is rtc-internal and nothing covers it today.

### Follow-up suite status

`go test ./pkg/rtc/ ./pkg/rtc/relayleg/ ./pkg/v3/network/` all ok (4.21 s / 0.02 s / 4.27
s), 19 top-level tests in `relayleg` (two new, one renamed); `go vet ./pkg/rtc/relayleg/
./pkg/hyfsim/` clean; `gofmt -l` empty on every file this follow-up touched. The fabric
test passes with its new controls, and three mutation runs (peer-plane `Close` removed,
suggestion restored into the reason, offer re-addressed) each failed on the assertion named
above. `go test ./pkg/hyfsim/` in full also passed (75.0 s) with the new controls in — that
is this follow-up's only whole-package figure, and it is still not a whole-*tree* one: the
concurrent session editing `pkg/hyfsim` and `cmd/hyfae_ffi` is live, so a `./...` result
belongs to neither change.

### The discovery half landed as its own ticket (2026-11-01)

The item 04c stage named as missing — "where is she listening, and does she answer
21008 at all" — is now a published claim rather than a guess: kind **11003**, its
parser, its address book in the view, and our own publication inside the rendezvous
module. It landed as **ticket 10** (`10-peer-capability-announcement.md`) because it
has its own disclosure question and its own line in ticket 07's ratchet, and because
it is testable end to end without any of the composition this ticket still needs.

What 04d now gets for free, and what it still owes:

- `view.HyfaePeers()` / `view.PeerCapabilityOf(peer)` are the address book
  `Dialables` should read, and `PeerCapability.DialAddrs()` writes the transport
  explicitly — the zero-`Transport` trap in the list above is handled at the source,
  with a test that fails if the explicitness is removed.
- `SourceSelector`'s composition is already asserted once (announcement → one
  `Dialables` entry → not again after `Register`), so 04d's remaining assertion at
  that seam is `peers.CanDial(network.TransportWebRTC)` after registration.
- The announcement is **not yet published by any node**: no composition root installs
  `rendezvous.SetPeerPlaneEnabled`. Ticket 10's open question 1 is the same flag 04d
  introduces (`config.mediaWebrtc.peerPlane`), so it should be one edit in
  `wire_webrtc.go`/`engine.go` standing the plane and installing the switch, not two.

## Stage 04d — the composition (landed 2026-11-01)

The shape pinned above is what landed, with the root's two files last as planned.

**The composition, one function, both roots.** `relayleg.StandPeerPlane(args
PeerPlaneDeps)` (`pkg/rtc/relayleg/peerplane.go`) performs the ordering that two of
the known traps live in: fill `Deps.Peers` from the caller's `Pool` and `Serving`,
`Stand` the leg, register `leg.PeerDialer()` **after** checking it for nil
(`RegisterDialer(nil)` panics on `d.Transport()` — the nil check is load-bearing,
not stylistic), then hand the fetch side to `network.StandPeerFetch`
(`pkg/v3/network/peerplane.go` — selector with the ticket-03 score and
`Dialables = AnnouncedPeers(view, self)`, `SetDirectFetcher` when a Backfill is
given). `Pool == nil` is the off switch and returns a plain media leg, so a root
that does not want the plane makes no new decisions. The fetch half needs no rtc
import and sits below the adapter; the dial half knows both vocabularies and sits
in it — the stage's own rule applied to itself.

**The root wiring** (`cmd/hyfae_ffi/engine.go`, `wire_webrtc.go`,
`wire_coordination.go`, `wire_webrtc_stub.go`): `peerPlaneSpec{enabled, serving,
view, rank, backfill}` flows into `startWebrtcTier`; the pool is a tier-local
(`network.NewPeerManager()` inside the composition call — nothing outside the tier
holds it); `netServe` carries the Fulfiller's own gate objects so the peer plane's
DirectServer spends the same welcome window the relay plane spends (one window, or
the limit is a suggestion); `peerPlaneEnabled(config)` is the switch —
`config.mediaWebrtc.peerPlane`, default on, and forced off when the tier itself is
off, because a node that stops standing the leg must also stop publishing the
11003 that invites dials. That relation is pinned in both tagged test files.
`netPeerRank` is nilled on engine shutdown; the typed-nil guard on `pp.rank` is
documented where it would otherwise read as superstition.

**Proof.**

- `TestPeerPlaneFabricFetch` (hyfsim, relay fabric): mira holds a post; ivo —
  no follow, no shared pump path, store provably empty of it — asks through
  `Backfill.RequestByID`, and the note lands. The attribution is written into
  the test because it leans on it: `DirectFetcher.Fetch` is answered only by a
  session that served the bytes, and the wantlist fallback is never built when
  the direct rung answers. Stranger scoping asserted on the wire: nothing
  p-tagged to the stranger, nothing on the stranger's hub, handshake present on
  the planned one. A mutation run (the capability seed deleted) fails the test
  in 0.6 s — the announcement is load-bearing at fabric level, measured rather
  than asserted.
- `TestPeerCapabilityFabricDiscovery`: two personas opted into
  `PersonaConfig.PeerPlane` on a shared bootstrap hub learn each other's 11003
  from the wire in both directions, and the view's answer is the dialable
  address the fetch side reads (the fetch test's seed, produced for real).
- The seam assertion from the list above — `pool.CanDial(network.TransportWebRTC)`
  after registration — stands at the harness composition (`standPeerPlane`), so
  a wiring regression fails before any fetch is attempted.
- The reservation-refund ordering named in the 04d list now has its test:
  `TestPeerRefusalReleasesTheReservation` (pkg/rtc) counts the served body's
  Close on the over-ceiling refusal; moving `defer rc.Close()` below the check
  in `answerAsk` fails it. The ordering was two lines from charging a refused
  stranger a full event of window.

**What the fabric measured about the design, recorded where the next reader
expects it.** A peer-plane offer is a conversation starter, and starters fan out
over the *dialler's own subscription relays* (`peerFallbackRelays`: replies ride
`SeenOn`; an opener has none). Cross-hub stranger dials therefore need plan
overlap, and plan overlap comes from the follow graph's outboxes — the 11003
listen set names where the author *reads*, never where a stranger may publish
uninvited. The fetch test's shared-hub topology is that rule, not a workaround.

**The shutdown hazard the default-on switch exposed, and its fix,** are recorded
in ticket 10 (its announcement is what made a pre-existing boot-publish hazard
reachable every boot): `deliverAsync` in the rendezvous module, all three
publish callers converted, `TestPublishDelivery_ShutdownDoesNotWaitForAHungRelay`
pinning that a dead relay is not the user's logout latency (mutation caught at
5.04 s), pump test 5.2 s → 0.23 s.

**Decisions carried out of the 04d list, stated once more here:** the accept
hook (item 3) is installed by `StandPeerPlane`; `PeerServe`'s snapshot is
asserted at the composition; the zero-`Transport` trap is closed at the source
(`DialAddrs` writes transports) *and* asserted at the seam; the deadline-death
session costs one wasted hop, by design, one line of it now written here too;
the dial-side self-refusal needs no code — the only `Dialables` source is
`AnnouncedPeers`, which skips self, and any *second* source that ever appears
(ticket 03's hint directory is the candidate) must bring its own skip or answer
for sessions with ourselves. The `GraphScoped` initiation question is answered
by ticket 10's posture: dial any fresh announcer, let the hop be the cost,
WoT/follow as ranking under load, never as eligibility.

**Left to ticket 07:** the figures — one 11003 per author per cadence, one
extra REQ integer per signalling node, ≤3 stranger relays per announcement,
≤ MaxHops dial attempts per fetch — measured on a run that opts personas into
`PersonaConfig.PeerPlane`, which is that ticket's call to make.

### 04d suite status

`go test ./pkg/rtc/ ./pkg/rtc/relayleg/ ./pkg/v3/network/
./pkg/v3/modules/rendezvous/` all ok (8.19 s / 0.03 s / 4.21 s / 3.23 s);
`go test ./pkg/hyfsim/` full ok (78 s, both new fabric tests in);
`go test ./cmd/hyfae_ffi/` in both tag sets passes except the pre-existing
`TestRelayModuleFfiRoundTrip` flake (fails in every full run, passes standalone
in both tag sets, untouched by this stage — real bootstrap-relay dials);
`go vet` and `gofmt -l` clean on every file this stage touched.
