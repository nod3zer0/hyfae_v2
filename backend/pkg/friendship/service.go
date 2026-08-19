package friendship

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"

	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

type EmitFunc func(typ, mod, op string, payload []byte)

type Service struct {
	db       *store.DB
	emitToUI EmitFunc

	mu  sync.RWMutex
	mgr *relay.Manager
}

func NewService(db *store.DB, emitToUI EmitFunc) *Service {
	return &Service{db: db, emitToUI: emitToUI}
}

// SetManager wires the live relay Manager into the service once it's
// available (relay startup happens asynchronously after the service is
// registered with the router).
func (s *Service) SetManager(m *relay.Manager) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mgr = m
}

func (s *Service) manager() *relay.Manager {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mgr
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "request.send":
		return s.requestSend(payload)
	case "request.accept":
		return s.requestAccept(payload)
	case "request.reject":
		return s.requestReject(payload)
	case "request.list":
		return s.requestList(payload)
	case "friends.list":
		return s.friendsList(payload)
	}
	return nil, fmt.Errorf("unknown friendship operation: %s", operation)
}

func (s *Service) requestSend(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		TargetPub  string `json:"targetPub"`
		Message    string `json:"message"`
		ActivePriv string `json:"activePriv"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("friendship: invalid request.send payload: %w", err)
	}

	_, privHex, err := nip19.Decode(req.ActivePriv)
	if err != nil {
		return nil, fmt.Errorf("friendship: invalid private key: %w", err)
	}

	signer, err := identity.NewSigner(privHex.(string))
	if err != nil {
		return nil, fmt.Errorf("friendship: %w", err)
	}

	ctx := context.Background()
	if err := SendFriendRequest(ctx, s.db, s.manager(), signer, req.TargetPub, req.Message); err != nil {
		return nil, err
	}

	return json.Marshal(map[string]string{"status": "sent"})
}

func (s *Service) requestAccept(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		CounterpartPub string `json:"counterpartPub"`
		ActivePriv     string `json:"activePriv"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("friendship: invalid request.accept payload: %w", err)
	}

	_, privHex, err := nip19.Decode(req.ActivePriv)
	if err != nil {
		return nil, fmt.Errorf("friendship: invalid private key: %w", err)
	}

	signer, err := identity.NewSigner(privHex.(string))
	if err != nil {
		return nil, fmt.Errorf("friendship: %w", err)
	}

	ctx := context.Background()
	if err := SendFriendAccept(ctx, s.db, s.manager(), signer, req.CounterpartPub); err != nil {
		return nil, err
	}

	return json.Marshal(map[string]string{"status": "accepted"})
}

func (s *Service) requestReject(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		CounterpartPub string `json:"counterpartPub"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("friendship: invalid request.reject payload: %w", err)
	}

	ctx := context.Background()
	if err := s.db.Q.DeleteFriendRequest(ctx, req.CounterpartPub); err != nil {
		return nil, fmt.Errorf("friendship: db delete request: %w", err)
	}

	log.Printf("[friendship] Rejected/deleted friend request from %s", req.CounterpartPub[:8])
	return json.Marshal(map[string]string{"status": "rejected"})
}

func (s *Service) requestList(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	requests, err := s.db.Q.GetAllFriendRequests(ctx)
	if err != nil {
		return json.Marshal(map[string]interface{}{"requests": []interface{}{}})
	}

	items := make([]map[string]interface{}, len(requests))
	for i, r := range requests {
		items[i] = map[string]interface{}{
			"counterpartPub": r.CounterpartPub,
			"direction":      r.Direction,
			"status":         r.Status,
			"createdAt":      r.CreatedAt,
		}
	}

	return json.Marshal(map[string]interface{}{"requests": items})
}

func (s *Service) friendsList(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	friends, err := s.db.Q.GetAcceptedFriends(ctx)
	if err != nil {
		return json.Marshal(map[string]interface{}{"friends": []interface{}{}})
	}

	return json.Marshal(map[string]interface{}{"friends": friends})
}

