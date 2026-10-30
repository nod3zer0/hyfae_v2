//go:build !nop2p

package swarm

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"sync"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/yggdrasil"
)

type Service struct {
	store      repository.Store
	signer     identity.Signer
	dataDir    string
	mu         sync.RWMutex
	host       *SwarmHost
	gateway    *Gateway
	prefetcher *Prefetcher
	running    bool
	cancel     context.CancelFunc
	mgr        *relay.Manager
	// hostHooks run whenever the host comes up or goes away (lvp-finishing
	// ticket 05): the v3 module's OnHostChanged forwards into these, so
	// the composition root can wire dependents (the media module's
	// Bitswap source) the moment a real host exists. Guarded by hookMu —
	// deliberately NOT mu: fireHostHooks is called from inside
	// start/stop's write-locked spans, so hook bookkeeping must be
	// independent of the host-state lock (Go's RWMutex is not reentrant).
	hookMu    sync.RWMutex
	hostHooks []func(*SwarmHost)
}

// Host returns the live SwarmHost, or nil when the service is stopped.
func (s *Service) Host() *SwarmHost {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.host
}

// OnHostChanged registers fn to run on every host up/down transition
// (nil host = down). The hook list is copied before invocation so a
// hook can register another hook without racing the walk.
func (s *Service) OnHostChanged(fn func(*SwarmHost)) {
	s.hookMu.Lock()
	s.hostHooks = append(s.hostHooks, fn)
	s.hookMu.Unlock()
}

// fireHostHooks invokes every registered hook with the given host
// state. host is a parameter, not a read of s.host, exactly so this can
// be called from inside start/stop while s.mu is still held: it never
// touches s.mu, only hookMu (a hook itself may safely call back into
// Handle — by then start/stop have returned and released s.mu).
func (s *Service) fireHostHooks(host *SwarmHost) {
	s.hookMu.RLock()
	hooks := append([]func(*SwarmHost){}, s.hostHooks...)
	s.hookMu.RUnlock()
	for _, fn := range hooks {
		fn(host)
	}
}

// SetManager wires the live relay Manager into the service once it's
// available (relay startup happens asynchronously after the service is
// registered with the router).
func (s *Service) SetManager(m *relay.Manager) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mgr = m
}

func NewService(store repository.Store, signer identity.Signer, dataDir string) *Service {
	return &Service{store: store, signer: signer, dataDir: dataDir}
}

// saveConfig is the Settings-backed SetConfig: values that used to live in
// the legacy config table now live in the v3 settings kv store.
func (s *Service) saveConfig(ctx context.Context, key, value string) {
	s.store.Settings().Save(ctx, key, value)
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "status":
		return s.status()
	case "start":
		return s.start(payload)
	case "stop":
		return s.stop()
	case "peers.list":
		return s.peersList()
	case "peers.connect":
		return s.peersConnect(payload)
	case "seeders.find":
		return s.seedersFind(payload)
	case "stats.local":
		return s.statsLocal()
	case "stats.community":
		return s.statsCommunity()
	case "config.get":
		return s.configGet()
	case "config.set":
		return s.configSet(payload)
	case "routes.list":
		return s.routesList(payload)
	case "routes.stats":
		return s.routesStats()
	case "peers.addrs":
		return s.peersAddrs()
	case "ygg.status":
		return s.yggStatus()
	case "media.cached":
		return s.mediaCached(payload)
	default:
		return nil, fmt.Errorf("unknown swarm operation: %s", operation)
	}
}

func (s *Service) status() (json.RawMessage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := map[string]any{
		"running": s.running,
		"p2p":     true,
	}
	if s.host != nil {
		result["peerId"] = s.host.PeerID.String()
		result["connectedPeers"] = len(s.host.Host.Network().Peers())
		addrs := make([]string, 0)
		for _, addr := range s.host.Host.Addrs() {
			addrs = append(addrs, addr.String())
		}
		result["listenAddrs"] = addrs
		if s.host.YggNode != nil {
			result["yggAddr"] = s.host.YggNode.Address.String()
		}
	}
	if s.gateway != nil {
		result["gatewayAddr"] = s.gateway.LocalAddr()
	}
	return json.Marshal(result)
}

func (s *Service) start(payload json.RawMessage) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return json.Marshal(map[string]any{"status": "already_running"})
	}

	var req struct {
		Port int `json:"port"`
	}
	if payload != nil {
		json.Unmarshal(payload, &req)
	}
	if req.Port == 0 {
		req.Port = 4001
	}

	ctx, cancel := context.WithCancel(context.Background())

	seedHex, err := s.store.Settings().Get(ctx, "ygg.ed25519_seed")
	if err != nil || seedHex == "" {
		seedBytes := make([]byte, 32)
		if _, err := cryptorand.Read(seedBytes); err != nil {
			cancel()
			return nil, fmt.Errorf("generate yggdrasil seed: %w", err)
		}
		seedHex = hex.EncodeToString(seedBytes)
		if err := s.store.Settings().Save(ctx, "ygg.ed25519_seed", seedHex); err != nil {
			cancel()
			return nil, fmt.Errorf("persist yggdrasil seed: %w", err)
		}
	}
	seedBytes, err := hex.DecodeString(seedHex)
	if err != nil || len(seedBytes) != 32 {
		cancel()
		return nil, fmt.Errorf("invalid yggdrasil seed in config")
	}

	yggNode, err := yggdrasil.NewNode(seedBytes, req.Port, nil)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to start yggdrasil: %w", err)
	}
	yggAddr := yggNode.Address.String()
	log.Printf("[swarm] Yggdrasil started: addr=%s", yggAddr)

	host, err := NewSwarmHost(ctx, s.store, s.signer, s.dataDir, req.Port, yggNode)
	if err != nil {
		yggNode.Close()
		cancel()
		return nil, fmt.Errorf("failed to start swarm: %w", err)
	}

	s.host = host
	s.running = true
	s.cancel = cancel

	peerID := host.PeerID.String()
	// Must be the Yggdrasil address specifically, not just "whichever
	// address happens to be first" — host.Host.Addrs() also includes
	// plain-TCP LAN/loopback addresses (from the always-present
	// /ip4/0.0.0.0/tcp/<port> listener in host.go), and their ordering
	// relative to the ygg one isn't guaranteed. A device with more network
	// interfaces (e.g. a desktop with WiFi+Ethernet+VPN) is more likely to
	// have a non-ygg address land first, silently announcing an address
	// nothing else can ever dial. yggNode.DialMultiaddr() already builds
	// the correct /ygg/<addr>/tcp/<port> form directly from the node's own
	// fields, bypassing Addrs() entirely.
	multiaddr := yggNode.DialMultiaddr() + "/p2p/" + peerID

	gatewayPort := req.Port + 1
	gw := NewGateway(s.store.P2P(), host.BS, gatewayPort)
	if err := gw.Start(ctx); err != nil {
		yggNode.Close()
		host.Close()
		s.host = nil
		s.running = false
		s.cancel = nil
		cancel()
		return nil, fmt.Errorf("failed to start gateway: %w", err)
	}
	s.gateway = gw

	s.saveConfig(ctx, "swarm.peer_id", peerID)
	s.saveConfig(ctx, "swarm.multiaddr", multiaddr)
	s.saveConfig(ctx, "swarm.data_dir", s.dataDir)

	s.saveConfig(ctx, "swarm.gateway_url", s.gateway.LocalAddr())

	// Cross-peer transfer is Bitswap-only now (see pkg/swarm/prefetch.go) —
	// there's no HTTP gateway address to announce to other peers anymore.
	go StartAnnouncer(ctx, s.store, s.signer, s.mgr, peerID, multiaddr, "", yggAddr)

	s.prefetcher = NewPrefetcher(s.store, s.signer, s.dataDir, host)
	s.prefetcher.Start()

	log.Printf("[swarm] Service started on port %d (gateway on %d)", req.Port, gatewayPort)

	// Host is live: notify dependents (media's Bitswap source).
	// fireHostHooks takes only hookMu, so firing inline here — still
	// inside start's write-locked span — cannot deadlock.
	s.fireHostHooks(host)

	return json.Marshal(map[string]any{
		"status": "started",
		"peerId": peerID,
	})
}

func (s *Service) stop() (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running || s.host == nil {
		return json.Marshal(map[string]any{"status": "not_running"})
	}

	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}

	if s.prefetcher != nil {
		s.prefetcher.Stop()
		s.prefetcher = nil
	}

	if s.gateway != nil {
		s.gateway.Stop()
		s.gateway = nil
	}
	stopCtx := context.Background()
	s.saveConfig(stopCtx, "swarm.gateway_url", "")
	s.saveConfig(stopCtx, "swarm.peer_id", "")
	s.saveConfig(stopCtx, "swarm.multiaddr", "")

	if s.host.YggNode != nil {
		s.host.YggNode.Close()
	}
	if err := s.host.Close(); err != nil {
		log.Printf("[swarm] Error closing host: %v", err)
	}
	s.host = nil
	s.running = false

	// Host is down: dependents clear their wiring. Safe inside the lock
	// — fireHostHooks never takes s.mu (see its own doc comment).
	s.fireHostHooks(nil)

	log.Printf("[swarm] Service stopped")
	return json.Marshal(map[string]any{"status": "stopped"})
}

func (s *Service) peersList() (json.RawMessage, error) {
	ctx := context.Background()
	peers, err := s.store.P2P().ListPeers(ctx, 100)
	if err != nil {
		return json.Marshal([]any{})
	}

	result := make([]map[string]any, 0, len(peers))
	for _, p := range peers {
		result = append(result, map[string]any{
			"peerId":      p.PeerID,
			"nostrPub":    p.NostrPub,
			"multiaddr":   p.Multiaddr,
			"httpGateway": p.HTTPGateway,
			"role":        p.Role,
			"lastSeen":    p.LastSeen,
		})
	}
	return json.Marshal(result)
}

func (s *Service) peersConnect(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Multiaddr string `json:"multiaddr"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.Multiaddr == "" {
		return nil, fmt.Errorf("multiaddr is required (e.g. /ip4/127.0.0.1/tcp/4001/p2p/12D3KooW...)")
	}

	s.mu.RLock()
	host := s.host
	running := s.running
	s.mu.RUnlock()

	if !running || host == nil {
		return nil, fmt.Errorf("swarm must be running before connecting to peers")
	}

	maddr, err := ma.NewMultiaddr(req.Multiaddr)
	if err != nil {
		return nil, fmt.Errorf("invalid multiaddr: %w", err)
	}

	info, err := peer.AddrInfoFromP2pAddr(maddr)
	if err != nil {
		return nil, fmt.Errorf("parse peer info: %w", err)
	}

	ctx := context.Background()
	if err := host.ConnectPeer(ctx, *info); err != nil {
		return nil, fmt.Errorf("connect failed: %w", err)
	}

	log.Printf("[swarm] Connected to peer %s", info.ID)
	return json.Marshal(map[string]any{
		"status": "connected",
		"peerId": info.ID.String(),
	})
}

func (s *Service) configGet() (json.RawMessage, error) {
	ctx := context.Background()
	port := "4001"
	if val, err := s.store.Settings().Get(ctx, "swarm.port"); err == nil && val != "" {
		port = val
	}
	role := "desktop"
	if val, err := s.store.Settings().Get(ctx, "swarm.role"); err == nil && val != "" {
		role = val
	}
	enabled := "true"
	if val, err := s.store.Settings().Get(ctx, "swarm.enabled"); err == nil && val != "" {
		enabled = val
	}

	return json.Marshal(map[string]any{
		"port":    port,
		"role":    role,
		"enabled": enabled,
		"p2p":     true,
	})
}

func (s *Service) configSet(payload json.RawMessage) (json.RawMessage, error) {
	var req map[string]string
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()
	for k, v := range req {
		s.saveConfig(ctx, "swarm."+k, v)
	}

	return json.Marshal(map[string]any{"success": true})
}

func (s *Service) seedersFind(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.SHA256 == "" {
		return nil, fmt.Errorf("sha256 is required")
	}

	ctx := context.Background()
	seeders, err := FindSeeders(ctx, s.store, req.SHA256)
	if err != nil {
		return json.Marshal([]any{})
	}
	return json.Marshal(seeders)
}

func (s *Service) statsLocal() (json.RawMessage, error) {
	ctx := context.Background()
	summary, err := s.store.P2P().GetLedgerSummary(ctx)
	if err != nil {
		return json.Marshal(map[string]any{
			"bytesSent": 0, "bytesReceived": 0,
			"blocksSent": 0, "blocksReceived": 0,
			"peerCount": 0,
		})
	}

	blockCount, _ := s.store.P2P().CountBlocks(ctx)

	return json.Marshal(map[string]any{
		"bytesSent":      summary.TotalBytesSent,
		"bytesReceived":  summary.TotalBytesReceived,
		"blocksSent":     summary.TotalBlocksSent,
		"blocksReceived": summary.TotalBlocksReceived,
		"peerCount":      summary.PeerCount,
		"localBlocks":    blockCount,
	})
}

func (s *Service) statsCommunity() (json.RawMessage, error) {
	ctx := context.Background()
	reps, err := s.store.P2P().ListReputation(ctx, 50)
	if err != nil {
		return json.Marshal([]any{})
	}

	result := make([]map[string]any, 0, len(reps))
	for _, r := range reps {
		result = append(result, map[string]any{
			"nostrPub":     r.NostrPub,
			"bytesServed":  r.BytesServed,
			"blocksServed": r.BlocksServed,
			"attesters":    r.Attesters,
		})
	}
	return json.Marshal(result)
}

// mediaCached lists file-level media this node currently has stored —
// either pinned (this device's own upload) or cached after being fetched
// from a peer via Bitswap (see pkg/swarm/prefetch.go's tryBitswap) — so the
// P2P Swarm screen can show what's actually being cached/served, not just
// aggregate byte counters.
//
// The retired ListCachedMedia query JOINed p2p_block against post_media for
// the file-level filter and its mime/url/author columns. Post-cutover,
// post_media is gone: the file-level half comes from a Go join against the
// media catalog (a block whose SHA256 is a held media blob is a file, not
// a chunk leaf), and the mime/url/authorPub payload fields die with the
// table that carried them — the media plane stopped writing post_media
// long before the cutover, so they had been empty in practice.
func (s *Service) mediaCached(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Limit int64 `json:"limit"`
	}
	if payload != nil {
		json.Unmarshal(payload, &req)
	}
	if req.Limit <= 0 {
		req.Limit = 100
	}

	ctx := context.Background()
	rows, err := s.store.P2P().ListCachedBlocks(ctx, req.Limit)
	if err != nil {
		return json.Marshal([]any{})
	}

	result := make([]map[string]any, 0, len(rows))
	for _, b := range rows {
		if _, err := s.store.Media().GetBySHA256(ctx, b.SHA256); err != nil {
			continue
		}
		result = append(result, map[string]any{
			"cid":       b.CID,
			"sha256":    b.SHA256,
			"sizeBytes": b.Size,
			"pinned":    b.Pinned,
			"createdAt": b.CreatedAt,
		})
	}
	return json.Marshal(result)
}

func (s *Service) routesList(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		SHA256 string `json:"sha256"`
	}
	if payload != nil {
		json.Unmarshal(payload, &req)
	}

	ctx := context.Background()

	if req.SHA256 != "" {
		routes, err := s.store.P2P().GetRoutesForBlock(ctx, req.SHA256)
		if err != nil {
			return json.Marshal([]any{})
		}
		result := make([]map[string]any, 0, len(routes))
		for _, r := range routes {
			result = append(result, map[string]any{
				"sha256":      r.SHA256,
				"peerPub":     r.PeerPub,
				"source":      r.Source,
				"confidence":  r.Confidence,
				"httpGateway": r.AddrHTTPGateway,
				"yggAddr":     r.AddrYggAddr,
			})
		}
		return json.Marshal(result)
	}

	count, err := s.store.P2P().CountRoutes(ctx)
	if err != nil {
		count = 0
	}
	return json.Marshal(map[string]any{"totalRoutes": count})
}

func (s *Service) routesStats() (json.RawMessage, error) {
	ctx := context.Background()
	count, _ := s.store.P2P().CountRoutes(ctx)
	addrs, _ := FriendPeerAddrs(ctx, s.store)
	return json.Marshal(map[string]any{
		"totalRoutes":     count,
		"friendsWithAddr": len(addrs),
	})
}

func (s *Service) peersAddrs() (json.RawMessage, error) {
	ctx := context.Background()
	addrs, err := FriendPeerAddrs(ctx, s.store)
	if err != nil {
		return json.Marshal([]any{})
	}

	result := make([]map[string]any, 0, len(addrs))
	for _, a := range addrs {
		result = append(result, map[string]any{
			"nostrPub":    a.NostrPub,
			"peerId":      a.PeerID,
			"multiaddrs":  a.Multiaddrs,
			"httpGateway": a.HTTPGateway,
			"yggAddr":     a.YggAddr,
			"updatedAt":   a.UpdatedAt,
		})
	}
	return json.Marshal(result)
}

// FriendPeerAddrs returns the live (non-expired) announced addresses of
// accepted friends — the Go half of the retired GetFriendAddrs query, whose
// friend_request JOIN died with that table; the v3 friendship plane is the
// same trust edge.
func FriendPeerAddrs(ctx context.Context, store repository.Store) ([]repository.P2PPeerAddr, error) {
	friends, err := store.Friendship().ListByStatus(ctx, repository.FriendshipAccepted)
	if err != nil {
		return nil, err
	}
	if len(friends) == 0 {
		return nil, nil
	}
	friendSet := make(map[string]struct{}, len(friends))
	for _, f := range friends {
		friendSet[f.PeerPubkey] = struct{}{}
	}
	live, err := store.P2P().ListPeerAddrsLive(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.P2PPeerAddr, 0, len(live))
	for _, a := range live {
		if _, ok := friendSet[a.NostrPub]; ok {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *Service) yggStatus() (json.RawMessage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := map[string]any{"available": false}
	if s.host != nil && s.host.YggNode != nil {
		result["available"] = true
		result["address"] = s.host.YggNode.Address.String()
		result["multiaddr"] = s.host.YggNode.DialMultiaddr()
	}
	return json.Marshal(result)
}
