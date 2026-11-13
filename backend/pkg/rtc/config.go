// Package rtc is the relay-signaled WebRTC session layer: a pion session
// manager plus the hyfae-media/1 frame codec, per ADR 0038 and
// docs/nips/webrtc-signaling.md. Manager serves media blobs, one session per
// blob; Nostr events travel exclusively through relays (ADR 0051).
//
// Deliberate constraints that shape the package:
//
//   - pion and stdlib only — no libp2p, no network/media imports. The
//     signalling vocabulary (network.MediaSignal) is translated to Signal
//     at the composition root (wire_webrtc.go), the same seam doctrine as
//     pkg/swarm's SetFetch closures: policy outside, facts inside.
//   - Compiles for native AND js/wasm. Everything that differs between
//     the two lives in engine_native.go / engine_js.go (pion's js shim
//     drives the browser's own RTCPeerConnection; ICE belongs to the
//     browser there, and there is no UDP listener to tune).
//   - Neither service knows anything about relays: both consume Signal
//     values their host already p-scoped and SeenOn-scoped, and emit signals
//     back on a channel for the host to sign and publish. The sha256 gate
//     inside Fetch is transport-internal belt two; the ladder's
//     handleGet.verifyPath stays the only acceptance gate that matters on the
//     blob plane, and network.parseAndVerifyEvent on the peer one.
package rtc

import (
	"strings"
	"time"
)

// Config parameterizes a Manager. Zero values select the defaults from
// docs/nips/webrtc-signaling.md's parameter table.
type Config struct {
	// IceServers is the ICE server list — public STUN URLs only, and
	// only stun:/stuns: URLs survive: withDefaults filters the rest out
	// on every build. The owner decision behind ADR 0038 is that pairs
	// needing a relay fall back to HTTP, and on native pion a turn: URL
	// here *is* a TURN client — the posture cannot rest on nobody
	// typing one. If every entry is filtered away the list is simply
	// empty (host candidates only), which the HTTP tier absorbs.
	IceServers []string

	// WhoHasWait is the fetcher's have-collection window (8 s default);
	// the who-has is re-issued once at the halfway mark because ephemeral
	// fan-out mutes silently when no listener is attached.
	WhoHasWait time.Duration
	// JitterMax decorrelates server claims (2 s default): a server waits
	// random(0, JitterMax) before answering who-has, then suppresses if
	// MaxServers peers already claimed — the Fulfiller's discipline.
	JitterMax time.Duration
	// ServeTTL bounds one served session, including its idle waits
	// (30 s default).
	ServeTTL time.Duration
	// FetchCap bounds one whole fetch attempt (25 s default) — the
	// ladder must not be the reason media.get's 60 s budget expires.
	FetchCap time.Duration
	// FirstByteCap bounds the wait for the first DATA frame after the
	// SDP exchange (10 s default). Ticket 01 proved this is load-bearing
	// rather than belt-and-braces: ICE can report connected while DTLS
	// blackholes forever on a hairpinned pair, so ICE state is not
	// evidence of a data path; only the first frame is.
	FirstByteCap time.Duration

	// MaxServers is the soft cap on concurrent claims per handle (2) —
	// soft in word and in fact: a have is p-tagged to the fetcher alone,
	// so a server only ever sees its own claims for a handle and cannot
	// count rivals it never heard. Real herd control is JitterMax here
	// plus the enforced MaxSessions; this field costs nothing and would
	// start meaning something the day claims fan to the candidate set.
	MaxServers int
	// MaxSessions caps served sessions per requesting peer (2), claims
	// included at the gate and re-checked at choose — this one is
	// enforced, and is the load-bearing concurrency bound.
	MaxSessions int
	// ChunkSize is the DATA payload size (64 Ki default — below the
	// SCTP message headroom, above the per-frame tax).
	ChunkSize int

	// ChunkStore enables negotiation with manifest-capable peers. Nil retains
	// the compatible whole-file-only behavior used by isolated rtc harnesses.
	ChunkStore ChunkStore
	// ServeChunks gates every piece using the host's shared serving policy and
	// allowance. Nil is fail-closed for chunk requests; whole-file compatibility
	// serving remains unchanged for older peers.
	ServeChunks ServeChunks
	// OnPieceVerified is optional progressive-playback/observability plumbing.
	// A callback means the leaf is already durable and independently verified,
	// not that callbacks arrive in file order.
	OnPieceVerified PieceVerified
	// FetchPosition is the host's current playback byte offset. The scheduler
	// prioritizes a short sequential window from this position before using
	// source rarity farther ahead. Zero starts playback at the file head.
	FetchPosition int64
	// SwarmLookAhead is how many pieces from FetchPosition prefer sequential
	// order. Farther pieces prefer the minority of advertised sources. Zero
	// selects 8 pieces (2 MiB at the canonical leaf size).
	SwarmLookAhead int
	// MaxSources bounds simultaneous peer connections in one fetch (default 2).
	MaxSources int
	// SwarmWait is the short collection window after the first responder
	// (default 250 ms), rather than waiting out the no-responder timeout.
	SwarmWait time.Duration

	// LoopbackOnlyICE pins ICE gathering to loopback candidates. A TEST
	// posture, never a production one: on this project's spike machine,
	// same-LAN pairs pick a hairpinned LAN↔LAN candidate pair and ~1 in
	// 6 of those DTLS handshakes blackhole forever (ticket 01's
	// LAN-candidate hazard), which would make the loopback tests flaky
	// for reasons unrelated to the code under test. Production leaves
	// this false and relies on the FirstByteCap + fallthrough instead —
	// that cap exists precisely because ICE success is not delivery.
	// Native-only by construction (engine_js.go has no SettingEngine to
	// set it on; the browser gathers what the browser gathers).
	LoopbackOnlyICE bool
}

func (c Config) withDefaults() Config {
	if c.WhoHasWait <= 0 {
		c.WhoHasWait = 8 * time.Second
	}
	if c.JitterMax <= 0 {
		c.JitterMax = 2 * time.Second
	}
	if c.ServeTTL <= 0 {
		c.ServeTTL = 30 * time.Second
	}
	if c.FetchCap <= 0 {
		c.FetchCap = 25 * time.Second
	}
	if c.FirstByteCap <= 0 {
		c.FirstByteCap = 10 * time.Second
	}
	if c.MaxServers <= 0 {
		c.MaxServers = 2
	}
	if c.MaxSessions <= 0 {
		c.MaxSessions = 2
	}
	if c.ChunkSize <= 0 {
		c.ChunkSize = 64 << 10
	}
	if c.MaxSources <= 0 {
		c.MaxSources = 2
	}
	if c.SwarmWait <= 0 {
		c.SwarmWait = 250 * time.Millisecond
	}
	if c.SwarmLookAhead <= 0 {
		c.SwarmLookAhead = 8
	}
	// ICE scheme filtering: STUN always, TURN only when the host
	// configured it (ticket 07 reversed the no-TURN posture — a TURN
	// URL is a relay client, so it never ships in the default list,
	// but a configured one is a deliberate fallback for the peers
	// direct ICE cannot reach). Filtering writes a fresh slice, never
	// the caller's array.
	var ice []string
	for _, u := range c.IceServers {
		if strings.HasPrefix(u, "stun:") || strings.HasPrefix(u, "stuns:") ||
			strings.HasPrefix(u, "turn:") || strings.HasPrefix(u, "turns:") {
			ice = append(ice, u)
		}
	}
	c.IceServers = ice
	return c
}
