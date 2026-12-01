# 01 — engine lifecycle: shutdown deadlock, init leak, WebRTC gate never wired

Type: task
Status: open
Priority: P0
Source: `.scratch/codebase-review/2026-12-01-codebase-review.md` P0 #1, #2 + backend finding 21

- Shutdown deadlock: `cmd/hyfae_ffi/engine.go:2902-3005` holds `lifecycleMu` across `eng.Shutdown` + `netHealer.Stop()` while custody handlers (`custody.go:49,59,73` → `engine.go:902-905`) and the healer `RebalanceReads` closure (`engine.go:2804-2812`) re-take it. Fix: `atomic.Pointer` for `currentAccount`/`netSub` or drop the lock from the op path.
- Failed-init leak: `engine.go:607-610, 620-623` — call nil-safe `shutdownLocked()` before `initFailed`.
- WebRTC blob-plane gate/ledgers never wired: recorder block `engine.go:2612-2645` runs at `engine.go:371` before `startWebrtcTier` (`engine.go:649`) assigns `netWebrtcLeg` (`wire_webrtc.go:108`); both nil-guards false every boot; `allowChunk` ungated (`pkg/rtc/manager.go:167-172`); contribution/participation ledgers blind to blob serving. Fix: attach gate/welcome + recorders inside `startWebrtcTier` after `relayleg.Stand`.

Acceptance: shutdown exercised (hyfsim smoke or targeted test) without hang; `-race` build passes on the subscription/boot path; blob serve events appear in ledgers.

## Comments
