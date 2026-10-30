//go:build nop2p

package swarm

import (
	"context"
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// Service is the nop2p twin of the real Service: same constructor
// signature (a js/wasm caller must not need to know which build it is),
// but no host, no gateway, no goroutines — only the read-only store ops
// still answer from the shared repository, and everything that would
// need a P2P stack replies with the same unavailable shapes the v3
// module's own nop2p stub announces. Nothing in the nop2p build of
// cmd/hyfae_ffi reaches this type (the module twin imports nothing
// from pkg/swarm); it exists so a whole-tree nop2p build stays green
// and the twin contract stays in lockstep with the real Service.
type Service struct {
	store repository.Store
}

func NewService(store repository.Store, _ identity.Signer, _ string) *Service {
	return &Service{store: store}
}

// SetManager is a no-op on this platform: there is no P2P host, so no relay
// Manager is ever consulted. It exists only so callers that treat Service
// as a uniform type across build tags (e.g. the v3 module wrapper) don't
// need to special-case this build.
func (s *Service) SetManager(m *relay.Manager) {}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "status":
		return json.Marshal(map[string]any{
			"running": false,
			"p2p":     false,
			"message": "P2P not available on this platform",
		})
	case "config.get":
		return json.Marshal(map[string]any{
			"p2p":     false,
			"message": "P2P not available on this platform",
		})
	case "start", "stop", "peers.connect":
		return json.Marshal(map[string]any{
			"status":  "unavailable",
			"message": "P2P not available on this platform",
		})
	case "peers.list":
		return json.Marshal([]any{})
	case "seeders.find":
		return s.seedersFind(payload)
	case "stats.local":
		return json.Marshal(map[string]any{
			"bytesSent": 0, "bytesReceived": 0,
			"blocksSent": 0, "blocksReceived": 0,
			"peerCount": 0, "localBlocks": 0,
		})
	case "stats.community":
		return s.statsCommunity()
	case "config.set":
		return json.Marshal(map[string]any{"success": true})
	case "routes.list":
		return s.routesList(payload)
	case "routes.stats":
		return s.routesStats()
	case "peers.addrs":
		return s.peersAddrs()
	case "ygg.status":
		return json.Marshal(map[string]any{"available": false})
	default:
		return nil, fmt.Errorf("unknown swarm operation: %s", operation)
	}
}

func (s *Service) seedersFind(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()
	seeders, err := FindSeeders(ctx, s.store, req.SHA256)
	if err != nil {
		return json.Marshal([]any{})
	}
	return json.Marshal(seeders)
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
	addrs, _ := s.friendPeerAddrs(ctx)
	return json.Marshal(map[string]any{
		"totalRoutes":     count,
		"friendsWithAddr": len(addrs),
	})
}

func (s *Service) peersAddrs() (json.RawMessage, error) {
	ctx := context.Background()
	addrs, err := s.friendPeerAddrs(ctx)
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

// friendPeerAddrs is this twin's own copy of the Friendship ∩
// ListPeerAddrsLive join — FriendPeerAddrs itself lives in service.go,
// which the nop2p build tag excludes, and duplicating the two-list
// intersection here beats moving one helper just for a stub.
func (s *Service) friendPeerAddrs(ctx context.Context) ([]repository.P2PPeerAddr, error) {
	friends, err := s.store.Friendship().ListByStatus(ctx, repository.FriendshipAccepted)
	if err != nil || len(friends) == 0 {
		return nil, err
	}
	friendSet := make(map[string]struct{}, len(friends))
	for _, f := range friends {
		friendSet[f.PeerPubkey] = struct{}{}
	}
	live, err := s.store.P2P().ListPeerAddrsLive(ctx)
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
