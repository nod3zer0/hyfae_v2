package stories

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
	case "stories.list":
		return s.list(payload)
	case "story.react":
		return s.react(payload)
	case "story.reply":
		return s.reply(payload)
	}
	return nil, fmt.Errorf("unknown stories operation: %s", operation)
}

func (s *Service) list(payload json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{
		"items": []interface{}{},
	})
}

func (s *Service) react(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}

func (s *Service) reply(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}
