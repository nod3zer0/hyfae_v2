package bazaar

import (
	"encoding/json"
	"fmt"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

type Service struct {
	db *store.DB
}

func NewService(db *store.DB) *Service {
	return &Service{db: db}
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "items.list":
		return s.listItems(payload)
	case "items.create":
		return s.createItem(payload)
	}
	return nil, fmt.Errorf("unknown bazaar operation: %s", operation)
}

func (s *Service) listItems(payload json.RawMessage) (json.RawMessage, error) {
	// Dummy implementation for listing items nearby in the bazaar network
	return json.Marshal(map[string]interface{}{
		"items": []map[string]interface{}{
			{
				"id":          "1",
				"title":       "Power Drill",
				"description": "Cordless 20V drill, borrowing allowed for 3 days.",
				"owner":       "npub1...gardener",
				"type":        "available",
				"trust":       0.92,
			},
			{
				"id":          "2",
				"title":       "Garden Hose (50ft)",
				"description": "Looking for a garden hose to use this weekend.",
				"owner":       "npub1...neighbor",
				"type":        "needed",
				"trust":       0.85,
			},
		},
	})
}

func (s *Service) createItem(payload json.RawMessage) (json.RawMessage, error) {
	// Dummy implementation for creating a new bazaar listing
	return json.Marshal(map[string]interface{}{
		"id":     "3",
		"status": "created",
	})
}
