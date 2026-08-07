//go:build !nop2p

package swarm

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"sync"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/yggdrasil"
)

type Service struct {
	db         *store.DB
	dataDir    string
	mu         sync.RWMutex
	host       *SwarmHost
	gateway    *Gateway
	prefetcher *Prefetcher
	running    bool
	cancel     context.CancelFunc
	mgr        *relay.Manager
}

// SetManager wires the live relay Manager into the service once it's
// available (relay startup happens asynchronously after the service is
// registered with the router).
func (s *Service) SetManager(m *relay.Manager) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mgr = m
}

func NewService(db *store.DB, dataDir string) *Service {
	return &Service{db: db, dataDir: dataDir}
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
		result["gatewayAddr"] = s.gateway.Addr()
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

	var yggNode *yggdrasil.Node
	yggAddr := ""
	if seedHex, err := s.db.Q.GetConfig(ctx, "ygg.ed25519_seed"); err == nil && seedHex != "" {
		seedBytes, err := hex.DecodeString(seedHex)
		if err == nil && len(seedBytes) == 32 {
			node, err := yggdrasil.NewNode(seedBytes, req.Port, nil)
			if err != nil {
				log.Printf("[swarm] Yggdrasil failed to start: %v (continuing without)", err)
			} else {
				yggNode = node
				yggAddr = node.Address.String()
				log.Printf("[swarm] Yggdrasil started: addr=%s", yggAddr)
			}
		}
	}

	host, err := NewSwarmHost(ctx, s.db, s.dataDir, req.Port, yggNode)
	if err != nil {
		if yggNode != nil {
			yggNode.Close()
		}
		cancel()
		return nil, fmt.Errorf("failed to start swarm: %w", err)
	}

	s.host = host
	s.running = true
	s.cancel = cancel

	peerID := host.PeerID.String()
	multiaddr := ""
	if addrs := host.Host.Addrs(); len(addrs) > 0 {
		multiaddr = addrs[0].String() + "/p2p/" + peerID
	}

	gatewayPort := req.Port + 1
	gw := NewGateway(s.db, host.BS, gatewayPort)
	if err := gw.Start(ctx); err != nil {
		log.Printf("[swarm] Gateway failed to start: %v (continuing without HTTP gateway)", err)
	} else {
		s.gateway = gw
	}

	s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{Key: "swarm.peer_id", Value: peerID})
	s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{Key: "swarm.multiaddr", Value: multiaddr})
	s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{Key: "swarm.data_dir", Value: s.dataDir})

	gatewayAddr := ""
	if s.gateway != nil {
		gatewayAddr = s.gateway.Addr()
		s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{Key: "swarm.gateway_url", Value: gatewayAddr})
	}

	go StartAnnouncer(ctx, s.db, s.mgr, peerID, multiaddr, gatewayAddr, yggAddr)

	s.prefetcher = NewPrefetcher(s.db, s.dataDir)
	s.prefetcher.Start()

	log.Printf("[swarm] Service started on port %d (gateway on %d)", req.Port, gatewayPort)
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
	s.db.Q.SetConfig(stopCtx, dbgen.SetConfigParams{Key: "swarm.gateway_url", Value: ""})
	s.db.Q.SetConfig(stopCtx, dbgen.SetConfigParams{Key: "swarm.peer_id", Value: ""})
	s.db.Q.SetConfig(stopCtx, dbgen.SetConfigParams{Key: "swarm.multiaddr", Value: ""})

	if s.host.YggNode != nil {
		s.host.YggNode.Close()
	}
	if err := s.host.Close(); err != nil {
		log.Printf("[swarm] Error closing host: %v", err)
	}
	s.host = nil
	s.running = false

	log.Printf("[swarm] Service stopped")
	return json.Marshal(map[string]any{"status": "stopped"})
}

func (s *Service) peersList() (json.RawMessage, error) {
	ctx := context.Background()
	peers, err := s.db.Q.ListP2PPeers(ctx, 100)
	if err != nil {
		return json.Marshal([]any{})
	}

	result := make([]map[string]any, 0, len(peers))
	for _, p := range peers {
		result = append(result, map[string]any{
			"peerId":      p.PeerID,
			"nostrPub":    p.NostrPub,
			"multiaddr":   p.Multiaddr,
			"httpGateway": p.HttpGateway,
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
	if val, err := s.db.Q.GetConfig(ctx, "swarm.port"); err == nil && val != "" {
		port = val
	}
	role := "desktop"
	if val, err := s.db.Q.GetConfig(ctx, "swarm.role"); err == nil && val != "" {
		role = val
	}
	enabled := "true"
	if val, err := s.db.Q.GetConfig(ctx, "swarm.enabled"); err == nil && val != "" {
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
		key := "swarm." + k
		s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{Key: key, Value: v})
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
	seeders, err := FindSeeders(ctx, s.db, req.SHA256)
	if err != nil {
		return json.Marshal([]any{})
	}
	return json.Marshal(seeders)
}

func (s *Service) statsLocal() (json.RawMessage, error) {
	ctx := context.Background()
	summary, err := s.db.Q.GetP2PLedgerSummary(ctx)
	if err != nil {
		return json.Marshal(map[string]any{
			"bytesSent": 0, "bytesReceived": 0,
			"blocksSent": 0, "blocksReceived": 0,
			"peerCount": 0,
		})
	}

	blockCount := int64(0)
	if blocks, err := s.db.Q.ListP2PBlocks(ctx, 10000); err == nil {
		blockCount = int64(len(blocks))
	}

	return json.Marshal(map[string]any{
		"bytesSent":      toInt64(summary.TotalBytesSent),
		"bytesReceived":  toInt64(summary.TotalBytesReceived),
		"blocksSent":     toInt64(summary.TotalBlocksSent),
		"blocksReceived": toInt64(summary.TotalBlocksReceived),
		"peerCount":      summary.PeerCount,
		"localBlocks":    blockCount,
	})
}

func (s *Service) statsCommunity() (json.RawMessage, error) {
	ctx := context.Background()
	reps, err := s.db.Q.ListP2PReputation(ctx, 50)
	if err != nil {
		return json.Marshal([]any{})
	}

	result := make([]map[string]any, 0, len(reps))
	for _, r := range reps {
		result = append(result, map[string]any{
			"nostrPub":     r.NostrPub,
			"bytesServed":  toInt64(r.BytesServed),
			"blocksServed": toInt64(r.BlocksServed),
			"attesters":    r.Attesters,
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
		routes, err := s.db.Q.GetRoutesForBlock(ctx, req.SHA256)
		if err != nil {
			return json.Marshal([]any{})
		}
		result := make([]map[string]any, 0, len(routes))
		for _, r := range routes {
			result = append(result, map[string]any{
				"sha256":      r.Sha256Hash,
				"peerPub":     r.PeerPub,
				"source":      r.Source,
				"confidence":  r.Confidence,
				"httpGateway": r.AddrHttpGateway,
				"yggAddr":     r.AddrYggAddr,
			})
		}
		return json.Marshal(result)
	}

	count, err := s.db.Q.CountRoutes(ctx)
	if err != nil {
		count = 0
	}
	return json.Marshal(map[string]any{"totalRoutes": count})
}

func (s *Service) routesStats() (json.RawMessage, error) {
	ctx := context.Background()
	count, _ := s.db.Q.CountRoutes(ctx)
	addrs, _ := s.db.Q.GetFriendAddrs(ctx)
	return json.Marshal(map[string]any{
		"totalRoutes":     count,
		"friendsWithAddr": len(addrs),
	})
}

func (s *Service) peersAddrs() (json.RawMessage, error) {
	ctx := context.Background()
	addrs, err := s.db.Q.GetFriendAddrs(ctx)
	if err != nil {
		return json.Marshal([]any{})
	}

	result := make([]map[string]any, 0, len(addrs))
	for _, a := range addrs {
		result = append(result, map[string]any{
			"nostrPub":    a.NostrPub,
			"peerId":      a.PeerID,
			"multiaddrs":  a.Multiaddrs,
			"httpGateway": a.HttpGateway,
			"yggAddr":     a.YggAddr,
			"updatedAt":   a.UpdatedAt,
		})
	}
	return json.Marshal(result)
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
