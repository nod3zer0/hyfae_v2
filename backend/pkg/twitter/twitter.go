package twitter

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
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

// feedGet returns the most recent posts stored locally, ordered newest first.
func (s *Service) feedGet(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Limit int64 `json:"limit"`
	}
	_ = json.Unmarshal(payload, &req)
	if req.Limit <= 0 {
		req.Limit = 40
	}

	ctx := context.Background()
	posts, err := s.db.Q.GetFeedPosts(ctx, req.Limit)
	if err != nil {
		log.Printf("[twitter] feedGet: db error: %v", err)
		posts = nil
	}

	items := make([]map[string]interface{}, 0, len(posts))
	for _, p := range posts {
		items = append(items, map[string]interface{}{
			"id":        p.EventID,
			"content":   p.Content,
			"timestamp": time.Unix(p.CreatedAt, 0).Format(time.RFC3339),
			"imageUrl":  nil,
			// Counts are not yet persisted; default to zero so frontend renders correctly.
			"replyCount":        0,
			"repostCount":       0,
			"likeCount":         0,
			"wotScore":          0.0,
			"boostedByNetwork":  false,
			"author": map[string]interface{}{
				"pubkey":   p.AuthorPub,
				"nickname": "",
				"wotScore": 0.0,
			},
		})
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

// postCreate publishes a new Kind 1 short text note (tweet).
func (s *Service) postCreate(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Content string   `json:"content"`
		Tags    []string `json:"tags"` // optional hashtags
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.Content == "" {
		return nil, fmt.Errorf("content is required")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("no active user")
	}

	tags := nostr.Tags{}
	for _, t := range req.Tags {
		tags = append(tags, nostr.Tag{"t", t})
	}

	evt := nostr.Event{
		PubKey:    me.NostrPub,
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Kind:      1,
		Tags:      tags,
		Content:   req.Content,
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}

	_ = s.db.Q.InsertNode(ctx, me.NostrPub)
	if err := s.db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   evt.ID,
		AuthorPub: me.NostrPub,
		Content:   evt.Content,
		Signature: evt.Sig,
		CreatedAt: int64(evt.CreatedAt),
	}); err != nil {
		return nil, fmt.Errorf("store post: %w", err)
	}

	publishToRelays(ctx, s.db, evt)
	log.Printf("[twitter] postCreate: published event=%s", evt.ID)
	return json.Marshal(map[string]interface{}{"success": true, "eventId": evt.ID})
}

// postReply publishes a Kind 1 reply referencing the parent event (NIP-10).
func (s *Service) postReply(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID  string `json:"postId"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.PostID == "" || req.Content == "" {
		return nil, fmt.Errorf("postId and content are required")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("no active user")
	}

	// NIP-10: root marker for the parent event, reply marker for this event
	evt := nostr.Event{
		PubKey:    me.NostrPub,
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Kind:      1,
		Tags: nostr.Tags{
			{"e", req.PostID, "", "root"},
			{"e", req.PostID, "", "reply"},
		},
		Content: req.Content,
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}

	if err := s.db.Q.InsertNode(ctx, me.NostrPub); err != nil {
		log.Printf("[twitter] Failed to insert node: %v", err)
	}
	if err := s.db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   evt.ID,
		AuthorPub: me.NostrPub,
		Content:   evt.Content,
		Signature: evt.Sig,
		CreatedAt: int64(evt.CreatedAt),
	}); err != nil {
		return nil, fmt.Errorf("store reply: %w", err)
	}

	publishToRelays(ctx, s.db, evt)
	log.Printf("[twitter] postReply: published reply=%s to parent=%s", evt.ID, req.PostID)
	return json.Marshal(map[string]interface{}{"success": true, "eventId": evt.ID})
}

// postRepost publishes a Kind 6 repost (NIP-18).
func (s *Service) postRepost(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID string `json:"postId"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.PostID == "" {
		return nil, fmt.Errorf("postId is required")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("no active user")
	}

	evt := nostr.Event{
		PubKey:    me.NostrPub,
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Kind:      6,
		Tags:      nostr.Tags{{"e", req.PostID}},
		Content:   "",
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}

	publishToRelays(ctx, s.db, evt)
	log.Printf("[twitter] postRepost: published repost=%s of=%s", evt.ID, req.PostID)
	return json.Marshal(map[string]interface{}{"success": true, "eventId": evt.ID})
}

// postLike publishes a Kind 7 reaction (NIP-25). Content "+" = like, "-" = dislike.
func (s *Service) postLike(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID  string `json:"postId"`
		Content string `json:"content"` // "+" | "-" | emoji; defaults to "+"
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.PostID == "" {
		return nil, fmt.Errorf("postId is required")
	}
	if req.Content == "" {
		req.Content = "+"
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("no active user")
	}

	evt := nostr.Event{
		PubKey:    me.NostrPub,
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Kind:      7,
		Tags:      nostr.Tags{{"e", req.PostID}},
		Content:   req.Content,
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}

	publishToRelays(ctx, s.db, evt)
	log.Printf("[twitter] postLike: published reaction=%s on=%s", evt.ID, req.PostID)
	return json.Marshal(map[string]interface{}{"success": true, "eventId": evt.ID})
}

// publishToRelays broadcasts a signed event to all configured relays. Fire-and-forget.
func publishToRelays(ctx context.Context, db *store.DB, evt nostr.Event) {
	if relay.GlobalPool == nil {
		return
	}
	relays, err := db.Q.GetRelays(ctx)
	if err != nil || len(relays) == 0 {
		return
	}
	urls := make([]string, 0, len(relays))
	for _, r := range relays {
		urls = append(urls, r.Url)
	}
	resultsCh := relay.GlobalPool.PublishMany(ctx, urls, evt)
	go func() {
		for result := range resultsCh {
			if result.Error != nil {
				log.Printf("[twitter] relay %s FAILED: %v", result.RelayURL, result.Error)
			}
		}
	}()
}
