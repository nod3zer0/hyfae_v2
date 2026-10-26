# 02: Relay-signaled WebRTC — the browser tier's only direct transport

Type: task
Status: implementation landed 2026-10-26 (change 9) — ACCEPTANCE OPEN: the
two-tab manual check has not run (no browser in this environment; see
## Answer). Owner decided 2026-10-25: full browser implementation now, not
after cohort. Wire contract is docs/nips/webrtc-signaling.md (kind 21006),
architecture ADR 0038; the signaling-subscription shape and the
served-browser posture below stand as designed.
Depends on: 01

The WASM engine builds `-tags nop2p` (backend/Makefile:47-52): its swarm
is the announcing stub, so a browser node announces media and then can
only ever consume it over HTTP. A browser cannot open raw TCP/UDP, so
`webrtc-direct` (go-libp2p's unsignalized native↔native mode) is not an
option it can speak — it needs SDP offer/answer through some channel.
The relays are the channel this project already operates, and Peertube's
stack proves the shape (tracker announce + wss signaling + WebRTC data
channels + public STUN + permanent HTTP fallback, all verified live
2026-10-25; see spec.md).

## Do

- Reserve the signaling kind (owner decision 3; apidocgen + the seed-relay
  list both read from the registry). Event content:
  `{cid, p: recipient-pubkey, sdp|ice, call-id}`; ephemeral handling like
  the wantlist — short TTL, SeenOn-scoped to the relays where the CID was
  announced (ADR 0017's discipline), never stored-and-fanned like content
  kinds.
- Capability flag in the peer-address announcement (ADR 0012's existing
  announcement): `webrtc` for browser peers. Rendezvous source selection
  (ADR 0017's extensible seam) prefers an ygg route when both ends are
  native — WebRTC must not silently outrank the pseudonymous mesh
  (spec delta 3: ICE carries real interface addresses to whoever ICE
  completes; between two native nodes that is a privacy downgrade for no
  gain).
- Native side: answer calls with pion directly (go-libp2p's webrtc
  transport already embeds pion; a libp2p-terminated call needs the
  signaling shim to bridge relay events → its connection setup, verify
  which is less code: v2 dialer path vs direct pion data channel).
- Browser side: JS-interop `RTCPeerConnection` (the wasm engine already
  has a JS seam for websockets); offer/answer rides relay events,
  received bytes feed the existing sha256-gated store path. A browser
  receiving a fetch answer also *serves*: the same data channel answers
  the CID's block requests, so browser peers stop being announce-only
  leeches.
- ICE config: public STUN list as default (mirror Peertube's three,
  configurable); TURN only if the owner provisions one (decision 2) —
  until then ICE failure = silent HTTP fallback + one diagnostics entry
  per attempt, and that posture is the documented norm, not a defect.
- Rate limits / spam surface: signaling events are per-(cid, peer)
  ephemera; price what a spammer gains (they can only signal toward a CID
  they know and a recipient who must have announced a want) and set the
  relay-side cap accordingly.

## Tests

- Scripted fabric test: hub + two nodes, one flagged browser-only; a
  want crosses via relay-signaled WebRTC over loopback ICE (host
  candidates suffice); assert CID-correct delivery and that a third node
  on an unrelated hub never sees the signaling events (SeenOn scoping).
- The scoping negative matters more than the positive: signaling must not
  fan like content.
- Go trio green with the feature off by default; a live-browser manual
  check (two tabs, one serves one fetches) recorded in `## Answer` — the
  first browser-tier P2P proof this project will have had.

## Answer (2026-10-26)

**The flip was a construction project.** The premise below — that the
browser tier needed a webrtc rung wired — was false in a way that reshaped
the work: change 7 had already compiled that rung into `hyfae.wasm`, yet a
browser node still could not use media from ANY source. Go's js/wasm layer
answers ENOSYS for every filesystem syscall in a browser, and the media
module is path-based end to end (fetchToTemp → verifyPath → storeBlob →
OpenServe): the walk died at the first `os.CreateTemp`, below every rung.
Worse, on this tier WebRTC is not one source among four — relay signaling
works in a browser (go-nostr rides browser WebSockets), bitswap is compiled
out (`nop2p`), and net/http dials are dead under wasm, so the direct-peer
rung is the only path to bytes that exists at all.

**The file plane is `pkg/blobfile`** (ADR 0038 Phase C step 0): every file
the media module and the rtc fetch sink touch goes through one
build-split pair — a native twin delegating to `os` verbatim (so the whole
existing native suite is its specification, unchanged), and a js twin
keeping bytes in a process-lifetime map keyed by the SAME path strings
(store rows, `GetResponse.Path`, CID filenames all keep working). The js
twin's honesty is bounded deliberately: blobs live as long as the tab;
SQLite rows persist in OPFS, so after a reload a row names a dead key —
and the module's existing corrupt-row posture (Open fails → drop row →
re-fetch heals) already treats exactly that as a miss, so the schema tells
no lies. OPFS-backed blob files are the recorded follow-up (the module's
walk is synchronous; OPFS is not). One gate trap is documented in the
package doc: under GOOS=js on Node — the wasmtest runner — `os` IS the
real host filesystem, so the twin must never delegate to `os` and no test
may assert blob paths through `os`, or the suite grades Node's disk
instead of the browser contract.

**The byte door.** `hy_read_blob(path) → Uint8Array | null`, exported in
`main_js.go` beside the other `hy_*` globals — deliberately not an
EngineRequest (the JSON envelope has no binary arm, and `media.get`
answers carry a path because native needs one). It crosses the bridge as a
correlated `{t:"readBlob", path, id}` / `{t:"blobBytes", id, bytes}` pair
(the `send()` idiom — feed cards resolve concurrently), structured-clone
copies with no transfer, and arrives in Dart through a conditional-import
seam (`media_bytes_seam.dart` + none/web twins, the account_store pattern)
as `MediaPlane.resolveRenderable` → `ResolvedMedia{path|bytes}`.
`_PlaneResolvedMedia` and the full-screen viewer gained a byte arm
(`Image.memory`) with native rendering byte-identical through the path arm.
The plane memoizes one `ResolvedMedia` per blob (≤32 MiB, oldest-first):
`MemoryImage` keys on byte identity and scroll recycling must not
re-decode; a single attachment over 32 MiB renders the placeholder rather
than risking the tab.

**What a browser node can now do, and what it still cannot (in writing):**
fetch over webrtc, hold, render, and SERVE the same bytes to a second peer
(`TestBrowserTierFetchThenServe`, js-tagged, drives the real module walk
against a closure obeying rtc's contract). Still broken or absent after
reload: blobs are RAM-only (OPFS follow-up; the first get after reload
re-fetches and self-heals); video shows the honest placeholder (blob: URL
playback with dispose-revoke is the follow-up); `media.put` from browser
compose is unchanged-broken (XFile.path reaches handlePut's `os.Open`);
the production candidate view on js is still unwired (the parked 10094
ingestion item above — until it lands the rung declines-unseen on wasm;
the js test wires the candidates closure the way the composition root
will); `webrtc_cap` ranking stays a follow-up change.

**Gates, stated honestly.** `make -C backend wasmtest` runs
blobfile/rtc/media under the wasm runtime itself (Node; `go test -c` +
wasm_exec_node.js — the direct runner execs wasm binaries on the host and
dies on this toolchain); the root `ci:` gained js vet + the ffi js build +
wasmtest. The blobfile spec is one untagged test file both twins must pass.
Dart-side coverage is `test/post_card_plane_media_test.dart` (7 tests:
byte arm, native arm, miss-placeholder, video-placeholder, memo identity,
memo eviction, resolve-failure) — reached through the injectable reader
because the VM compiles the seam to its native tier. What NO automated gate
here executes: the bridge JS pair, the structured clone, and the real
`hy_read_blob` export — `flutter build web --wasm` compiling them plus the
manual check below is the only proof they work, and render gates cannot run
in this environment (no browser; a skipped gate is not a pass).

**Size.** `frontend/web/hyfae.wasm`: 57,137,747 → 57,200,644 bytes
(+62,897 B ≈ +0.1%) for the seam + door on top of the tier change 7
shipped. The `-tags nowebrtc` ship posture stays available and unused.

**Two-tab acceptance — PENDING, not run.** Steps for the owner: build
`make -C . web` (or the dev server), two Chrome tabs with two signed-in
profiles sharing the relay graph; post an image in tab A (native-built or
already-held blob); watch tab B's feed render it — placeholder → image is
the webrtc/hold path, and DevTools (worker) shows the
`{t:"readBlob"}`/`{t:"blobBytes"}` pair; a `media: webrtc tier failed`
diagnostics line with a phase tag names any failure leg; a second
peer-then-fetch from a THIRD node proves B serving, not just B leeching.
Until that check is recorded here this ticket stays open.

## Comments

- 2026-10-25: opened from the owner's question; everything cited traces to
  spec.md's sources. Do not start before the cohort ships — this is the
  pre-cohort-window-eater the spec warns about.
- 2026-10-25 (same day): the owner overrode the deferral - full browser
  implementation now, default ON, no TURN; the pion js/wasm shim (verified
  in module cache: RTCPeerConnection wrapper + data channels + iceServers,
  TURN rejected by the shim itself) makes native+browser one Go sourcebase.
  The window-eater risk was presented and accepted; fail-open to HTTP is
  the mitigation carried into ADR 0038.
- 2026-10-26 (native tier landed, changes 1-7): the composition root now
  stands the tier default-ON (`config.mediaWebrtc.enabled=false` is the
  off-switch; `-tags nowebrtc` the build-time absence). Open questions
  parked here for the browser pass, none blocking:
  * Candidate view on js: `wireSwarm` stub returns nil, so the rung
    declines unseen on wasm until 10094 ingestion gets a js path -
    ticket 02's "peer-addr ingestion runs on js, not just announce"
    item is exactly this closure's argument, not a nice-to-have.
  * The capability column (`webrtc_cap` on `p2p_peer_addr`, 10094
    `["webrtc","1"]` tag) is deliberately a follow-up change, not in
    change 7: ranking (browser-first) is belt two over the ladder
    order, and the who-has set is friend-capped at 16 meanwhile.
  * Serve-path double hash (once per who-has answer, once per OPEN):
    the ADR posture as written; if the browser tier burns CPU on a
    pinned gallery, this is the knob to revisit first.
