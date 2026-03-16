package network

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
	case "graph.get":
		return s.graphGet(payload)
	}
	return nil, fmt.Errorf("unknown network operation: %s", operation)
}

func (s *Service) graphGet(payload json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{
		"nodes": []map[string]interface{}{
			{"id": "0", "kind": "self", "label": "You", "sub": "local node", "trusted": true},
		},
		"edges": []interface{}{},
	})
}
