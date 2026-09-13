//go:build nop2p

package swarm

import (
	"context"
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

type Service struct {
	db *store.DB
}

func NewService(db *store.DB, dataDir string) *Service {
	return &Service{db: db}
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
	seeders, err := FindSeeders(ctx, s.db, req.SHA256)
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

	count, _ := s.db.Q.CountRoutes(ctx)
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
			"bytesServed":  r.BytesServed,
			"blocksServed": r.BlocksServed,
			"attesters":    r.Attesters,
		})
	}
	return json.Marshal(result)
}
