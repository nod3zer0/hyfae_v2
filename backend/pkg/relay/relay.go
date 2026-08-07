package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sync"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

type Service struct {
	db *store.DB

	mu  sync.RWMutex
	mgr *Manager
}

func NewService(db *store.DB) *Service {
	return &Service{db: db}
}

// SetManager wires the live relay Manager into the service once it's
// available (relay startup happens asynchronously after the service is
// registered with the router).
func (s *Service) SetManager(m *Manager) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mgr = m
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "bootstrap":
		return s.bootstrap(payload)
	case "list":
		return s.list(payload)
	case "add":
		return s.add(payload)
	case "remove":
		return s.remove(payload)
	case "set_type":
		return s.setType(payload)
	case "status":
		return s.status(payload)
	}
	return nil, fmt.Errorf("unknown relay operation: %s", operation)
}

func (s *Service) list(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	relays, err := s.db.Q.GetRelaysWithType(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list relays: %w", err)
	}

	var items []map[string]interface{}
	for _, r := range relays {
		items = append(items, map[string]interface{}{
			"url":       r.Url,
			"isCustom":  r.IsCustom == 1,
			"relayType": r.RelayType,
		})
	}
	if items == nil {
		items = []map[string]interface{}{}
	}

	return json.Marshal(map[string]interface{}{
		"items": items,
	})
}

func (s *Service) add(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Url      string `json:"url"`
		IsCustom bool   `json:"isCustom"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	// Validate URL format
	parsedUrl, err := url.Parse(req.Url)
	if err != nil || (parsedUrl.Scheme != "ws" && parsedUrl.Scheme != "wss") {
		return nil, fmt.Errorf("invalid relay URL: must be ws:// or wss://")
	}

	ctx := context.Background()
	isC := int64(0)
	if req.IsCustom {
		isC = 1
	}

	err = s.db.Q.InsertRelay(ctx, dbgen.InsertRelayParams{
		Url:      req.Url,
		IsCustom: isC,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to add relay: %w", err)
	}

	return json.Marshal(map[string]interface{}{"success": true})
}

func (s *Service) remove(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Url string `json:"url"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()
	err := s.db.Q.DeleteRelay(ctx, req.Url)
	if err != nil {
		return nil, fmt.Errorf("failed to remove relay: %w", err)
	}

	return json.Marshal(map[string]interface{}{"success": true})
}

func (s *Service) setType(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Url       string `json:"url"`
		RelayType string `json:"relayType"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	valid := map[string]bool{"inbox": true, "outbox": true, "general": true, "topic": true}
	if !valid[req.RelayType] {
		return nil, fmt.Errorf("invalid relay type: %s", req.RelayType)
	}

	ctx := context.Background()
	err := s.db.Q.UpdateRelayType(ctx, dbgen.UpdateRelayTypeParams{
		RelayType: req.RelayType,
		Url:       req.Url,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to update relay type: %w", err)
	}

	return json.Marshal(map[string]interface{}{"success": true})
}

func (s *Service) status(payload json.RawMessage) (json.RawMessage, error) {
	var items []map[string]interface{}

	s.mu.RLock()
	mgr := s.mgr
	s.mu.RUnlock()

	if mgr != nil {
		for _, mr := range mgr.GetConnectedRelays() {
			items = append(items, map[string]interface{}{
				"url":         mr.URL,
				"role":        string(mr.Role),
				"connectedAt": mr.ConnectedAt.Unix(),
			})
		}
	}

	if items == nil {
		items = []map[string]interface{}{}
	}

	return json.Marshal(map[string]interface{}{"relays": items})
}

func (s *Service) bootstrap(payload json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{"success": true})
}
