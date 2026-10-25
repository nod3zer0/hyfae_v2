# 02: Relay-signaled WebRTC — the browser tier's only direct transport

Type: task
Status: in progress — owner decided 2026-10-25: full browser implementation
now, not after cohort. Wire contract is docs/nips/webrtc-signaling.md
(kind 21006), architecture ADR 0038; the signaling-subscription shape and
the served-browser posture below stand as designed.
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
