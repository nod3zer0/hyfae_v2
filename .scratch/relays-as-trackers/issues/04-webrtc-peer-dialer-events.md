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
