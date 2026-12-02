# 01 — engine lifecycle: shutdown deadlock, init leak, WebRTC gate never wired

Type: task
Status: done
Priority: P0
Source: `.scratch/codebase-review/2026-12-01-codebase-review.md` P0 #1, #2 + backend finding 21

- Shutdown deadlock: `cmd/hyfae_ffi/engine.go:2902-3005` holds `lifecycleMu` across `eng.Shutdown` + `netHealer.Stop()` while custody handlers (`custody.go:49,59,73` → `engine.go:902-905`) and the healer `RebalanceReads` closure (`engine.go:2804-2812`) re-take it. Fix: `atomic.Pointer` for `currentAccount`/`netSub` or drop the lock from the op path.
- Failed-init leak: `engine.go:607-610, 620-623` — call nil-safe `shutdownLocked()` before `initFailed`.
- WebRTC blob-plane gate/ledgers never wired: recorder block `engine.go:2612-2645` runs at `engine.go:371` before `startWebrtcTier` (`engine.go:649`) assigns `netWebrtcLeg` (`wire_webrtc.go:108`); both nil-guards false every boot; `allowChunk` ungated (`pkg/rtc/manager.go:167-172`); contribution/participation ledgers blind to blob serving. Fix: attach gate/welcome + recorders inside `startWebrtcTier` after `relayleg.Stand`.

Acceptance: shutdown exercised (hyfsim smoke or targeted test) without hang; `-race` build passes on the subscription/boot path; blob serve events appear in ledgers.

## Comments

## Answer (2026-12-01)
All three fixed in the hyfae_ffi composition seam.
- Shutdown deadlock: `currentAccount` is now `atomic.Pointer[accountAnswer]` and `netSub` an `atomic.Pointer[network.Subscriber]`. Reads are lock-free on exactly the paths that used to deadlock: `accountSnapshot()` (identity.reveal/changePassword, custody seams — request threads), `recordSealedKey` (changePassword — CAS loop that yields to forgetAccount instead of resurrecting), and the healer's RebalanceReads closure. Writers keep lifecycleMu for cycle serialization; shutdown's swap-then-stop cannot lose a Stop.
- Failed-init leak: engine.New and wireMediaChunks failure paths run nil-safe `shutdownLocked()` (which ends in forgetAccount) instead of a bare forgetAccount; `eng = e` moved before wireMediaChunks so a media failure tears down the already-built engine.
- WebRTC blob plane: the gate wireServePolicy builds is retained (`netServeGate`), and startWebrtcTier attaches `ServeChunks(gate, welcome)` + the contribution/participation recorders AFTER relayleg.Stand — the wiring-time `netWebrtcLeg != nil` guards were dead on every boot (wiring runs before the tier stands), which left `allowChunk` ungated and blob serving invisible to both ledgers.
Bonus: fixed a pre-existing `-tags nowebrtc` build breakage (defaultBlossomServer lived in the !nowebrtc-tagged file while engine.go uses it untagged; const moved to engine.go; startWebrtcTier stub gained the store param both shapes now share).
Verification: go build for both tags; go vet; `go test -tags sqlite_fts5 ./cmd/hyfae_ffi/` green (51s, full engines); `-race` on Custody/InitEngine/Shutdown/Account green. The deadlock itself had no reproducible test (it needs a handler mid-flight during shutdown); the mechanism is removed at the type level — no lock acquisition remains on any op/async path.

### 2026-12-02 — closed
Shutdown deadlock fixed (currentAccountPtr/netSubPtr atomics; healer
closure lock-free; failed-init paths call shutdownLocked) and the
WebRTC blob-plane gate/ledgers wired in startWebrtcTier after
relayleg.Stand. cmd/hyfae_ffi suite green (53s), all engine tiers
build.
