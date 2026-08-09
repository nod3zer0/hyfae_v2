//go:build !nop2p

package swarm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ipfs/go-cid"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

const (
	defaultPrefetchInterval = 30 * time.Second
	maxPrefetchBatch        = 50
	maxConcurrentPeers      = 3
	maxPrefetchSize         = 2 * 1024 * 1024 * 1024 // 2 GiB — a safety valve, not a design limit now that files are chunked
	bitswapConnectTimeout   = 5 * time.Second
	bitswapFetchTimeout     = 30 * time.Second
)

type Prefetcher struct {
	db       *store.DB
	dataDir  string
	interval time.Duration

	// host gives access to the libp2p Host (to connect to candidate peers)
	// and the Bitswap exchange (to fetch their blocks). nil in tests that
	// don't need it; guarded before use.
	host *SwarmHost

	inflight sync.Map
	cancel   context.CancelFunc
}

type pendingItem struct {
	Cid       string
	Sha256    string
	URL       string
	AuthorPub string
}

func NewPrefetcher(db *store.DB, dataDir string, host *SwarmHost) *Prefetcher {
	return &Prefetcher{
		db:       db,
		dataDir:  dataDir,
		interval: defaultPrefetchInterval,
		host:     host,
	}
}

func (p *Prefetcher) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go p.loop(ctx)
	log.Println("[prefetch] Started background media prefetcher")
}

func (p *Prefetcher) Stop() {
	if p.cancel != nil {
		p.cancel()
	}
}

func (p *Prefetcher) loop(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.tick(ctx)
		}
	}
}

// tick runs one prefetch cycle: gather pending items, try Bitswap (the
// primary transfer tier — connects to candidate peers and can pull
// different blocks of one file from different peers concurrently), then
// fall back to Blossom for whatever's left.
func (p *Prefetcher) tick(ctx context.Context) {
	rows, err := p.db.Q.GetPendingP2PMedia(ctx, maxPrefetchBatch)
	if err != nil || len(rows) == 0 {
		return
	}

	me, err := p.db.Q.GetUser(ctx)
	if err != nil {
		return
	}

	var items []*pendingItem
	for _, r := range rows {
		if _, loaded := p.inflight.LoadOrStore(r.Sha256Hash, true); loaded {
			continue
		}
		items = append(items, &pendingItem{
			Cid:       r.Cid,
			Sha256:    r.Sha256Hash,
			URL:       r.Url,
			AuthorPub: r.AuthorPub,
		})
	}
	if len(items) == 0 {
		return
	}
	all := items

	remaining := p.tryBitswap(ctx, me.NostrPub, items)
	downloaded := len(items) - len(remaining)

	if len(remaining) > 0 && blossomEnabled(ctx, p.db) {
		var withURL []*pendingItem
		for _, item := range remaining {
			if item.URL != "" {
				withURL = append(withURL, item)
			}
		}
		downloaded += p.downloadFromBlossom(ctx, withURL)
	}

	for _, item := range all {
		p.inflight.Delete(item.Sha256)
	}

	if downloaded > 0 {
		log.Printf("[prefetch] tick complete: %d/%d downloaded", downloaded, len(all))
	}
}

// bitswapCandidate is a peer worth connecting to over libp2p for a Bitswap fetch.
type bitswapCandidate struct {
	peerID     string
	multiaddrs string // JSON array, as stored in p2p_peer_addr.multiaddrs
}

// tryBitswap attempts to resolve as many items as possible over
// libp2p/Bitswap and returns the ones that weren't. Skips entirely if this
// process has no SwarmHost (e.g. unit tests exercising only Blossom).
func (p *Prefetcher) tryBitswap(ctx context.Context, myPub string, items []*pendingItem) []*pendingItem {
	if p.host == nil {
		return items
	}

	byAuthor := make(map[string][]*pendingItem)
	for _, item := range items {
		byAuthor[item.AuthorPub] = append(byAuthor[item.AuthorPub], item)
	}

	resolved := make(map[string]bool, len(items))
	for authorPub, authorItems := range byAuthor {
		authorShort := authorPub[:min(8, len(authorPub))]
		candidates := p.bitswapCandidates(ctx, myPub, authorPub)
		if len(candidates) == 0 {
			log.Printf("[prefetch] Bitswap: no candidate peers known for author %s (%d items)", authorShort, len(authorItems))
			continue
		}
		// If none of these candidates are actually reachable, don't waste
		// bitswapFetchTimeout per item waiting on an exchange with no one
		// to ask — that adds up fast across many authors/ticks and starves
		// the Blossom fallback of any chance to run in time.
		if !p.connectCandidates(ctx, candidates) {
			log.Printf("[prefetch] Bitswap: could not connect to any of %d candidate(s) for author %s", len(candidates), authorShort)
			continue
		}

		for _, item := range authorItems {
			itemShort := item.Sha256[:min(8, len(item.Sha256))]
			root, err := cid.Decode(item.Cid)
			if err != nil {
				log.Printf("[prefetch] Bitswap: item %s has unparseable cid %q: %v", itemShort, item.Cid, err)
				continue
			}
			fetchCtx, cancel := context.WithTimeout(ctx, bitswapFetchTimeout)
			err = p.fetchViaBitswap(fetchCtx, root, item.Sha256)
			cancel()
			if err != nil {
				log.Printf("[prefetch] Bitswap: fetch failed for %s from author %s: %v", itemShort, authorShort, err)
				continue
			}
			resolved[item.Sha256] = true
			log.Printf("[prefetch] Cached %s via Bitswap", itemShort)
		}
	}

	if len(resolved) == 0 {
		return items
	}
	remaining := make([]*pendingItem, 0, len(items)-len(resolved))
	for _, item := range items {
		if !resolved[item.Sha256] {
			remaining = append(remaining, item)
		}
	}
	return remaining
}

// bitswapCandidates gathers dialable (PeerID, Multiaddrs) pairs for an
// author: their own announced address plus anyone we and they both follow
// (a store-and-forward relay set — they may have already fetched/relayed
// this content even if the original author is offline).
func (p *Prefetcher) bitswapCandidates(ctx context.Context, myPub, authorPub string) []bitswapCandidate {
	var out []bitswapCandidate
	if addr, err := p.db.Q.GetPeerAddrIfOnline(ctx, authorPub); err == nil && addr.PeerID != "" {
		out = append(out, bitswapCandidate{peerID: addr.PeerID, multiaddrs: addr.Multiaddrs})
	}
	followers, err := p.db.Q.GetCommonFollowsWithAddrs(ctx, dbgen.GetCommonFollowsWithAddrsParams{
		FromPub:   myPub,
		FromPub_2: authorPub,
	})
	if err == nil {
		for _, f := range followers {
			if f.PeerID != "" {
				out = append(out, bitswapCandidate{peerID: f.PeerID, multiaddrs: f.Multiaddrs})
			}
		}
	}
	return out
}

// connectCandidates best-effort connects to each candidate concurrently,
// skipping any already connected. Bitswap can only ask peers it's already
// connected to — nothing in this codebase auto-dials peers otherwise, so
// this has to happen before a fetch. Returns whether at least one candidate
// ended up connected — callers should skip the (slow, timeout-bound) fetch
// attempt entirely if not, rather than waiting out a fetch timeout with no
// one to ask.
func (p *Prefetcher) connectCandidates(ctx context.Context, candidates []bitswapCandidate) bool {
	var wg sync.WaitGroup
	var anyConnected atomic.Bool
	for _, c := range candidates {
		c := c
		wg.Add(1)
		go func() {
			defer wg.Done()

			pid, err := peer.Decode(c.peerID)
			if err != nil {
				log.Printf("[prefetch] Bitswap connect: bad peerID %q: %v", c.peerID, err)
				return
			}
			peerShort := pid.String()[:min(12, len(pid.String()))]
			if p.host.Host.Network().Connectedness(pid) == network.Connected {
				anyConnected.Store(true)
				return
			}

			var addrStrs []string
			if err := json.Unmarshal([]byte(c.multiaddrs), &addrStrs); err != nil || len(addrStrs) == 0 {
				log.Printf("[prefetch] Bitswap connect: peer %s has no usable multiaddrs (%q)", peerShort, c.multiaddrs)
				return
			}
			var addrs []ma.Multiaddr
			for _, s := range addrStrs {
				if m, err := ma.NewMultiaddr(s); err == nil {
					addrs = append(addrs, m)
				} else {
					log.Printf("[prefetch] Bitswap connect: unparseable multiaddr %q for peer %s: %v", s, peerShort, err)
				}
			}
			if len(addrs) == 0 {
				return
			}

			connectCtx, cancel := context.WithTimeout(ctx, bitswapConnectTimeout)
			defer cancel()
			if err := p.host.ConnectPeer(connectCtx, peer.AddrInfo{ID: pid, Addrs: addrs}); err == nil {
				anyConnected.Store(true)
			} else {
				log.Printf("[prefetch] Bitswap connect: failed to dial peer %s at %v: %v", peerShort, addrStrs, err)
			}
		}()
	}
	wg.Wait()
	return anyConnected.Load()
}

// fetchViaBitswap reconstructs a file via the DAG service backed by this
// node's Bitswap exchange — blocks missing locally are pulled from any
// connected peer that has them, potentially several different peers for
// different chunks of the same file. Verifies the result against the
// expected sha256 (defense in depth on top of Bitswap's own per-block
// content-addressed verification, and a check that the CID/sha256 pair from
// the imeta tag actually describe the same content).
func (p *Prefetcher) fetchViaBitswap(ctx context.Context, root cid.Cid, expectedSha256 string) error {
	r, err := p.host.BS.OpenFile(ctx, root, p.host.Bitswap)
	if err != nil {
		return err
	}
	defer r.Close()

	hasher := sha256.New()
	n, err := io.Copy(hasher, io.LimitReader(r, maxPrefetchSize+1))
	if err != nil {
		return err
	}
	if n > maxPrefetchSize {
		return fmt.Errorf("file exceeds max prefetch size of %d bytes", maxPrefetchSize)
	}

	actual := hex.EncodeToString(hasher.Sum(nil))
	if actual != expectedSha256 {
		return fmt.Errorf("sha256 mismatch: expected %s, got %s", expectedSha256, actual)
	}

	if err := p.host.BS.SetFileMetadata(ctx, root, expectedSha256, n); err != nil {
		return err
	}

	if me, err := p.db.Q.GetUser(ctx); err == nil {
		p.db.Q.UpsertP2PRoute(ctx, dbgen.UpsertP2PRouteParams{
			Sha256Hash: expectedSha256,
			PeerPub:    me.NostrPub,
			Source:     "download",
			Confidence: 1.0,
			ExpiresAt:  time.Now().Add(24 * time.Hour).Unix(),
		})
	}
	return nil
}

// downloadFromBlossom downloads items from their original Blossom URLs.
func (p *Prefetcher) downloadFromBlossom(ctx context.Context, items []*pendingItem) int {
	sem := make(chan struct{}, maxConcurrentPeers)
	var (
		wg         sync.WaitGroup
		mu         sync.Mutex
		downloaded int
	)

	client := &http.Client{Timeout: 30 * time.Second}

	for _, item := range items {
		item := item
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			data, err := p.downloadURL(ctx, client, item.URL)
			if err != nil {
				return
			}
			if err := CacheAndAnnounce(ctx, p.db, p.dataDir, item.Sha256, data); err != nil {
				return
			}

			mu.Lock()
			downloaded++
			mu.Unlock()
			log.Printf("[prefetch] Cached %s from Blossom (%d bytes)",
				item.Sha256[:min(8, len(item.Sha256))], len(data))
		}()
	}
	wg.Wait()
	return downloaded
}

func (p *Prefetcher) downloadURL(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	return io.ReadAll(io.LimitReader(resp.Body, maxPrefetchSize))
}
