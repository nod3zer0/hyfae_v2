# 04: WebRTC PeerDialer — direct event fetch on every tier

Status: open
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
browser in this environment — only the build and the shim-level test), and
any sim figure, because `pkg/hyfsim` stands no rtc tier at all (`grep rtc.
pkg/hyfsim` is empty). Doctrine 3's fan-out bound therefore gets a Go test
with a counting signaler, not an after-run number.
