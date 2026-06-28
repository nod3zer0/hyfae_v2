package twitter

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"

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
	case "feed.friends":
		return s.feedGetFriends(payload)
	case "feed.by_author":
		return s.feedGetByAuthor(payload)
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
	case "post.get_reposts":
		return s.postGetReposts(payload)
	case "post.get_reactions":
		return s.postGetReactions(payload)
	case "post.context":
		return s.postAddContext(payload)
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

	// Debug logging
	if len(tags) > 0 {
		log.Printf("[twitter] Extracted %d tags from content: %v", len(tags), tags)
	}

	return tags
}

// feedGet returns the most recent posts stored locally, ordered newest first.
func (s *Service) feedGet(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Limit int64 `json:"limit"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("invalid feed request: %w", err)
	}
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

		// Calculate WoT score based on all tags (average if multiple)
		var wotScore float64
		if len(tags) > 0 && s.trustSvc != nil {
			// Average WoT score across all tags in the post
			var totalScore float64
			for _, tag := range tags {
				totalScore += s.trustSvc.CalculateWoTScore(ctx, p.AuthorPub, tag)
			}
			wotScore = totalScore / float64(len(tags))
		} else {
			// No tags or no trust service - use overall WoT or neutral
			if s.trustSvc != nil {
				wotScore = s.trustSvc.CalculateOverallWoT(ctx, p.AuthorPub)
			} else {
				wotScore = 2.5 // Neutral default
			}
		}

		// Get author profile info
		var authorNick, authorAvatar string
		authorNode, err := s.db.Q.GetNodeByPub(ctx, p.AuthorPub)
		if err == nil {
			authorNick = authorNode.Nickname
			authorAvatar = authorNode.AvatarUrl
		}

		// Get real engagement counts from database
		counts, err := s.db.Q.GetPostEngagementCounts(ctx, dbgen.GetPostEngagementCountsParams{
			ParentEventID:   p.EventID,
			OriginalEventID: p.EventID,
			TargetEventID:   p.EventID,
		})
		var replyCount, repostCount, likeCount int64
		if err == nil {
			replyCount = counts.ReplyCount
			repostCount = counts.RepostCount
			likeCount = counts.LikeCount
		}

		// Build author object with proper null handling for empty fields
		author := map[string]interface{}{
			"pubkey":   p.AuthorPub,
			"wotScore": wotScore,
		}
		if authorNick != "" {
			author["nickname"] = authorNick
		}
		if authorAvatar != "" {
			author["avatarUrl"] = authorAvatar
		}

		// Build post item
		item := map[string]interface{}{
			"id":               p.EventID,
			"content":          p.Content,
			"timestamp":        time.Unix(p.CreatedAt, 0).Format(time.RFC3339),
			"imageUrl":         nil,
			"replyCount":       replyCount,
			"repostCount":      repostCount,
			"likeCount":        likeCount,
			"wotScore":         wotScore,
			"boostedByNetwork": false,
			"tags":             tags,
			"author":           author,
		}

		// Fetch and attach quote posts for this post
		quotes, err := s.getQuotesForPost(ctx, p.EventID)
		if err == nil && len(quotes) > 0 {
			item["quotes"] = quotes
		}

		items = append(items, item)
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

// feedGetFriends returns posts only from friends, ordered newest first.
func (s *Service) feedGetFriends(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Limit int64 `json:"limit"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("invalid feed request: %w", err)
	}
	if req.Limit <= 0 {
		req.Limit = 40
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("no active user")
	}

	posts, err := s.db.Q.GetFriendsPosts(ctx, dbgen.GetFriendsPostsParams{
		FromPub:   me.NostrPub,
		FromPub_2: me.NostrPub,
		Limit:     req.Limit,
	})
	if err != nil {
		log.Printf("[twitter] feedGetFriends: db error: %v", err)
		posts = nil
	}

	log.Printf("[twitter] feedGetFriends: found %d posts from friends", len(posts))

	items := make([]map[string]interface{}, 0, len(posts))
	for _, p := range posts {
		tags := extractTagsFromContent(p.Content)
		var wotScore float64
		if len(tags) > 0 && s.trustSvc != nil {
			var totalScore float64
			for _, tag := range tags {
				totalScore += s.trustSvc.CalculateWoTScore(ctx, p.AuthorPub, tag)
			}
			wotScore = totalScore / float64(len(tags))
		} else {
			if s.trustSvc != nil {
				wotScore = s.trustSvc.CalculateOverallWoT(ctx, p.AuthorPub)
			} else {
				wotScore = 2.5
			}
		}

		var authorNick, authorAvatar string
		authorNode, err := s.db.Q.GetNodeByPub(ctx, p.AuthorPub)
		if err == nil {
			authorNick = authorNode.Nickname
			authorAvatar = authorNode.AvatarUrl
		}

		counts, err := s.db.Q.GetPostEngagementCounts(ctx, dbgen.GetPostEngagementCountsParams{ParentEventID: p.EventID, OriginalEventID: p.EventID, TargetEventID: p.EventID})
		var replyCount, repostCount, likeCount int64
		if err == nil {
			replyCount = counts.ReplyCount
			repostCount = counts.RepostCount
			likeCount = counts.LikeCount
		}

		author := map[string]interface{}{
			"pubkey":   p.AuthorPub,
			"wotScore": wotScore,
		}
		if authorNick != "" {
			author["nickname"] = authorNick
		}
		if authorAvatar != "" {
			author["avatarUrl"] = authorAvatar
		}

		// Build post item
		item := map[string]interface{}{
			"id":               p.EventID,
			"content":          p.Content,
			"timestamp":        time.Unix(p.CreatedAt, 0).Format(time.RFC3339),
			"imageUrl":         nil,
			"replyCount":       replyCount,
			"repostCount":      repostCount,
			"likeCount":        likeCount,
			"wotScore":         wotScore,
			"boostedByNetwork": false,
			"tags":             tags,
			"author":           author,
		}

		// Fetch and attach quote posts for this post
		quotes, err := s.getQuotesForPost(ctx, p.EventID)
		if err == nil && len(quotes) > 0 {
			item["quotes"] = quotes
		}

		items = append(items, item)
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

// feedGetByAuthor returns posts from a specific author, ordered newest first.
func (s *Service) feedGetByAuthor(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		AuthorPub string `json:"authorPub"`
		Limit     int64  `json:"limit"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("invalid feed request: %w", err)
	}
	if req.Limit <= 0 {
		req.Limit = 40
	}

	ctx := context.Background()
	posts, err := s.db.Q.GetPostsByAuthor(ctx, dbgen.GetPostsByAuthorParams{
		AuthorPub: req.AuthorPub,
		Limit:     req.Limit,
	})
	if err != nil {
		log.Printf("[twitter] feedGetByAuthor: db error: %v", err)
		posts = nil
	}

	log.Printf("[twitter] feedGetByAuthor: found %d posts from author %s", len(posts), req.AuthorPub[:8])

	items := make([]map[string]interface{}, 0, len(posts))
	for _, p := range posts {
		tags := extractTagsFromContent(p.Content)
		var wotScore float64
		if len(tags) > 0 && s.trustSvc != nil {
			var totalScore float64
			for _, tag := range tags {
				totalScore += s.trustSvc.CalculateWoTScore(ctx, p.AuthorPub, tag)
			}
			wotScore = totalScore / float64(len(tags))
		} else {
			if s.trustSvc != nil {
				wotScore = s.trustSvc.CalculateOverallWoT(ctx, p.AuthorPub)
			} else {
				wotScore = 2.5
			}
		}

		var authorNick, authorAvatar string
		authorNode, err := s.db.Q.GetNodeByPub(ctx, p.AuthorPub)
		if err == nil {
			authorNick = authorNode.Nickname
			authorAvatar = authorNode.AvatarUrl
		}

		counts, err := s.db.Q.GetPostEngagementCounts(ctx, dbgen.GetPostEngagementCountsParams{ParentEventID: p.EventID, OriginalEventID: p.EventID, TargetEventID: p.EventID})
		var replyCount, repostCount, likeCount int64
		if err == nil {
			replyCount = counts.ReplyCount
			repostCount = counts.RepostCount
			likeCount = counts.LikeCount
		}

		author := map[string]interface{}{
			"pubkey":   p.AuthorPub,
			"wotScore": wotScore,
		}
		if authorNick != "" {
			author["nickname"] = authorNick
		}
		if authorAvatar != "" {
			author["avatarUrl"] = authorAvatar
		}

		items = append(items, map[string]interface{}{
			"id":               p.EventID,
			"content":          p.Content,
			"timestamp":        time.Unix(p.CreatedAt, 0).Format(time.RFC3339),
			"imageUrl":         nil,
			"replyCount":       replyCount,
			"repostCount":      repostCount,
			"likeCount":        likeCount,
			"wotScore":         wotScore,
			"boostedByNetwork": false,
			"tags":             tags,
			"author":           author,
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

	if err := s.db.Q.InsertNode(ctx, me.NostrPub); err != nil {
		log.Printf("[twitter] InsertNode warning: %v", err)
	}
	if err := s.db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   evt.ID,
		AuthorPub: me.NostrPub,
		Content:   evt.Content,
		Signature: evt.Sig,
		CreatedAt: int64(evt.CreatedAt),
	}); err != nil {
		return nil, fmt.Errorf("store post: %w", err)
	}

	relay.PublishToRelays(ctx, s.db, &evt)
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
	if err := s.db.Q.InsertPostReply(ctx, dbgen.InsertPostReplyParams{
		ID:            evt.ID,
		ReplyEventID:  evt.ID,
		ParentEventID: req.PostID,
	}); err != nil {
		log.Printf("[twitter] ERROR: Failed to track reply relationship: %v", err)
		// Don't fail the whole operation, but log it prominently
	} else {
		log.Printf("[twitter] Successfully tracked reply relationship: %s -> %s", evt.ID, req.PostID)
	}

	relay.PublishToRelays(ctx, s.db, &evt)
	log.Printf("[twitter] postReply: published reply=%s to parent=%s", evt.ID, req.PostID)
	return json.Marshal(map[string]interface{}{"success": true, "eventId": evt.ID})
}

// postRepost publishes a Kind 6 repost (NIP-18).
// If Content is provided, creates a quote post (repost with commentary).
func (s *Service) postRepost(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID  string `json:"postId"`
		Content string `json:"content"` // Optional: if provided, creates a quote post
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

	// Get the original post to find its author (required by NIP-18)
	originalPost, err := s.db.Q.GetPostById(ctx, req.PostID)
	if err != nil {
		log.Printf("[twitter] postRepost FAILED: original post %s not found: %v", req.PostID, err)
		return nil, fmt.Errorf("original post not found: %w", err)
	}

	log.Printf("[twitter] postRepost: received content=%q for post=%s", req.Content, req.PostID[:8])

	var evt nostr.Event
	if req.Content == "" {
		// Pure repost: Kind 6 with empty content (NIP-18)
		evt = nostr.Event{
			PubKey:    me.NostrPub,
			CreatedAt: nostr.Timestamp(time.Now().Unix()),
			Kind:      6,
			Tags: nostr.Tags{
				{"e", req.PostID},
				{"p", originalPost.AuthorPub},
			},
			Content: "",
		}
	} else {
		// Quote post: Kind 1 note with "q" tag (Amethyst/Damus compatible)
		// Format matches Amethyst: ["q", event_id, relay_hint, author_pubkey]
		relayHint := ""
		relays, err := s.db.Q.GetRelays(ctx)
		if err == nil && len(relays) > 0 {
			relayHint = relays[0].Url
		}

		// Create NIP-19 nevent reference for the quoted post
		nevent, err := nip19.EncodeEvent(req.PostID, []string{relayHint}, originalPost.AuthorPub)
		if err != nil {
			log.Printf("[twitter] Failed to encode nevent: %v", err)
			nevent = req.PostID // fallback to raw event ID
		}

		// Content format: "user's commentary nostr:nevent1..."
		content := req.Content
		if !strings.Contains(content, "nostr:") {
			content = fmt.Sprintf("%s nostr:%s", req.Content, nevent)
		}

		evt = nostr.Event{
			PubKey:    me.NostrPub,
			CreatedAt: nostr.Timestamp(time.Now().Unix()),
			Kind:      1,
			Tags: nostr.Tags{
				{"q", req.PostID, relayHint, originalPost.AuthorPub},
				{"p", originalPost.AuthorPub, relayHint},
			},
			Content: content,
		}
		log.Printf("[twitter] postRepost: creating Kind 1 quote with nevent reference")
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}

	relay.PublishToRelays(ctx, s.db, &evt)
	log.Printf("[twitter] postRepost: published repost=%s of=%s (author=%s)", evt.ID, req.PostID, originalPost.AuthorPub[:8])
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

	// Get the target post to find its author (required by NIP-25)
	targetPost, err := s.db.Q.GetPostById(ctx, req.PostID)
	if err != nil {
		log.Printf("[twitter] postLike FAILED: target post %s not found: %v", req.PostID, err)
		return nil, fmt.Errorf("target post not found: %w", err)
	}

	// NIP-25: Kind 7 reaction requires both e-tag (post) and p-tag (author)
	evt := nostr.Event{
		PubKey:    me.NostrPub,
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Kind:      7,
		Tags: nostr.Tags{
			{"e", req.PostID},
			{"p", targetPost.AuthorPub},
		},
		Content: req.Content,
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}

	relay.PublishToRelays(ctx, s.db, &evt)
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
	var authorNick, authorAvatar string
	authorNode, err := s.db.Q.GetNodeByPub(ctx, post.AuthorPub)
	if err == nil {
		authorNick = authorNode.Nickname
		authorAvatar = authorNode.AvatarUrl
	}

	// Calculate WoT score based on all tags (average if multiple)
	var wotScore float64
	tags := extractTagsFromContent(post.Content)
	if len(tags) > 0 && s.trustSvc != nil {
		// Average WoT score across all tags in the post
		var totalScore float64
		for _, tag := range tags {
			totalScore += s.trustSvc.CalculateWoTScore(ctx, post.AuthorPub, tag)
		}
		wotScore = totalScore / float64(len(tags))
	} else if s.trustSvc != nil {
		wotScore = s.trustSvc.CalculateOverallWoT(ctx, post.AuthorPub)
	} else {
		wotScore = 2.5
	}

	// Build author object with proper null handling for empty fields
	author := map[string]interface{}{
		"pubkey":   post.AuthorPub,
		"wotScore": wotScore,
	}
	if authorNick != "" {
		author["nickname"] = authorNick
	}
	if authorAvatar != "" {
		author["avatarUrl"] = authorAvatar
	}

	return json.Marshal(map[string]interface{}{
		"id":        post.EventID,
		"content":   post.Content,
		"timestamp": time.Unix(post.CreatedAt, 0).Format(time.RFC3339),
		"wotScore":  wotScore,
		"tags":      tags,
		"author":    author,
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
		var authorNick, authorAvatar string
		authorNode, err := s.db.Q.GetNodeByPub(ctx, reply.AuthorPub)
		if err == nil {
			authorNick = authorNode.Nickname
			authorAvatar = authorNode.AvatarUrl
		}

		// Calculate WoT score for reply author based on all tags
		var wotScore float64
		tags := extractTagsFromContent(reply.Content)
		if len(tags) > 0 && s.trustSvc != nil {
			// Average WoT score across all tags in the reply
			var totalScore float64
			for _, tag := range tags {
				totalScore += s.trustSvc.CalculateWoTScore(ctx, reply.AuthorPub, tag)
			}
			wotScore = totalScore / float64(len(tags))
		} else if s.trustSvc != nil {
			wotScore = s.trustSvc.CalculateOverallWoT(ctx, reply.AuthorPub)
		} else {
			wotScore = 2.5
		}

		// Build author object with proper null handling for empty fields
		author := map[string]interface{}{
			"pubkey":   reply.AuthorPub,
			"wotScore": wotScore,
		}
		if authorNick != "" {
			author["nickname"] = authorNick
		}
		if authorAvatar != "" {
			author["avatarUrl"] = authorAvatar
		}

		items = append(items, map[string]interface{}{
			"id":        reply.EventID,
			"content":   reply.Content,
			"timestamp": time.Unix(reply.CreatedAt, 0).Format(time.RFC3339),
			"wotScore":  wotScore,
			"author":    author,
		})
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

// postAddContext stores a context note for a post (community notes style).
func (s *Service) postAddContext(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID      string  `json:"postId"`
		ContextNote string  `json:"contextNote"`
		X           float64 `json:"x"`
		Y           float64 `json:"y"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("invalid context request: %w", err)
	}

	if req.PostID == "" || req.ContextNote == "" {
		return nil, fmt.Errorf("postId and contextNote are required")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("no active user")
	}

	// Store context note in database
	err = s.db.Q.InsertContextNote(ctx, dbgen.InsertContextNoteParams{
		ID:        fmt.Sprintf("ctx_%d", time.Now().UnixNano()),
		PostID:    req.PostID,
		AuthorPub: me.NostrPub,
		Note:      req.ContextNote,
		XCoord:    req.X,
		YCoord:    req.Y,
		CreatedAt: time.Now().Unix(),
	})

	if err != nil {
		return nil, fmt.Errorf("store context: %w", err)
	}

	log.Printf("[twitter] postAddContext: stored context note for post=%s", req.PostID)
	return json.Marshal(map[string]interface{}{"success": true})
}

// postGetReposts returns list of users who reposted a post
func (s *Service) postGetReposts(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID string `json:"postId"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()

	// Query reposters from database, including quote post content
	rows, err := s.db.SQL().QueryContext(ctx, `
		SELECT pr.reposter_pub, n.nickname, n.avatar_url, pr.created_at, p.content
		FROM post_repost pr
		LEFT JOIN node n ON pr.reposter_pub = n.nostr_pub
		LEFT JOIN post p ON pr.repost_event_id = p.event_id
		WHERE pr.original_event_id = ?
		ORDER BY pr.created_at DESC
	`, req.PostID)

	if err != nil {
		return nil, fmt.Errorf("query reposts: %w", err)
	}
	defer rows.Close()

	var reposts []map[string]interface{}
	var quotes []map[string]interface{}

	for rows.Next() {
		var pub, nick, avatar, content sql.NullString
		var createdAt int64
		if err := rows.Scan(&pub, &nick, &avatar, &createdAt, &content); err != nil {
			continue
		}

		item := map[string]interface{}{
			"pubkey":    pub.String,
			"timestamp": time.Unix(createdAt, 0).Format(time.RFC3339),
		}
		if nick.Valid && nick.String != "" {
			item["nickname"] = nick.String
		}
		if avatar.Valid && avatar.String != "" {
			item["avatarUrl"] = avatar.String
		}

		// If content exists and is non-empty, it's a quote post
		if content.Valid && content.String != "" {
			item["content"] = content.String
			quotes = append(quotes, item)
		} else {
			reposts = append(reposts, item)
		}
	}

	return json.Marshal(map[string]interface{}{
		"reposts": reposts,
		"quotes":  quotes,
	})
}

// postGetReactions returns list of users who reacted to a post
func (s *Service) postGetReactions(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID string `json:"postId"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()

	// Query reactors from database
	rows, err := s.db.SQL().QueryContext(ctx, `
		SELECT pl.liker_pub, pl.content, n.nickname, n.avatar_url, pl.created_at
		FROM post_like pl
		LEFT JOIN node n ON pl.liker_pub = n.nostr_pub
		WHERE pl.target_event_id = ?
		ORDER BY pl.created_at DESC
	`, req.PostID)

	if err != nil {
		return nil, fmt.Errorf("query reactions: %w", err)
	}
	defer rows.Close()

	var reactions []map[string]interface{}
	for rows.Next() {
		var pub, content, nick, avatar sql.NullString
		var createdAt int64
		if err := rows.Scan(&pub, &content, &nick, &avatar, &createdAt); err != nil {
			continue
		}

		reaction := map[string]interface{}{
			"pubkey":    pub.String,
			"content":   content.String, // The emoji or "+" sign
			"timestamp": time.Unix(createdAt, 0).Format(time.RFC3339),
		}
		if nick.Valid && nick.String != "" {
			reaction["nickname"] = nick.String
		}
		if avatar.Valid && avatar.String != "" {
			reaction["avatarUrl"] = avatar.String
		}
		reactions = append(reactions, reaction)
	}

	return json.Marshal(map[string]interface{}{"reactions": reactions})
}

// getQuotesForPost returns parsed quote posts for a given post
func (s *Service) getQuotesForPost(ctx context.Context, postID string) ([]map[string]interface{}, error) {
	rows, err := s.db.SQL().QueryContext(ctx, `
		SELECT pr.reposter_pub, n.nickname, n.avatar_url, p.content, pr.created_at
		FROM post_repost pr
		LEFT JOIN node n ON pr.reposter_pub = n.nostr_pub
		LEFT JOIN post p ON pr.repost_event_id = p.event_id
		WHERE pr.original_event_id = ?
		  AND p.content IS NOT NULL
		  AND p.content != ''
		ORDER BY pr.created_at DESC
		LIMIT 10
	`, postID)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var quotes []map[string]interface{}
	for rows.Next() {
		var pub, nick, avatar, content sql.NullString
		var createdAt int64
		if err := rows.Scan(&pub, &nick, &avatar, &content, &createdAt); err != nil {
			continue
		}

		// Parse content to extract quoted text
		var quotedText string
		if content.Valid && content.String != "" {
			if strings.HasPrefix(strings.TrimSpace(content.String), "{") {
				// NIP-18 JSON format - parse it
				var quotedPost map[string]interface{}
				if err := json.Unmarshal([]byte(content.String), &quotedPost); err == nil {
					if qContent, ok := quotedPost["content"].(string); ok {
						quotedText = qContent
					}
				}
			} else {
				// Plain text quote - strip nostr:nevent1... reference
				quotedText = content.String
				// Remove nostr:nevent1... at the end
				if idx := strings.Index(quotedText, "nostr:nevent1"); idx != -1 {
					quotedText = strings.TrimSpace(quotedText[:idx])
				} else if idx := strings.Index(quotedText, "nostr:note1"); idx != -1 {
					// Also handle nostr:note1 references
					quotedText = strings.TrimSpace(quotedText[:idx])
				}
			}
		}

		if quotedText == "" {
			quotedText = "[Quote with no text]"
		}

		quote := map[string]interface{}{
			"pubkey":  pub.String,
			"text":    quotedText,
			"created": time.Unix(createdAt, 0).Format(time.RFC3339),
		}
		if nick.Valid && nick.String != "" {
			quote["nickname"] = nick.String
		}
		quotes = append(quotes, quote)
	}

	return quotes, nil
}

