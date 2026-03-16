package market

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
	case "order.complete":
		return s.orderComplete(payload)
	}
	return nil, fmt.Errorf("unknown market operation: %s", operation)
}

func (s *Service) orderComplete(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}
