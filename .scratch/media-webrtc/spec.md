# Direct P2P media over WebRTC, discovered (and signaled) over the relays

Status: in progress — owner decided 2026-10-25: build now, default ON for
the cohort, no TURN (public STUN + HTTP/Blossom fallback), full browser tier.
Design landed as ADR 0038 + docs/nips/webrtc-signaling.md; implementation is
the jj sequence on tickets 01-02.
Raised 2026-10-25 by the owner: "we have yggdrasil for direct p2p media —
can we do the same with WebRTC, using the relays as discovery (faster than
ipfs)? Peertube does something similar."

## The short answer

Yes — and the Peertube comparison is exact in its shape, though not in the
direction most people assume: Peertube *still ships* WebRTC P2P today
(modularized out of core into `@peertube/p2p-media-loader`), and it does
discovery over **BitTorrent-style tracker announces with WebSocket
signaling** — which is structurally the slot our Nostr relays already
occupy. Where it differs from the pitch: Peertube keeps the whole thing
**optional and HTTP-first** because P2P wins on origin bandwidth cost, not
on first-byte speed. That framing has to come with the feature or the
verdict will be "slower than the CDN did it".

For Hyphae specifically, the strongest argument is not speed-vs-IPFS at
all — it is the **browser tier**: the WASM build ships `-tags nop2p`
(`backend/Makefile:47-52`), its swarm is an announcing stub
(`pkg/swarm/host.go`, `pkg/yggdrasil/yggdrasil_stub.go`), so a browser
node can *announce* media but can never P2P-fetch or serve it; it falls to
`HTTPSource` (`pkg/v3/modules/media/http.go`). A browser cannot open raw
TCP/UDP — **WebRTC DataChannels are the only in-browser P2P transport
that exists**. For the cohort's primary tier this is not "faster IPFS",
it is "the only direct path possible".

## What is already true here (verified 2026-10-25)

- **Relay-as-discovery is house doctrine, not new.** ADR 0012 deliberately
  ships no DHT: "relay-gossiped local signaling is both faster and better
  suited... Peer/content discovery relies entirely on the same
  relay-based mechanism as topic→relay discovery (ADR 0013)". The
  faster-than-IPFS claim is already the reason the current design is shaped
  this way; WebRTC inherits it.
- **A libp2p transport seam exists and has been used once.**
  `pkg/yggdrasil/transport.go` wraps Yggdrasil as a genuine libp2p
  `Transport` (`/ygg` multiaddr code 834); Bitswap runs over the host
  unchanged. go-libp2p ships `p2p/transport/webrtc` (pion; pre-1.0 but the
  transport libp2p's browser story uses), with `WithDialerVersion` v2
  specifically for browser interop. Adding it next to `YggTransport` is
  the same shape of change as ADR 0012's was.
- **The request/response layer is transport-agnostic.** NIP-HR
  want/fetch (kinds 21000-21005) + the media module's priority walk
  (swarm strategies, then `HTTPSource`, every source sha256-gated) already
  treat "which transport answered" as a fallback ladder. A WebRTC source
  slots into the ladder without touching the wire vocabulary.
- **ADR 0017's direct mode** already answers fetches over authenticated
  sessions to known peers — the same seam a WebRTC session would ride.

## What WebRTC changes (the real deltas)

1. **Signaling.** Browsers need SDP offer/answer + ICE candidates before a
   connection exists. Native↔native doesn't (go-libp2p's webrtc-direct
   exchanges them over custom UDP), but a browser cannot send custom UDP —
   so **browser peers need a signaling channel, and the relays are the one
   we already operate**: an ephemeral kind carrying `{cid, recipient,
   sdp/ice}` published scoped like the wantlist (SeenOn discipline, ADR
   0017), short TTL. This is Peertube's socket.io tracker-signaling role
   played by the event log.
2. **NAT traversal becomes someone's problem.** ICE needs STUN (cheap;
   Peertube ships public STUN list + `stun.framasoft.org` as the default —
   config/default.yaml `webrtc.stun_servers`), and without TURN a real
   share of pairs (CGNAT, symmetric NAT, UDP-blocking networks) never
   connect at all. TURN = an operated server — the same owner-side bucket
   as the operated seed relay from user-testing ticket 02. HTTP fallback
   covers the failure today and must keep covering it.
3. **IP exposure.** Yggdrasil gives pseudonymous `0200::/7` mesh addresses;
   WebRTC ICE candidates carry the peer's real (or at least interface)
   addresses to whoever ICE completes. Policy needed, not optional:
   WebRTC is for browser peers (capability advertised in the peer-address
   announcement ADR 0012 already defines) and for hole-punching fallback —
   never silently preferred over an available ygg route between two native
   nodes.
4. **The old speed claim, honestly.** Against yggdrasil, peer-direct
   WebRTC is one hop instead of mesh forwards — likely lower *streaming*
   latency once ICE lands, plus ICE's 0.2-2 s setup. Against a CDN-ish
   HTTP mirror it is usually *slower* to first byte; Peertube learned this
   loudly enough to restructure the feature once. "Faster than IPFS" is
   true-by-construction (no DHT anywhere, relay pub/sub discovery) but
   it's the wrong scoreboard: the number to measure is cohort delivery
   success rate and per-fetch time, three-way (ygg / webrtc / http),
   which is ticket 01.

## Spike verdict (2026-10-25, ticket 01, loopback pass)

Peer-direct WebRTC *is* competitive with ygg native↔native — on this
ladder it beat it outright (first byte 3 ms vs 124 ms, total p50 105 vs
293 ms at 5 MiB) — but for a reason worth stating plainly: a whole-object
stream over one ordered data channel skips bitswap's per-block request
machinery, so the win belongs to the protocol shape as much as the
transport. The honest scoreboard stays exactly where delta 4 put it:
HTTP mirrors still win first-byte (0 ms), ygg stays the privacy-first
tier by ladder order, and WebRTC's irreplaceable claim remains the
browser tier — the only direct path a browser has. go-libp2p's
webrtc-direct added nothing over ygg (both ~bitswap-over-a-pipe), which
retrospectives ADR 0038's pion-direct choice from prediction into
measurement. Full table, failure taxonomy, and the two protocol lessons
(ICE-connected ≠ data-flowing; trickle-before-SDP drops candidates) are
in ticket 01's `## Answer`.

## Peertube facts as verified today (not folklore)

- `develop` tree has **zero** files matching "webrtc" — the old core player
  is gone; P2P client code is the `p2p-media-loader` integration
  (`client/src/standalone/player/src/shared/p2p-media-loader/`:
  hls-plugin, segment-validator, redundancy-url-manager).
- Transport for it is still WebRTC, in the external npm library — instance
  config proves it: `webrtc.stun_servers` "used by the player to establish
  P2P connections" (config/default.yaml, develop).
- Discovery/announce: built-in BitTorrent tracker + WebSocket endpoints;
  "The web player needs at least one websocket (wss://) tracker";
  public tracker default is `private: true`; external
  `aquatic_ws` WebTorrent trackers named for scale (config/default.yaml
  `tracker:` block; `server/core/controllers/tracker.ts`).
- P2P is opt-in at the video level (migration `0675-p2p-enabled`).
- History caveat to research in the spike, not assumed here: the original
  v1-v3 in-core WebRTC playback was restructured/removed once (the exact
  PR/rationale chain should be quoted in the ADR if this feature proceeds).

## Design sketch (for the ADR, once greenlit)

- `pkg/swarm` host gains go-libp2p's WebRTC transport beside
  `YggTransport` + TCP (native tiers). Bitswap, direct mode, and the media
  module see only another reachable multiaddr.
- New ephemeral kind for signaling (offer/answer/ICE), p-tag recipient,
  CID-tagged, SeenOn-scoped, TTL'd; relays store it like any event —
  spam surface priced in ticket 02.
- Peer-address announcements carry a `webrtc` capability flag; rendezvous
  source selection (already an extensible seam, ADR 0017) prefers ygg when
  both ends are native.
- Browser tier: JS-interop WebRTC (the wasm engine already talks to JS for
  websockets; SDP rides relay events, DataChannel bytes feed the existing
  sha256-gated store path). Full libp2p-in-browser is explicitly not on
  the table.
- TURN: operator decision; until one exists, ICE failure = fallback,
  expected and measured, not an error state.

## Decisions needed (owner)

**Decided 2026-10-25:** (1) now, full implementation incl. browser tier;
(2) no TURN - public STUN by default, ICE failure = measured HTTP fallback;
(3) signaling kind = 21006 (ADR 0023 row added, ADR 0038 accepted design).

1. Now / after the test cohort / thesis-only (analysis without shipping)?
   The spike (ticket 01) is cheap and low-risk on the native tiers; the
   browser signaling half (ticket 02) is the part that could eat the
   pre-cohort window.
2. Will there be a TURN server alongside the operated relay, or is
   "fallback to HTTP on ICE failure" the accepted posture?
3. Kind-number reservation for signaling (apidocgen + relay operators).

## Sources

- PeerTube develop tree (files/config quoted above):
  https://github.com/Chocobozzz/PeerTube — config/default.yaml,
  server/core/controllers/tracker.ts, git trees API listing 2026-10-25.
- go-libp2p WebRTC transport:
  https://pkg.go.dev/github.com/libp2p/go-libp2p/p2p/transport/webrtc
- @peertube/p2p-media-loader (npm): https://www.npmjs.com/package/@peertube/p2p-media-loader
- WebTorrent tracker model (for the wss-tracker precedent Peertube names):
  https://github.com/webtorrent/bittorrent-tracker

## Current transport status (2026-11-11)

- Bitswap over Yggdrasil still exists on native builds; it was not removed
  in favor of WebRTC. What was retired in ticket 04 was the peer-plane
  event-fetch over WebRTC, not the media blob plane.
- The current media source ladder remains local → Bitswap → WebRTC → HTTP.
- WebRTC now serves media in UnixFS chunks with the same CID vocabulary as
  Bitswap, using a bounded manifest and per-chunk verification. See
  `research.md` and `docs/nips/webrtc-signaling.md`.
- A remaining availability gap is that composer-created attachments carry
  no external HTTP URL. The proposed Blossom upload and `imeta` URL are
  filed in `issues/06-blossom-upload-and-imeta-url.md`.
