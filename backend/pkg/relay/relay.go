package relay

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
	case "bootstrap":
		return s.bootstrap(payload)
	}
	return nil, fmt.Errorf("unknown relay operation: %s", operation)
}

func (s *Service) bootstrap(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}
