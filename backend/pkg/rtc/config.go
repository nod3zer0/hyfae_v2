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

// ICEServer is one ICE server entry in the RTCIceServer dictionary
// shape: the URL(s) plus the username/credential a TURN relay
// requires. Both pion's native path (ICEServer.Username/Credential)
// and the browser's RTCPeerConnection constructor need the
// credentials as dictionary members — a turn: URL carrying them as
// userinfo is rejected on both, which is the failure this struct
// exists to prevent (the "unknown pc" wasm bug).
type ICEServer struct {
	URL        string `json:"url"`
	Username   string `json:"username,omitempty"`
	Credential string `json:"credential,omitempty"`
}

// Config parameterizes a Manager. Zero values select the defaults from
// docs/nips/webrtc-signaling.md's parameter table.
type Config struct {
	// IceServers is the ICE server list: public STUN URLs plus any TURN
	// relays, each TURN entry carrying its username/credential pair as
	// STRUCTURED fields — the RTCIceServer dictionary shape both
	// consumers require. A turn URL with credentials in userinfo
	// (turn:user:pass@host) is rejected by the browser's
	// RTCPeerConnection constructor ("Both username and credential are
	// required") and unparseable by stun.ParseURI on native, which is
	// how the wasm media tier failed every transfer with "unknown pc"
	// (the constructor threw inside the bridge's op:"new", the
	// registration never happened, and the first sequenced call
	// surfaced the miss). STUN entries leave the credential fields
	// empty.
	IceServers []ICEServer

	// WhoHasWait is the fetcher's have-collection window (20 s default);
	// the who-has is re-issued once at the halfway mark because ephemeral
	// fan-out mutes silently when no listener is attached. 20 s, not the
	// original 8 s: relay rate limiting stretches one who-has→have round
	// trip past 8 s (live 2026-11-22 — "no responder" while the holder
	// was answering), and a window that closes before the have lands
	// wastes the whole handshake.
	WhoHasWait time.Duration
	// JitterMax decorrelates server claims (2 s default): a server waits
	// random(0, JitterMax) before answering who-has, then suppresses if
	// MaxServers peers already claimed — the Fulfiller's discipline.
	JitterMax time.Duration
	// ServeTTL bounds one served session, including its idle waits
	// (30 s default).
	ServeTTL time.Duration
	// FetchCap bounds one whole fetch attempt (40 s default) — sized for
	// relay-rate-limited signaling (the window plus the SDP/ICE hops at
	// seconds-per-hop); the ladder's HTTP rung takes the remainder of
	// media.get's 60 s budget.
	FetchCap time.Duration
	// ConnectBudget bounds route bring-up per swarm fetch (BUG 3): a
	// route whose ICE/DTLS never completes must not pin the connect
	// barrier for the whole FetchCap while healthy routes sit idle.
	// Default FirstByteCap — the same budget a first DATA frame gets.
	ConnectBudget time.Duration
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

	// ChunkStore enables manifest-capable chunk negotiation. Nil keeps
	// the whole-file-only behavior used by isolated rtc harnesses.
	ChunkStore ChunkStore
	// ServeChunks gates every piece using the host's shared serving policy and
	// allowance. Nil is fail-closed for chunk requests; whole-file serving
	// remains unchanged.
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

	// VirtualNet replaces pion's real network interface layer with a
	// virtual one (pion/transport's vnet) for NAT-traversal tests. A
	// TEST seam, never a production one — like LoopbackOnlyICE it is
	// applied only in engine_native.go where the SettingEngine exists;
	// the js build ignores it (the browser owns ICE there and a virtual
	// net would be unreachable). A nil value runs the real stack. The
	// field's type is rtc.VNetHook (native-tagged; zero cost on js).
	VirtualNet VNetHook
}

func (c Config) withDefaults() Config {
	if c.WhoHasWait <= 0 {
		c.WhoHasWait = 20 * time.Second
	}
	if c.JitterMax <= 0 {
		c.JitterMax = 2 * time.Second
	}
	if c.ServeTTL <= 0 {
		c.ServeTTL = 30 * time.Second
	}
	if c.FetchCap <= 0 {
		c.FetchCap = 40 * time.Second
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
	if c.ConnectBudget <= 0 {
		c.ConnectBudget = c.FirstByteCap
	}
	// ICE scheme filtering: STUN always, TURN only when the host
	// configured it (ticket 07 reversed the no-TURN posture — a TURN
	// URL is a relay client, so it never ships in the default list,
	// but a configured one is a deliberate fallback for the peers
	// direct ICE cannot reach). Filtering writes a fresh slice, never
	// the caller's array. TURN entries keep their structured
	// username/credential; STUN entries never carry one.
	var ice []ICEServer
	for _, s := range c.IceServers {
		if strings.HasPrefix(s.URL, "stun:") || strings.HasPrefix(s.URL, "stuns:") ||
			strings.HasPrefix(s.URL, "turn:") || strings.HasPrefix(s.URL, "turns:") {
			ice = append(ice, s)
		}
	}
	c.IceServers = ice
	return c
}

// connectGrace returns the bounded route bring-up window (BUG 3),
// defaulted to FirstByteCap when unset.
func (c Config) connectGrace() time.Duration {
	if c.ConnectBudget > 0 {
		return c.ConnectBudget
	}
	return c.FirstByteCap
}
