package media

import (
	"context"
	"os"
	"slices"
	"sync"
	"time"
)

// webrtcFetchTimeout bounds one whole relay-signaled WebRTC attempt at
// the source layer — the NIP's FETCH_CAP (docs/nips/webrtc-signaling.md).
// The rtc.Manager applies the same cap to its own half; this one exists
// because the ladder must not trust a closure to police itself, the way
// bitswapFetchTimeout does for the swarm tier. A dead signaling leg or a
// peer whose ICE never connects costs the ladder 25 s and then walks on
// to HTTP — measured in ticket 01 as the price of the ICE-failure case,
// and the reason this rung sits below bitswap and above HTTP, never
// first (ADR 0038).
const webrtcFetchTimeout = 25 * time.Second

// WebRTCSource is the direct-peer tier of the fixed fetch priority:
// bytes streamed over a WebRTC data channel from a peer found through
// the relays (kind 21006 who-has/have/choose, ADR 0038). Like
// BitswapSource it holds no networking of its own — the composition
// root hands it two closures against the live rtc.Manager and the live
// peer view, because both come up after engine construction:
//
//   - fetch runs the requester half of the handshake and returns a temp
//     path holding the received bytes;
//   - candidates answers "which peers should I ask for this sha256" —
//     the ranking policy (browser-only peers first, ygg-capable peers
//     only once the ygg tier has had its turn) lives there, in the
//     wiring, not here.
//
// Unwired (manager not up, feature toggled off at build, no peers known)
// the source declines with os.ErrNotExist — the fast fall-through the
// ladder reads as "not this rung", identical to an offline swarm, so
// switching this tier off is indistinguishable from it never existing.
// The module's own gate re-verifies whatever path comes back against the
// imeta sha256, so a lying server poisons nothing but its own bandwidth.
//
// The same source serves the browser tier unchanged: under js/wasm the
// closure talks to pion's RTCPeerConnection shim, and this file compiles
// and behaves the same because it never touches a socket itself.
type WebRTCSource struct {
	mu         sync.RWMutex
	fetch      func(ctx context.Context, sha256, cid string, candidates []string) (string, error)
	candidates func(ctx context.Context, sha256 string) []string
}

// SetFetch installs (or with nil closures, removes) the live rtc plumbing.
// Safe to call any time; a running fetch holds its own read of the old
// closures and finishes or times out on its own (BitswapSource's rule
// verbatim — a swap never tears one call across two managers).
func (w *WebRTCSource) SetFetch(fetch func(ctx context.Context, sha256, cid string, candidates []string) (string, error), candidates func(ctx context.Context, sha256 string) []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.fetch, w.candidates = fetch, candidates
}

// Kind names the source for get-response provenance — the string the
// fabric proof asserts on GetResponse.Source.
func (w *WebRTCSource) Kind() string { return "webrtc" }

// Fetch asks the candidate peers for the blob. The sha256 is mandatory
// (the who-has's x tag and the module's verification key are the same
// value; a query without one has nothing to signal or verify with, so it
// declines like any other miss), the CID rides along optionally for the
// server that indexes by it. The post author, when known, is prepended
// to the capability-derived candidates: capability discovery can only
// name peers whose kind-11004 this node has seen, while the uploader is
// a direct holder hint even before that document arrives. The module
// still verifies whatever comes back, so an unexpected author response
// cannot poison the store. Declines — unwired, no candidates known,
// or the transfer itself failed — all surface as errors, with
// os.ErrNotExist reserved for "don't even try", so the ladder's walk
// costs nothing on an empty peer view.
func (w *WebRTCSource) Fetch(ctx context.Context, q FetchQuery) (string, error) {
	if q.SHA256 == "" {
		return "", os.ErrNotExist
	}
	w.mu.RLock()
	fetch, cand := w.fetch, w.candidates
	w.mu.RUnlock()
	if fetch == nil || cand == nil {
		return "", os.ErrNotExist
	}
	peers := cand(ctx, q.SHA256)
	if q.Author != "" && !slices.Contains(peers, q.Author) {
		peers = append([]string{q.Author}, peers...)
	}
	if len(peers) == 0 {
		return "", os.ErrNotExist
	}

	fetchCtx, cancel := context.WithTimeout(ctx, webrtcFetchTimeout)
	defer cancel()
	path, err := fetch(fetchCtx, q.SHA256, q.CID, peers)
	if err != nil {
		return "", err
	}
	return path, nil
}
