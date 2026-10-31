# Research: fetching unloaded users over the want-list vs yggdrasil, and yggdrasil-in-wasm feasibility

Date: 2026-10-31. Triggered by the question: when scrolling to a user
whose posts/profile are not loaded locally and not reachable on nostr
relays, should the app fetch via the want-list pull or a direct
yggdrasil connection — and could the yggdrasil tier ever run inside the
wasm/browser build (WebRTC or otherwise)?

## Verdict (TL;DR)

1. **The want-list pull is the designed missing-content path on every
   tier, including wasm, and it is live in production today** — both the
   requester and the responder are wired in the FFI engine. A want routed
   over the shared nostr relays is answered by ANY peer holding the data,
   desktop yggdrasil nodes included (fulfillers read coordination kinds
   over the relay leg). For a wasm client, "not on nostr relays" is only
   a hard stop if NO relay-connected peer holds the content either.
2. **The direct yggdrasil fetch (DirectFetcher, ADR 0017, ticket 16) is
   implemented and tested but NOT wired anywhere in production** — and
   the transport piece it needs (a PeerDialer implementation) does not
   exist yet even on desktop. `SetDirectFetcher` is called only from
   `backfill_directmode_test.go`; `PeerDialer` exists only as the
   interface + PeerManager + tests. So "direct connection through
   yggdrasil" is a designed, half-built, currently-dormant path.
3. **Yggdrasil in wasm is technically feasible, more cheaply than
   expected.** Empirically verified this session: our pinned
   yggdrasil-go v0.5.14 (core + ironwood + quic-go + the
   gVisor/yggstack netstack) compiles clean for `GOOS=js GOARCH=wasm`
   with a ~6-line patch — the only blockers upstream are `HTTPClient`/
   `Host` fields that coder/websocket's browser dialect lacks in
   `link_ws.go`/`link_wss.go`. Upstream officially closed browser support
   as "not planned" (issue #381, Oct 2023), but that predates the v0.5
   ws://|wss:// link types, which are exactly the browser-originated
   transport a web page needs.
4. **WebRTC-in-wasm is already shipped in this codebase** (pkg/rtc,
   ADR 0038): pion/webrtc v4 drives the browser's own RTCPeerConnection
   (`engine_js.go`), signaled over nostr relays (kind 21006) — but for
   the media tier, not as an yggdrasil link. A WebRTC link type for
   yggdrasil core does not exist anywhere upstream.

## What the app does today (verified in-tree)

Production wiring in `cmd/hyfae_ffi/engine.go`:

- `startBackfill` (engine.go:1855-1977): `network.NewBackfill` over the
  merged MultiSource (repobridge + wire cache), with `NewFulfiller` +
  `Subscriber` on the coordination kinds (21000 want / 21003 Have /
  21004 Fetch / 21005 reject), subscribed goroutine-deferred at
  engine.go:1960. The doc block at 1837-1848 says it plainly: before
  user-search ticket 01 the fulfiller/subscriber were test-only and
  every want-list "broadcast into a network where every peer ignored
  them"; now every node answers.
- The whole want-list rides the relay plane (`WSSDialer`), which is the
  one transport that exists on the js/wasm tier — so the callback chain
  "miss -> want -> Have -> fetch -> verbatim event" works identically in
  the browser build. On a relay-miss of a scrolled-to user,
  `Backfill.RequestByID`/sweeps issue the want; the fulfiller of ANY
  reachable peer (including desktop ygg nodes that share a relay)
  answers over the same relays.
- `pkg/v3/network/backfill.go:636-660` (`RequestByID`): if a
  DirectFetcher were configured it would be tried first ("asking an
  already-connected peer directly is faster than a relay round trip"),
  falling back to the relay-based fetch on `ErrNoDirectSource` or when
  none is configured. Nil-wired today, so direct mode is inert.
- `pkg/v3/network/directfetch.go`: DirectFetcher hops a bounded chain of
  connected peers (MaxHops 3), content-hash-verifying every response —
  design complete, transport-less. `pkg/v3/network/peer.go` defines
  `PeerAddr` (ygg addr / libp2p multiaddr / .onion) and the `PeerDialer`
  interface; no implementation exists outside tests.
- The yggdrasil tier that DOES run on desktop: `pkg/v3/network/p2p/`
  (`yggdrasil.Node` = embedded yggdrasil-go core + yggstack gVisor
  netstack; `swarm.SwarmHost` = go-libp2p over a custom `/ygg/`
  multiaddr transport, `transport.go`, Bitswap for media blocks).
  js tier: `yggdrasil_stub.go` returns "not available on this
  platform"; `wire_swarm_stub.go`/`service_stub.go` (nop2p) announce
  and wire nothing.
- The media plane's browser answer is relay-signaled WebRTC
  (pkg/rtc, `wire_webrtc.go`, engine.go:457): the browser fetches
  attachments p2p from desktop friends without yggdrasil. Events
  (posts/profiles) have no equivalent direct-browser path today — the
  want-list serves them instead.

## Upstream research

- **Issue #381 ("WASM support")**: the user's link. Requested compiling
  yggdrasil to WASM for browser/extension use (iShift). Discussed:
  WebSockets as a foundational transport, WebRTC for raw datagrams with
  "hubs/hybrid" peers (Saiv46), full JS reimplementation (kotovalexarian
  — mirroring js-ipfs, WebTorrent, node-Tor precedents). Blockers named:
  no browser-native TCP/UDP/IPv6 stack, browser cannot listen, platform
  "too different and limited". **Closed as "not planned" by neilalexander,
  Oct 2023** — i.e. before v0.5 shipped the ws link types.
- **v0.5 link types**: `src/core/link_ws.go` + `link_wss.go` exist on
  master and in our pinned v0.5.14 (subdir `ygg-ws` subprotocol);
  upstream config docs list `ws://`/`wss://` as peering schemes to get
  through HTTP infrastructure/reverse proxies/CDNs. `wss` listener is
  intentionally absent upstream ("use WS listener behind reverse
  proxy instead" — link_wss.go) — exactly the shape a browser needs:
  a Caddy/nginx URL path proxied to a ygg ws listener.
- **Public mesh census**: the official public-peers list has 2 `ws://`
  peers (ygg1/ygg2.mk16.de, Germany) and **zero `wss://`**. A browser
  page served over HTTPS cannot open `ws://` (mixed content), so in
  practice we must host our own wss-terminating bridge peer — natural
  home: the same boxes that already host our nostr relays (terminate
  TLS at the proxy, path-route `/ygg-ws` to the ygg ws listener). One
  such bridge makes the whole public ygg mesh reachable from every
  browser client, peer-to-browser and browser-to-peer: the browser node
  is a leaf with an outbound-only link, and ygg routing still delivers
  inbound sessions to a leaf over its outbound link, so the browser is
  fully reachable once peered.
- **js-ipfs precedent (user's second link)**: browser nodes join via
  WebSocket + WebRTC transports with delegated/circuit relay — the same
  "outbound-only leaf through Infrastructure bridges" shape. It validates
  the architecture; it does not mean we should swap the p2p plane to
  js-libp2p (ours is go-libp2p-go over ygg multiaddrs — protocol-twin
  interop with a js stack would be a second network implementation to
  maintain).

## Empirical wasm-compile probe (this session)

Scratch probe at /tmp/yggwasmprobe (main.go imports
`yggdrasil-go/src/core` + `yggstack/src/netstack` at our pinned
versions, go.mod from backend's go.mod):

1. **Unpatched (`GOOS=js GOARCH=wasm go build`)**: the ENTIRE dependency
   tree type-checks except exactly four lines: `websocket.DialOptions`
   literals in `link_ws.go:121/129` and `link_wss.go:50/59` setting
   `HTTPClient:` and `Host:` — fields that do not exist in
   coder/websocket's js build (the browser's WebSocket API owns the
   HTTP handshake). Notably ironwood, quic-go v0.60 and the gVisor
   netstack all pass.
2. **Patched copy** (/tmp/yggpatched): removed the two fields (4 lines),
   `_ =` for the now-unused TCP dialer, one now-unused `net/http` import.
   **Core compiles; full probe including yggstack/gVisor compiles.
   PROBE_EXIT=0.**
3. Runtime honesty: compile-clean is not the whole patch. The native ws
   dial additionally does DNS + a TCP-dialer health probe
   (`findSuitableIP`, `l.tcp.dialerFor`) which will fail at runtime in a
   browser; the real js variant should bypass both and hand the
   ws/wss URL straight to `websocket.Dial` (coder/websocket's js dialect
   dials via the page's WebSocket API and accepts `Subprotocols:
   ygg-ws`). Estimate: one build-tagged `dial_js.go` twin of ~40 lines,
   upstreamable as a PR since upstream registers link types in one place.
4. Remaining unknowns not yet proven: actually peering from a browser
   context (no browser available in this environment for a live test),
   ironwood routing under js (nothing suggests a problem — pure-Go
   crypto/routing), and go-libp2p for the Bitswap swarm plane (NOT
   probed; not needed for event fetch).

## Options, ranked for the app's actual goal

**A. Do nothing new on the fetch path (status quo, works today).**
Wasm relies on the want-list. Coverage gap: content that exists ONLY on
peers sharing no relay with the requester. Because every desktop node
sits on relays by design, this gap needs the ygg-only/offline-enclave
topology to matter. Zero work.

**B. Wire the dormant direct path (desktop first), then ygg-in-wasm as a
fetch-capable leaf.** Prerequisite regardless of wasm: a ygg
`PeerDialer` implementation + `SetDirectFetcher` wiring in the engine
(native). Then the wasm half: vendor/fork yggdrasil-go with the js dial
twin, boot the core listen-less with `core.Peer{URI:"wss://<our
bridge>/ygg-ws"}`, expose its netstack dial as the same PeerDialer, run
one bridge peer on relay infra. Browser then fetches events direct from
any ygg peer (and can BE fetched from). Estimated: the engine-side glue
is the bulk of it; the ygg port itself is days, not months.

**C. Yggdrasil link over WebRTC.** Possible in principle (pion wasm is
proven in-repo), but needs a brand-new link type on both ends + a
signaling channel (nostr relays, per pkg/rtc's existing pattern), and it
buys exactly one thing over B: NAT-free browser<->desktop peering with
NO bridge server. Not worth doing before B; revisit if bridge hosting
becomes the bottleneck.

**Not recommended**: porting the go-libp2p Bitswap swarm to wasm (media
already has the WebRTC rung, ADR 0038) or reimplementing the network in
JS (node-Tor/js-ipfs style — doubles the network codebase).

## Open follow-ups

- The 6-line compile patch + js dial twin: candidate for an upstream PR
  to yggdrasil-go (their tree has no js build tags anywhere).
- Decide whether the DirectFetcher/PeerDialer wiring becomes a ticket
  (native first, as designed in ADR 0017/ticket 16).
- If B is built: pick the bridge peer hostname/TLS path, add ws listener
  options to `yggdrasil.NewNode` (current defaultPeers are `tls://`
  only), and extend the wasm engine's engineConfigSpec to opt in.
- Live browser test still owed (no browser in this env — everything
  above the compile line is verified by build, not by a peering run).
