package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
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
	case "tag.create":
		return s.tagCreate(payload)
	case "tag.search":
		return s.tagSearch(payload)
	case "config.set":
		return s.configSet(payload)
	case "config.get_prefix":
		return s.configGetPrefix(payload)
	}
	return nil, fmt.Errorf("unknown core operation: %s", operation)
}

func (s *Service) getTopicTree(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	tags, err := s.db.Q.GetAllTags(ctx)
	if err != nil {
		log.Printf("[core] getTopicTree: db error: %v", err)
		return json.Marshal(map[string]interface{}{"topics": []string{}})
	}
	topics := make([]string, len(tags))
	for i, t := range tags {
		topics[i] = t.Name
	}
	return json.Marshal(map[string]interface{}{"topics": topics})
}

func (s *Service) tagCreate(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.Name == "" {
		return nil, fmt.Errorf("name is required")
	}

	name := strings.ToLower(strings.TrimSpace(req.Name))
	var parent sql.NullString
	if idx := strings.LastIndex(name, "/"); idx > 0 {
		parent = sql.NullString{String: name[:idx], Valid: true}
	}

	ctx := context.Background()
	if err := s.db.Q.InsertTag(ctx, dbgen.InsertTagParams{
		Name:   name,
		Parent: parent,
	}); err != nil {
		return nil, fmt.Errorf("insert tag: %w", err)
	}

	log.Printf("[core] tagCreate: created tag %q", name)
	return json.Marshal(map[string]interface{}{"success": true, "name": name})
}

func (s *Service) tagSearch(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Query string `json:"query"`
		Limit int64  `json:"limit"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.Limit <= 0 {
		req.Limit = 20
	}

	ctx := context.Background()
	tags, err := s.db.Q.SearchTags(ctx, dbgen.SearchTagsParams{
		Column1: sql.NullString{String: strings.ToLower(req.Query), Valid: true},
		Limit:   req.Limit,
	})
	if err != nil {
		return nil, fmt.Errorf("search tags: %w", err)
	}

	results := make([]string, len(tags))
	for i, t := range tags {
		results[i] = t.Name
	}
	return json.Marshal(map[string]interface{}{"tags": results})
}

func (s *Service) configSet(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.Key == "" {
		return nil, fmt.Errorf("key is required")
	}

	ctx := context.Background()
	if err := s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{
		Key:   req.Key,
		Value: req.Value,
	}); err != nil {
		return nil, fmt.Errorf("set config: %w", err)
	}
	return json.Marshal(map[string]interface{}{"success": true})
}

func (s *Service) configGetPrefix(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Prefix string `json:"prefix"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()
	configs, err := s.db.Q.GetConfigsByPrefix(ctx, sql.NullString{String: req.Prefix, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("get configs: %w", err)
	}

	items := make([]map[string]string, len(configs))
	for i, c := range configs {
		items[i] = map[string]string{"key": c.Key, "value": c.Value}
	}
	return json.Marshal(map[string]interface{}{"items": items})
}
