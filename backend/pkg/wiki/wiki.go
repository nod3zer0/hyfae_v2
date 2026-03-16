package wiki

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
	case "articles.trending":
		return s.articlesTrending(payload)
	case "articles.search":
		return s.articlesSearch(payload)
	case "article.edit":
		return s.articleEdit(payload)
	case "get_wiki_versions":
		return s.getWikiVersions(payload)
	case "accept_wiki_version":
		return s.acceptWikiVersion(payload)
	case "create_wiki_from_post":
		return s.createWikiFromPost(payload)
	case "attach_wiki_context":
		return s.attachWikiContext(payload)
	}
	return nil, fmt.Errorf("unknown wiki operation: %s", operation)
}

func (s *Service) articlesTrending(payload json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{
		"items": []interface{}{},
	})
}

func (s *Service) articlesSearch(payload json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{
		"items": []interface{}{},
	})
}

func (s *Service) getWikiVersions(payload json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]interface{}{
		"items": []interface{}{},
	})
}

func (s *Service) articleEdit(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}

func (s *Service) acceptWikiVersion(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}

func (s *Service) createWikiFromPost(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}

func (s *Service) attachWikiContext(payload json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}
