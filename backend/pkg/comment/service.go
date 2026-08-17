package comment

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

// Service exposes NIP-22 comments as a router.Module ("comment.add"/"comment.list"),
// registered under module name "comment" - independent of pkg/wiki, so any future
// feature that wants "discuss this event" gets it for free rather than hand-rolling a
// fourth annotation table.
type Service struct {
	db *store.DB

	mu  sync.RWMutex
	mgr *relay.Manager
}

func NewService(db *store.DB) *Service {
	return &Service{db: db}
}

// SetManager wires the live relay Manager into the service once it's available (relay
// startup happens asynchronously after the service is registered with the router).
func (s *Service) SetManager(m *relay.Manager) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mgr = m
}

func (s *Service) manager() *relay.Manager {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mgr
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "comment.add":
		return s.commentAdd(payload)
	case "comment.list":
		return s.commentList(payload)
	}
	return nil, fmt.Errorf("unknown comment operation: %s", operation)
}

// commentAdd publishes a kind-1111 comment on any root event. Payload: {rootEventId,
// rootKind, rootAuthorPub, parentEventId?, content}. parentEventId defaults to
// rootEventId (a top-level comment) when omitted.
func (s *Service) commentAdd(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		RootEventID   string `json:"rootEventId"`
		RootKind      int    `json:"rootKind"`
		RootAuthorPub string `json:"rootAuthorPub"`
		ParentEventID string `json:"parentEventId"`
		Content       string `json:"content"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("comment: invalid comment.add payload: %w", err)
	}
	if req.RootEventID == "" || req.RootAuthorPub == "" || req.Content == "" {
		return nil, fmt.Errorf("comment: rootEventId, rootAuthorPub and content are required")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("comment: no active user")
	}

	evt := BuildComment(Comment{
		RootEventID:   req.RootEventID,
		RootKind:      req.RootKind,
		RootAuthorPub: req.RootAuthorPub,
		ParentEventID: req.ParentEventID,
		Content:       req.Content,
	})
	evt.PubKey = me.NostrPub
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("comment: sign failed: %w", err)
	}

	// nil onUiEvent: this is our own just-published comment, mirrors pkg/wiki's
	// publishArticle - the caller already has the full result, no redundant push needed.
	storeComment(ctx, s.db, &evt, nil)
	relay.PublishToRelays(ctx, s.manager(), &evt)

	log.Printf("[comment] commentAdd: published root=%s event=%s", req.RootEventID, evt.ID)
	return json.Marshal(map[string]interface{}{"eventId": evt.ID})
}

// commentList returns every comment on a root event, oldest first. Payload:
// {rootEventId}.
func (s *Service) commentList(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		RootEventID string `json:"rootEventId"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("comment: invalid comment.list payload: %w", err)
	}
	if req.RootEventID == "" {
		return nil, fmt.Errorf("comment: rootEventId is required")
	}

	ctx := context.Background()
	rows, err := s.db.Q.ListCommentsByRoot(ctx, req.RootEventID)
	if err != nil {
		return nil, fmt.Errorf("comment: list comments: %w", err)
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		nickname := row.AuthorPub
		if node, err := s.db.Q.GetNodeByPub(ctx, row.AuthorPub); err == nil && node.Nickname != "" {
			nickname = node.Nickname
		}
		items = append(items, map[string]interface{}{
			"eventId":        row.EventID,
			"parentEventId":  row.ParentEventID,
			"authorPub":      row.AuthorPub,
			"authorNickname": nickname,
			"content":        row.Content,
			"createdAt":      time.Unix(row.CreatedAt, 0).UTC().Format(time.RFC3339),
		})
	}

	return json.Marshal(map[string]interface{}{"items": items})
}
