//go:build !nop2p

package swarm

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

const (
	defaultPrefetchInterval = 30 * time.Second
	defaultCooldown         = 5 * time.Minute
	maxPrefetchBatch        = 50
	maxItemsPerPeer         = 5
	maxConcurrentPeers      = 3
	maxPrefetchSize         = 50 * 1024 * 1024
	authorScoreBonus        = 2
)

type Prefetcher struct {
	db       *store.DB
	dataDir  string
	interval time.Duration
	cooldown time.Duration

	inflight  sync.Map
	offlineMu sync.Mutex
	offline   map[string]time.Time
	cancel    context.CancelFunc
}

type pendingItem struct {
	Cid       string
	Sha256    string
	URL       string
	AuthorPub string
}

type peerInfo struct {
	gateway  string
	nostrPub string
	items    []*pendingItem
	isAuthor map[string]bool
	score    float64
}

func NewPrefetcher(db *store.DB, dataDir string) *Prefetcher {
	return &Prefetcher{
		db:       db,
		dataDir:  dataDir,
		interval: defaultPrefetchInterval,
		cooldown: defaultCooldown,
		offline:  make(map[string]time.Time),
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

// tick runs one prefetch cycle: gather → discover → score → assign → execute.
func (p *Prefetcher) tick(ctx context.Context) {
	// Stage 1: Gather pending items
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

	// Stage 2: Discover peers
	peers := p.discoverPeers(ctx, me.NostrPub, items)

	// Stage 3: Score peers
	for _, peer := range peers {
		peer.score = p.scorePeer(peer)
	}

	// Stage 4: Assign items to peers (greedy-then-spread)
	assignments, blossomFallback := p.assignItems(peers, items)

	assignedCount := 0
	for _, assigned := range assignments {
		assignedCount += len(assigned)
	}
	log.Printf("[prefetch] tick: %d pending, %d peers discovered, %d items assigned",
		len(items), len(peers), assignedCount)

	// Stage 5: Execute downloads
	downloaded := p.execute(ctx, assignments, blossomFallback)

	// Clean up inflight for items we attempted (whether successful or not)
	for _, item := range items {
		p.inflight.Delete(item.Sha256)
	}

	if downloaded > 0 {
		log.Printf("[prefetch] tick complete: %d downloaded", downloaded)
	}
}

// discoverPeers builds a map of gateway → peerInfo from authors and common followers.
func (p *Prefetcher) discoverPeers(ctx context.Context, myPub string, items []*pendingItem) map[string]*peerInfo {
	peers := make(map[string]*peerInfo)

	// Group items by author to avoid duplicate lookups
	byAuthor := make(map[string][]*pendingItem)
	for _, item := range items {
		byAuthor[item.AuthorPub] = append(byAuthor[item.AuthorPub], item)
	}

	for authorPub, authorItems := range byAuthor {
		// Author's own gateway
		if addr, err := p.db.Q.GetPeerAddrIfOnline(ctx, authorPub); err == nil {
			if gw := peerGatewayURL(addr); gw != "" && !p.isOffline(gw) {
				pi := p.getOrCreatePeer(peers, gw, addr.NostrPub)
				for _, item := range authorItems {
					pi.items = append(pi.items, item)
					pi.isAuthor[item.Sha256] = true
				}
			}
		}

		// Common followers
		followers, err := p.db.Q.GetCommonFollowsWithAddrs(ctx, dbgen.GetCommonFollowsWithAddrsParams{
			FromPub:   myPub,
			FromPub_2: authorPub,
		})
		if err != nil {
			continue
		}
		for _, f := range followers {
			gw := peerGatewayURL(f)
			if gw == "" || p.isOffline(gw) {
				continue
			}
			pi := p.getOrCreatePeer(peers, gw, f.NostrPub)
			for _, item := range authorItems {
				if !p.peerHasItem(pi, item) {
					pi.items = append(pi.items, item)
				}
			}
		}
	}

	return peers
}

func (p *Prefetcher) getOrCreatePeer(peers map[string]*peerInfo, gateway, nostrPub string) *peerInfo {
	pi, ok := peers[gateway]
	if !ok {
		pi = &peerInfo{
			gateway:  gateway,
			nostrPub: nostrPub,
			isAuthor: make(map[string]bool),
		}
		peers[gateway] = pi
	}
	return pi
}

func (p *Prefetcher) peerHasItem(pi *peerInfo, item *pendingItem) bool {
	for _, existing := range pi.items {
		if existing.Sha256 == item.Sha256 {
			return true
		}
	}
	return false
}

// scorePeer computes a peer's priority score. Extensible for future WoT/stability metrics.
func (p *Prefetcher) scorePeer(peer *peerInfo) float64 {
	score := float64(len(peer.items))
	for range peer.isAuthor {
		score += authorScoreBonus
	}
	return score
}

// assignItems distributes items across peers using greedy-then-spread.
// Returns per-peer assignments and leftover items for Blossom fallback.
func (p *Prefetcher) assignItems(peers map[string]*peerInfo, allItems []*pendingItem) (map[string][]*pendingItem, []*pendingItem) {
	// Sort peers by score descending
	sorted := make([]*peerInfo, 0, len(peers))
	for _, pi := range peers {
		sorted = append(sorted, pi)
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].score > sorted[j].score
	})

	assigned := make(map[string]bool)     // sha256 → already assigned
	result := make(map[string][]*pendingItem) // gateway → items

	// Greedy-then-spread: each peer gets up to maxItemsPerPeer, multiple passes
	for pass := 0; ; pass++ {
		assignedThisPass := 0
		for _, peer := range sorted {
			count := 0
			for _, item := range peer.items {
				if assigned[item.Sha256] {
					continue
				}
				if count >= maxItemsPerPeer {
					break
				}
				result[peer.gateway] = append(result[peer.gateway], item)
				assigned[item.Sha256] = true
				count++
				assignedThisPass++
			}
		}
		if assignedThisPass == 0 {
			break
		}
	}

	// Blossom fallback for unassigned items
	var fallback []*pendingItem
	for _, item := range allItems {
		if !assigned[item.Sha256] && item.URL != "" {
			fallback = append(fallback, item)
		}
	}

	return result, fallback
}

// execute downloads from peers concurrently, then falls back to Blossom for leftovers.
func (p *Prefetcher) execute(ctx context.Context, assignments map[string][]*pendingItem, blossomFallback []*pendingItem) int {
	var (
		mu         sync.Mutex
		downloaded int
		unresolved []*pendingItem
	)

	sem := make(chan struct{}, maxConcurrentPeers)
	var wg sync.WaitGroup

	for gateway, items := range assignments {
		gateway, items := gateway, items
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			fetched, failed := p.downloadFromPeer(ctx, gateway, items)
			mu.Lock()
			downloaded += fetched
			unresolved = append(unresolved, failed...)
			mu.Unlock()
		}()
	}
	wg.Wait()

	// Add unresolved items with Blossom URLs to fallback
	for _, item := range unresolved {
		if item.URL != "" {
			blossomFallback = append(blossomFallback, item)
		}
	}

	// Blossom fallback
	if len(blossomFallback) > 0 {
		fetched := p.downloadFromBlossom(ctx, blossomFallback)
		downloaded += fetched
	}

	return downloaded
}

// downloadFromPeer probes a gateway once, then downloads all assigned items sequentially.
func (p *Prefetcher) downloadFromPeer(ctx context.Context, gateway string, items []*pendingItem) (fetched int, failed []*pendingItem) {
	if len(items) == 0 {
		return 0, nil
	}

	// Probe once with the first item
	probeURL := gateway + "/blocks/" + items[0].Sha256
	if !probeGateway(ctx, probeURL) {
		p.markOffline(gateway)
		return 0, items
	}
	p.markOnline(gateway)

	client := &http.Client{Timeout: 30 * time.Second}

	for _, item := range items {
		url := gateway + "/blocks/" + item.Sha256
		data, err := p.downloadURL(ctx, client, url)
		if err != nil {
			failed = append(failed, item)
			continue
		}

		if err := CacheAndAnnounce(ctx, p.db, p.dataDir, item.Sha256, data); err != nil {
			log.Printf("[prefetch] Cache failed for %s: %v", item.Sha256[:min(8, len(item.Sha256))], err)
			failed = append(failed, item)
			continue
		}

		fetched++
		log.Printf("[prefetch] Cached %s from %s (%d bytes)",
			item.Sha256[:min(8, len(item.Sha256))], truncateURL(gateway), len(data))
	}
	return fetched, failed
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

func (p *Prefetcher) isOffline(gateway string) bool {
	p.offlineMu.Lock()
	defer p.offlineMu.Unlock()
	if t, ok := p.offline[gateway]; ok {
		if time.Since(t) < p.cooldown {
			return true
		}
		delete(p.offline, gateway)
	}
	return false
}

func (p *Prefetcher) markOffline(gateway string) {
	p.offlineMu.Lock()
	p.offline[gateway] = time.Now()
	p.offlineMu.Unlock()
}

func (p *Prefetcher) markOnline(gateway string) {
	p.offlineMu.Lock()
	delete(p.offline, gateway)
	p.offlineMu.Unlock()
}

func truncateURL(url string) string {
	if len(url) > 60 {
		return url[:57] + "..."
	}
	return url
}
