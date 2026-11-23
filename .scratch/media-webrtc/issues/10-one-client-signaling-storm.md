# 10: One wasm client, one image request → signaling storm, zero bytes

Type: bug
Status: fixed (storm dampers landed 2026-11-22; root cause still open)

## Live report (2026-11-22, serving node's log, client = d6f4e844)

One wasm client requesting one image filled the signal queues with
hundreds of kind-21006 events and never received a byte.

## What the log shows (three stacked failures)

1. **The wasm client's data path dies fast, after choose, before the
   offer.** Every cycle: who-has ×4 relays → holder publishes have →
   client chooses → client emits `end` **~1 s later**. The holder
   received NO `op=offer` — ever. The fetcher's stretch between
   choose and offer is `newPeerConnection` → `CreateDataChannel` →
   `CreateOffer` → `SetLocalDescription` (fetch.go:234-283); one of
   these fails deterministically on the wasm side. The client's own
   diagnostics screen has the exact error (the same
   `webrtc tier failed phase=signaling … err=…` line the serving node
   logs at 13:45:40). **Needed from the owner: that client-side err
   line, or the browser console.** (Ticket 07: pion's wasm shim logs
   to the browser console, not the engine log sink.)
2. **Orphan blobs loop forever.** 57b30df191fd and bf0039e3bbe8 are
   wanted by BOTH nodes and held by NEITHER (the uploader's own fetch
   ladder asks the peer; the peer asks back) with `hasURL=false` — no
   HTTP rung to land on. Each cycle re-fans 4 relay events per side,
   unbounded. (Uploader-does-not-serve-its-own-upload is worth its own
   check: `handlePut` stores and pins locally, so the uploader SHOULD
   hold them — why it doesn't is open.)
3. **The retry storm trips every budget and then deadlocks.** New
   handle per retry → new claim → `peer serve load full`; the intake
   budget (60 signals/sender/min) starts DROPPING signals — including
   the `end`s that would have freed the claims — so slots stayed full
   until ServeTTL. Relay publishes begin failing
   (`wss publish: msg: not acceptable at this point`), starving the
   client's responses further.

## Fixed today

- **Fetch-side no-answer cooldown** (`media/webrtc.go`): after a failed
  WebRTC attempt the source declines the same sha256 with
  `os.ErrNotExist` (the ladder walks to HTTP for free) — 5 min when the
  window closed with no responder (`rtc.ErrNoResponder`, the orphan-blob
  damper), 1 min when a holder claimed but transport failed
  (`retryCool`). Success clears the window; bounded at 256 entries.
- **Intake budget spares meaningful `end`s** (`rtc/manager.go`
  Ingest): an end mapping to a held claim or live session walks past
  the budget — dropping it leaked the very slots the budget protects.
  Ends that map to nothing still drop (pure flood).

Pinned: `TestWebRTCSourceCoolsDownAfterFailedAttempt`,
`TestWebRTCSourceNoResponderCoolsLonger`,
`TestIntakeBudgetSparesMeaningfulEnd`.

## FIXED 2026-11-22 afternoon — root cause found and the fix verified

The client's fast-fail (1) is **the engine Worker has no
RTCPeerConnection**. The engine runs in a dedicated Worker (OPFS sync
access handles are Worker-only, hyfae_worker.js header); pion's wasm
bridge resolves the pc through `window.RTCPeerConnection`
(pion/webrtc v4 peerconnection_js.go:55) — `window` is undefined in a
Worker scope, so `NewPeerConnection` panicked into an error and every
fetch emitted end{failed} ~1 s after its choose, before any offer.

Reproduced in headless Chrome 158 twice: (a) a bare pc works on the
main thread (candidates gather, srflx included); (b) inside a Worker
even with `self.window = self`, `NewPeerConnection` fails with
`syscall/js: call of Value.Invoke on undefined` — the spec exposes
RTCPeerConnection to Window only, so the alias alone is not enough.

**Fix (frontend-only, no wasm rebuild needed):**
- `hyfae_worker.js`: `self.window = self` in bootWasm (the bridge's
  lookup reaches the worker scope) + an `RTCProxyPC`/`RTCProxyDC` shim
  installed at script load. It mirrors the exact surface pion's js
  bridge touches: async calls (createOffer/Answer, setLocal/Remote-
  Description, addIceCandidate, getConfiguration) forward to the main
  thread over the worker port and settle as promises; synchronous
  state properties (iceConnectionState, connectionState, readyState,
  bufferedAmount, label, id, …) are mirrored locally and updated
  BEFORE the handler fires (pion reads them inside its handlers);
  events (icecandidate incl. the nil gathering sentinel, state
  changes, datachannel, dc open/message/closing/close/error) flow
  back. Worker mints "pc<n>"/"dc<n>" ids (constructor and
  createDataChannel need no round trip), main mints "rdc<n>" for
  ondatachannel arrivals.
- `hyfae_bridge.js`: the main-thread RTC host — owns the real
  RTCPeerConnection/RTCDataChannel objects, answers calls, forwards
  events; routed through both dispatchers as `t:"rtc"`.

**Verified in headless Chrome 158**: the fetcher's exact pc-setup
stretch (NewPeerConnection → CreateDataChannel → CreateOffer →
SetLocalDescription → candidate trickle, mDNS host + srflx) runs
end-to-end through the shim with the real pc on the main thread.
Data frames cross the port as clones (dc.send's Uint8Array view over
Go memory clones synchronously; onmessage passes ArrayBuffer or
string per pion's valueToDataChannelMessage).

## Second live run (2026-11-22 14:56) — shim live, one failure left

The receiver got MUCH further: the `have` arrived, the pc path
executed, and the fetch died at `phase=transfer` with
`err="syscall/js: call of Value.Get on undefined"` — a pion-recovered
js ValueError. `phase=transfer` here is the classifier's default for
unrecognised errors (relayleg/leg.go:415), not a location.

Also exposed and fixed this round: the whole-file window-close `end`
named every candidate as one signal's recipients — the network layer
requires exactly one, so the `end` was dropped ("media signal end
must name exactly one recipient") and holders kept warm claims (the
ticket's slot-leak half). fetch.go now emits one end per candidate.

Diagnostic added: `media: fetcher step …` markers through openPeer
(pc-new → dc-created → offer-created → local-set → offer-sent →
remote-set → open-frame-sent) — the next wasm run names the last
milestone reached before the js error. Rebuild timestamp 15:19.
