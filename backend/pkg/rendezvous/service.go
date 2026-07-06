package rendezvous

import (
	"context"
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

type Service struct {
	db        *store.DB
	manager   *relay.Manager
	evaluator *Evaluator
}

func NewService(db *store.DB, mgr *relay.Manager) *Service {
	return &Service{db: db, manager: mgr}
}

func (s *Service) StartEvaluator(ctx context.Context, emitToUI func(typ, mod, op string, payload []byte)) {
	s.evaluator = NewEvaluator(s.db, s.manager, DefaultSelectionConfig(), emitToUI)
	s.evaluator.Start(ctx)
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "relay_list.publish":
		return s.relayListPublish(payload)
	case "relay_list.get":
		return s.relayListGet(payload)
	case "coverage.get":
		return s.coverageGet(payload)
	case "selection.get":
		return s.selectionGet(payload)
	case "selection.force":
		return s.selectionForce(payload)
	}
	return nil, fmt.Errorf("unknown rendezvous operation: %s", operation)
}

func (s *Service) relayListPublish(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		ActivePriv string `json:"activePriv"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()
	if err := PublishRelayList(ctx, s.db, s.manager, req.ActivePriv); err != nil {
		return nil, err
	}

	return json.Marshal(map[string]interface{}{"success": true})
}

func (s *Service) relayListGet(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Pubkey string `json:"pubkey"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()
	relays, err := s.db.Q.GetUserRelays(ctx, req.Pubkey)
	if err != nil {
		return nil, err
	}

	var items []map[string]interface{}
	for _, r := range relays {
		items = append(items, map[string]interface{}{
			"relayUrl": r.RelayUrl,
			"role":     r.Role,
		})
	}
	if items == nil {
		items = []map[string]interface{}{}
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

func (s *Service) coverageGet(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	user, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, err
	}

	coverage, err := ComputeFollowCoverage(ctx, s.db, user.NostrPub)
	if err != nil {
		return nil, err
	}

	perRelay := make([]map[string]interface{}, 0)
	for _, rc := range coverage.PerRelay {
		perRelay = append(perRelay, map[string]interface{}{
			"relayUrl":      rc.RelayURL,
			"coveredCount":  len(rc.CoveredFollows),
			"uniqueCount":   len(rc.UniqueCovered),
		})
	}

	return json.Marshal(map[string]interface{}{
		"totalFollows":     coverage.TotalFollows,
		"reachableFollows": coverage.ReachableFollows,
		"coverageRatio":    coverage.CoverageRatio,
		"perRelay":         perRelay,
	})
}

func (s *Service) selectionGet(payload json.RawMessage) (json.RawMessage, error) {
	if s.evaluator == nil {
		return json.Marshal(map[string]interface{}{"status": "evaluator_not_started"})
	}

	sel := s.evaluator.GetCurrentSelection()
	if sel == nil {
		return json.Marshal(map[string]interface{}{"status": "no_selection_yet"})
	}

	return json.Marshal(map[string]interface{}{
		"inboxRelay":  sel.InboxRelay,
		"outboxRelay": sel.OutboxRelay,
		"topicRelays": sel.TopicRelays,
	})
}

func (s *Service) selectionForce(payload json.RawMessage) (json.RawMessage, error) {
	if s.evaluator == nil {
		return json.Marshal(map[string]interface{}{"status": "evaluator_not_started"})
	}

	s.evaluator.ForceEvaluate()
	return json.Marshal(map[string]interface{}{"success": true})
}
