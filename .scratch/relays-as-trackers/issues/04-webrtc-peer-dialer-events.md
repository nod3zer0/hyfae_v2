# 04: WebRTC PeerDialer — direct event fetch on every tier

Status: open — stage 04a landed 2026-11-01 (the session layer); 04b/04c/04d,
the wire type and the wiring, are what stands the feature up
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

