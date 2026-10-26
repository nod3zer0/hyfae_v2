package media

import (
	"context"
	"fmt"
	"os"

	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
)

// bitswapFetchTimeout bounds one whole-file Bitswap fetch through the
// priority walk — the same order of magnitude pkg/swarm's Prefetcher
// uses for its own tryBitswap tier, chosen so a slow swarm (dialing a
// far peer, chunk at a time) gets a real chance while a dead one
// doesn't stall media.get past the point the HTTP tiers below it would
// have finished.
const bitswapFetchTimeout = 45 * time.Second

// BitswapSource is the P2P tier of the fixed fetch priority (lvp-
// finishing ticket 05, ticket 21's minimal wiring): bytes from any
// connected swarm peer, before the hinted-mirror and Blossom HTTP
// tiers. It has no swarm dependency of its own — the composition root
// hands it the fetch closure against the live host, because the host
// comes up asynchronously (the swarm module's Run starts it after
// engine construction) while sources are added before the engine is
// built. Until SetFetch lands (swarm not yet started), Fetch fails fast
// with os.ErrNotExist so the priority walk falls straight through to
// HTTP, and after a swarm stop it fails the same way again.
//
// The fetch closure itself is the strategy adapter ticket 21's notes
// describe: "the [strategy] adapter is where the two meet" — the v3
// media store and the swarm blockstore stay separate stores, and the
// closure (in cmd/hyfae_ffi/engine.go) bridges them by reconstructing
// the file through the swarm host's own blockstore and Bitswap.
//
// What the source returns is a temp file holding the whole
// reconstructed file — the module's own gate re-verifies it against the
// imeta sha256 before the bytes are accepted, so this tier can never
// poison the store even if a peer serves wrong blocks.
type BitswapSource struct {
	mu    sync.RWMutex
	fetch func(ctx context.Context, rootCID string) (string, error)
}

// SetFetch installs (or with nil, removes) the live-host fetch function.
// Safe to call any time — a running media.get holds its own read of the
// current function, so a swap mid-fetch never tears one call across two
// hosts (an old host's in-flight fetch just finishes or times out on
// its own).
func (b *BitswapSource) SetFetch(f func(ctx context.Context, rootCID string) (string, error)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fetch = f
}

// Kind names the source for get-response provenance.
func (b *BitswapSource) Kind() string { return "bitswap" }

// Fetch reconstructs the file over the swarm. The CID the imeta tag
// carries is authoritative (a sha256-derived raw-leaf CID never
// round-trips a chunked DAG); without one there is no address to ask
// peers for, so this tier declines with os.ErrNotExist rather than
// guessing.
func (b *BitswapSource) Fetch(ctx context.Context, q FetchQuery) (string, error) {
	if q.CID == "" {
		return "", os.ErrNotExist
	}
	b.mu.RLock()
	f := b.fetch
	b.mu.RUnlock()
	if f == nil {
		return "", os.ErrNotExist
	}

	fetchCtx, cancel := context.WithTimeout(ctx, bitswapFetchTimeout)
	defer cancel()
	path, err := f(fetchCtx, q.CID)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", os.ErrNotExist
	}
	return path, nil
}

// NewTempFilePath gives the composition root (and only it — the source
// itself is storage-agnostic) the temp-file convention a fetch closure
// writes its result to: the OS temp dir, media-prefixed, so an
// interrupted fetch's leftover is identifiable and the module's
// read-and-remove cycle in handleGet still reaps it on the next cycle.
func NewTempFilePath() (string, error) {
	f, err := blobfile.CreateTemp("", "media-bitswap-*")
	if err != nil {
		return "", fmt.Errorf("media: bitswap temp file: %w", err)
	}
	name := f.Name()
	f.Close()
	return name, nil
}
