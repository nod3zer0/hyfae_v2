# 07: Cold-view candidate starvation — "rtc: fetch with no candidates"

Type: research
Status: open

## Question

Live report (2026-11-21): WebRTC "cannot find candidates" where two
Flutter (browser-tier) clients had no issue transferring the same
media. The string is `rtc: fetch with no candidates`
(`pkg/rtc/fetch.go:161`) — not an ICE finding failure: the fetcher's
who-has fan-out never went out because `MediaCandidatePeers` answered
empty.

## Findings so far

- The candidate source (`cmd/hyfae_ffi/engine.go` →
  `rendezvous.MediaCandidatePeers`, `rendezvous.go:1787`) returns only
  peers whose **capability document** the node's `view` holds
  (`PeerHasCapability(CapWebRTCMedia)`), drawn from the follow graph
  plus the same-relay capability roster.
- A view is cold when the seeder's capability event predates the
  fetcher's relay connection (the pump never delivered it) or the
  roster read raced boot. Ticket 05's fix widened the source from
  "friend addresses" to capability holders — but the view is still the
  only discovery there is. No re-query, no have-driven learning: when
  the view is cold the fetcher emits no who-has at all, the seeder is
  never asked, and the ladder silently falls through to HTTP (the tier
  looks "absent", not broken).
- ICE itself is fine on every tier: both sides trickle
  (`fetch.go:285`, `manager.go:563`), the STUN default list is
  `relayleg.DefaultIceServers`, and ICE success is deliberately not
  trusted without the first frame (`FirstByteCap`).

## Wasm tier specifics (2026-11-22)

- The browser binary was ABSENT in this checkout: `make wasm` had not
  run (or was cleaned), so `flutter build/run -d chrome` had no
  `hyfae.wasm` to serve at all. Rebuilt with the current engine — the
  webrtc tier IS in the wasm (the tier compiles under GOOS=js via
  pion's shim over the page's own RTCPeerConnection; blobfile's js twin
  holds the fetched bytes in tab memory).
- Wasm diagnostics gap: pion's shim logs to the BROWSER console, not
  the engine's log sink — a failing p2p fetch on the browser tier
  shows nothing in the app's diagnostics screen. When debugging a
  wasm media report, the browser console is the first place to look.
- The cold-view starvation above applies verbatim to wasm: the
  candidate view is the same `MediaCandidatePeers` read.

## Open

- Decide the discovery completion: (a) the who-has itself becomes the
  discovery (relay-leg subscribers of the media channel answer the
  fan-out regardless of the fetcher's view — the have IS the
  capability proof, p-tagged and bounded as today); or (b) a bounded
  capability-roster want when `MediaCandidatePeers` returns empty; or
  (c) capability re-publish on a cadence so a cold view warms within
  one tick.
- Diagnostic half-step worth taking regardless: log at fetch time when
  the candidate list is empty with the roster size it saw, so "the tier
  declined" is observable instead of silent.
