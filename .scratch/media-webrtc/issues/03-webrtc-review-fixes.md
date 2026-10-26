# 03 — pkg/rtc adversarial-review fixes

Status: done 2026-10-26 — all ten fixes and the promise-wording landed as
jj change pmykpqot (post-relayleg; findings were verified line-by-line
against source, not taken on the reviewer's word). The deferred browser
filesystem blocker below is resolved: change 9 landed pkg/blobfile and
ticket 02's byte door. Two follow-up units were recorded, not absorbed:
a network-package ctx unit for fireProfileFetch/Query-dialAll (the
pre-existing flake section has the dump evidence), and a
dependency-bump/tag-matrix widening unit for the three shapes that are
broken at the pre-arc base (tag-matrix section).

The reviewer ran ~20 probe tests against a scratch copy of `pkg/rtc`
(clean verdicts on races, goroutine leaks, and the sha256 gate; the
gate was not passable in 11 frame-shape attacks). What follows is the
adjudicated list — each item states what the source check showed.

## Fixing in this change

1. **Unbounded temp-file growth (blocker).** `fetch.go` `drainTransfer`
   writes every DATA byte immediately; `want` (from OK) is compared only
   at END. A chosen server can put gigabytes in the temp dir per fetch on
   a default-on tier, and a second OK restates `want` upward. Verified:
   the DATA arm (fetch.go) has no size predicate at all. Fix: fail on
   DATA that exceeds `want`, reject a second/inconsistent OK, reject DATA
   before OK, and cap even the honest path at an absolute ceiling.
2. **Serve side goes deaf to trickle after SetRemoteDescription.**
   `drainServerCandidates` runs exactly once (manager.go:286); nothing
   reads `ss.cands` again — srflx candidates always land in the dropped
   window (they gather after the offer). Fix: session-lifetime drainer
   goroutine, the shape `fetch.go` already uses for the fetcher.
3. **Inbound signals routed on handle alone.** `fetchSession` has no
   winner field, so any candidate we asked can abort or hijack the
   session with a junk `answer`/`end`. The sha256 gate keeps bytes
   honest; availability and the `choose` discipline are unauthenticated.
   Fix: record the winner's pubkey at choose; drop `answer`/`ice`/`end`
   whose `From` differs (which also fixes: late jittered claimants never
   getting `end{cancelled}` — Ingest cancels them on arrival).
4. **MAX_SESSIONS is a pre-claim snapshot.** The gate counts live
   sessions only, re-checked nowhere: N who-haves with zero sessions
   accepted N claims; a second `choose` for a reused handle overwrote
   the sessions map while the first goroutine kept streaming. Fix: count
   claims+sessions at the gate, re-check at choose (refuse with
   `end{failed}`), replace-then-close on handle collision, and a package
   total cap.
5. **`claims`/`claimsSeen` never reaped.** Insert-on-claim/first-have,
   delete only at `choose`; a claim survives 10× ServeTTL and the
   fetch.go comment "unseen claims expire on their own ServeTTL" is
   false — nothing expires them. Fix: timestamp entries, prune on touch
   (no background goroutine), delete claim when its fetcher ends the
   handle, delete `claimsSeen` on end; make the comment true.
6. **js backpressure stub built on a false premise.** `engine_js.go`
   says "the shim exposes no bufferedAmount" — pion v4.1.2
   `datachannel_js.go:276` reads the browser's `bufferedAmount`, and
   `(*DataChannel).BufferedAmount()` exists on both builds. With the stub
   at 0, the serve pump queues the whole blob into the page's SCTP buffer
   (OOM-and-abort path on the tier ticket 02 ships). Fix: one line,
   `return dc.BufferedAmount()`.
7. **No-TURN posture unenforced on native.** `config.go` says "there is
   no TURN field to set", but a `turn:` URL in `IceServers` IS a TURN
   client on native pion; only the js shim refuses. The owner decision is
   TURN never — so `withDefaults` keeps `stun:`/`stuns:` URLs only.
8. **Dead fields that read as load-bearing.** `serveSession.remoteReady`
   stored-never-loaded; `fetchSession.pc` written-never-read. Removed.
9. **Leg fans replies to the whole subscription when provenance is
   empty.** The who-has fallback in the relayleg outbound pump
   (`SeenOn` empty → `sub.Relays`) is right for who-has only; a reply to
   a request that arrived with empty `SeenOn` should drop, not fan.
   Restricted to `Op == who-has`.
10. **NIP says who-has carries `size`.** It cannot — the fetcher learns
    size from OK. `docs/nips/webrtc-signaling.md` who-has payload fixed.

## Changed the promise, not the code

11. **MAX_SERVERS is structurally inert across peers.** A `have` is
    p-tagged to the fetcher alone, so no candidate can ever overhear
    another's claim: `claimsSeen` only ever contains self (probe: 3
    holders, cap 2 → 3 claimed). Fanning claims to the candidate set is a
    wire change this push does not make; the honest move is what herd
    control actually exists — jitter + the now-enforced per-peer
    MAX_SESSIONS — and the config/NIP wording says exactly that.

## Deferred, with a home

- **Browser `Fetch` has no filesystem (blocker for ticket 02, not for
  native).** `drainTransfer`'s `os.CreateTemp` works under Node only
  because `wasm_exec_node.js` swaps in real `fs`; Go's own browser shim
  answers `open` ENOSYS. Every browser fetch would fail after ICE, DTLS,
  OPEN and the whole transfer — serving is unaffected. The sink seam is
  change-9/ticket-02 work and starts with that ticket's existing
  investigation step (what path does the WASM media tier use TODAY for
  local/bitswap sources — that answer shapes the sink).
- `emit` drops with no retry even for `answer`/`end` (documented, buffer
  64); FirstByteCap is a first-frame cap by design; the server holds the
  pc until `end{done}`/ServeTTL after END (cohort metric, not a bug);
  END with an empty sha256 echo is accepted (leniency, the hash check
  still runs); `shortHash` can collapse a last-hex-char difference inside
  an error message only.

## Tag-matrix truth found while landing this (also NOT ours)

The honest build matrix for this feature is native ×{plain, nowebrtc}
plus js/wasm ×{nop2p, nop2p+nowebrtc} — four shapes, all green with
these fixes (js is always `nop2p` by the plan's ship posture; pion's own
js build rides the wasm gate). Three further shapes fail and were
proven broken at the pre-webrtc arc base (`3782a167-`, identical
failures there and at change 7 `vrmylnxx`), so `make ci`'s plain
`go build ./...` is the only full-tree gate that exists, and these
three sit outside it:

- `go build -tags nop2p ./...` — `pkg/media` calls
  `swarm.NewSQLiteBlockstore`, which is gated out under `nop2p`
  (`pkg/swarm/blockstore.go`). A nop2p-shaped `pkg/media` has not
  compiled since before this arc.
- `GOOS=js GOARCH=wasm go build ./cmd/hyfae_ffi/` without `nop2p` —
  libp2p v0.49's `p2p/transport/webrtc` expects a newer pion
  `SettingEngine` API than the pinned v4.1.2 and yggdrasil's `link_ws`
  expects a newer `websocket.DialOptions`; neither dep compiles for js
  at these pins. This is precisely why the ship posture is js+nop2p.

Not chased here: fixing them is a dependency-bump / gate-widening unit
of work with nothing to do with the review findings. Worth its own
ticket after the feature arc closes.

## Pre-existing flake found while landing this (NOT webrtc, NOT ours)

`TestInitDoesNotBlockOnPumpDials` fails intermittently under CPU load
(reproduced 3×/6 under six busy loops, passed 8× unloaded). A goroutine
dump caught it red-handed: `InitEngine` spawns `fireProfileFetch`
(engine.go:562 → :1914 → profile.handleFetch profile.go:334 →
`ConnectionManager.Query` → `dialAll`), which hangs in `Dial` and is
registered in the engine's in-flight WaitGroup; `eng.Shutdown` drains
in-flight handlers, so shutdown legitimately waits the whole hang. The
test's premise ("shutdown skips the pump wait while netPumpDone is nil")
holds for the pump; the profile fetch is a second, inline start nobody
deferred. `Query`/`dialAll` are not ctx-aware at all, so `e.cancel()`
cannot unblock it — the real-app symptom is shutdown stalling for the
dial-timeout whenever relays are dead. Verified untouched by this
feature's changes (`jj diff -r` for the webrtc changes: zero hits on
`fireProfileFetch`). The fix is a network-package unit of work: ctx on
the dial path (or a cycle-derived ctx on the profile fetch + ctx-checked
fan-out); left as its own ticket-sized unit, recorded here with the
dump evidence so the flake is never misattributed to the WebRTC tier.
