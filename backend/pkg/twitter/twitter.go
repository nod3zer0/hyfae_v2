package twitter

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
	case "feed.get":
		return s.feedGet(payload)
	case "post.create":
		return s.postCreate(payload)
	case "post.like":
		return s.postLike(payload)
	case "post.repost":
		return s.postRepost(payload)
	case "post.reply":
		return s.postReply(payload)
	}
	return nil, fmt.Errorf("unknown twitter operation: %s", operation)
}

func (s *Service) feedGet(payload json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{
		"items": []interface{}{},
	})
}

func (s *Service) postCreate(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}

func (s *Service) postLike(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}

func (s *Service) postRepost(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}

func (s *Service) postReply(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}
