package core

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
	case "get_topic_tree":
		return s.getTopicTree(payload)
	}
	return nil, fmt.Errorf("unknown core operation: %s", operation)
}

func (s *Service) getTopicTree(payload json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{
		"topics": []string{"nostr", "hyfae", "v2"},
	})
}
