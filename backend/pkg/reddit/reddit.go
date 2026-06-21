package reddit

import (
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

type Service struct {
	db         *store.DB
	trustSvc   *network.Service
}

func NewService(db *store.DB, trustSvc *network.Service) *Service {
	return &Service{db: db, trustSvc: trustSvc}
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "communities.list":
		return s.communitiesList(payload)
	case "feed.get":
		return s.feedGet(payload)
	case "post.vote":
		return s.postVote(payload)
	case "post.comment":
		return s.postComment(payload)
	case "post.create":
		return s.postCreate(payload)
	}
	return nil, fmt.Errorf("unknown reddit operation: %s", operation)
}

func (s *Service) communitiesList(payload json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{
		"items": []string{"hyfae_dev"},
	})
}

func (s *Service) feedGet(payload json.RawMessage) (json.RawMessage, error) {
	var pStruct struct {
		Community string `json:"community"`
	}
	json.Unmarshal(payload, &pStruct)
	return json.Marshal(map[string]interface{}{
		"community": pStruct.Community,
		"items":     []interface{}{},
	})
}

func (s *Service) postVote(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}

func (s *Service) postComment(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}

func (s *Service) postCreate(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}
