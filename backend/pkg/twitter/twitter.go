package twitter

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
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
	case "post.get":
		return s.postGet(payload)
	case "post.get_replies":
		return s.postGetReplies(payload)
	}
	return nil, fmt.Errorf("unknown twitter operation: %s", operation)
}

// extractTagsFromContent extracts hashtag tags from post content.
// Returns lowercase hashtags as-is (Nostr-compatible).
// e.g., "Hello #dart #Programming" → ["dart", "programming"]
func extractTagsFromContent(content string) []string {
	re := regexp.MustCompile(`#(\w+)`)
	matches := re.FindAllStringSubmatch(content, -1)

	tagSet := make(map[string]bool)
	for _, match := range matches {
		tagSet[strings.ToLower(match[1])] = true
	}

	tags := make([]string, 0, len(tagSet))
	for tag := range tagSet {
		tags = append(tags, tag)
	}
	return tags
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
		// Extract tags from post content
		tags := extractTagsFromContent(p.Content)

		// Calculate WoT score based on tags
		var wotScore float64
		if len(tags) > 0 && s.trustSvc != nil {
			// Use primary tag (first one) for WoT calculation
			wotScore = s.trustSvc.CalculateWoTScore(ctx, p.AuthorPub, tags[0])
		} else {
			// No tags or no trust service - use overall WoT or neutral
			if s.trustSvc != nil {
				wotScore = s.trustSvc.CalculateOverallWoT(ctx, p.AuthorPub)
			} else {
				wotScore = 2.5 // Neutral default
			}
		}

		items = append(items, map[string]interface{}{
			"id":        p.EventID,
			"content":   p.Content,
			"timestamp": time.Unix(p.CreatedAt, 0).Format(time.RFC3339),
			"imageUrl":  nil,
			// Counts are not yet persisted; default to zero so frontend renders correctly.
			"replyCount":        0,
			"repostCount":       0,
			"likeCount":         0,
			"wotScore":          wotScore,
			"boostedByNetwork":  false,
			"tags":              tags,
			"author": map[string]interface{}{
				"pubkey":   p.AuthorPub,
				"nickname": "",
				"wotScore": wotScore,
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

	// Track the reply relationship for easy fetching of thread replies
	_ = s.db.Q.InsertPostReply(ctx, dbgen.InsertPostReplyParams{
		ID:          evt.ID,
		ReplyEventID: evt.ID,
		ParentEventID: req.PostID,
	})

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

// postGet returns a single post by ID with author info and WoT score.
func (s *Service) postGet(payload json.RawMessage) (json.RawMessage, error) {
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
	post, err := s.db.Q.GetPostById(ctx, req.PostID)
	if err != nil {
		log.Printf("[twitter] postGet: failed to fetch post: %v", err)
		return nil, fmt.Errorf("post not found")
	}

	// Get author node info
	var authorNick string
	authorNode, err := s.db.Q.GetNodeByPub(ctx, post.AuthorPub)
	if err == nil {
		authorNick = authorNode.Nickname
	}

	// Calculate WoT score
	var wotScore float64
	tags := extractTagsFromContent(post.Content)
	if len(tags) > 0 && s.trustSvc != nil {
		wotScore = s.trustSvc.CalculateWoTScore(ctx, post.AuthorPub, tags[0])
	} else if s.trustSvc != nil {
		wotScore = s.trustSvc.CalculateOverallWoT(ctx, post.AuthorPub)
	} else {
		wotScore = 2.5
	}

	return json.Marshal(map[string]interface{}{
		"id":        post.EventID,
		"content":   post.Content,
		"timestamp": time.Unix(post.CreatedAt, 0).Format(time.RFC3339),
		"wotScore":  wotScore,
		"tags":      tags,
		"author": map[string]interface{}{
			"pubkey":   post.AuthorPub,
			"nickname": authorNick,
			"wotScore": wotScore,
		},
	})
}

// postGetReplies returns all replies to a specific post.
func (s *Service) postGetReplies(payload json.RawMessage) (json.RawMessage, error) {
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
	replies, err := s.db.Q.GetPostReplies(ctx, req.PostID)
	if err != nil {
		log.Printf("[twitter] postGetReplies: failed to fetch replies: %v", err)
		return json.Marshal(map[string]interface{}{"items": []interface{}{}})
	}

	items := make([]map[string]interface{}, 0, len(replies))
	for _, reply := range replies {
		// Get author info
		var authorNick string
		authorNode, err := s.db.Q.GetNodeByPub(ctx, reply.AuthorPub)
		if err == nil {
			authorNick = authorNode.Nickname
		}

		// Calculate WoT score for reply author
		var wotScore float64
		tags := extractTagsFromContent(reply.Content)
		if len(tags) > 0 && s.trustSvc != nil {
			wotScore = s.trustSvc.CalculateWoTScore(ctx, reply.AuthorPub, tags[0])
		} else if s.trustSvc != nil {
			wotScore = s.trustSvc.CalculateOverallWoT(ctx, reply.AuthorPub)
		} else {
			wotScore = 2.5
		}

		items = append(items, map[string]interface{}{
			"id":        reply.EventID,
			"content":   reply.Content,
			"timestamp": time.Unix(reply.CreatedAt, 0).Format(time.RFC3339),
			"wotScore":  wotScore,
			"author": map[string]interface{}{
				"pubkey":   reply.AuthorPub,
				"nickname": authorNick,
				"wotScore": wotScore,
			},
		})
	}

	return json.Marshal(map[string]interface{}{"items": items})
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
