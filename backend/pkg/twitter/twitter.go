package twitter

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/swarm"
)

const (
	NeutralWoTScore  = 2.5
	DefaultFeedLimit = 40
	MaxQuotesPerPost = 10
)

var (
	nostrRefRegex    = regexp.MustCompile(`nostr:(nevent1|note1|npub1|nprofile1|naddr1)\S+`)
	cachingInFlight  sync.Map
)

type Service struct {
	db       *store.DB
	trustSvc *network.Service

	mu  sync.RWMutex
	mgr *relay.Manager
}

func NewService(db *store.DB, trustSvc *network.Service) *Service {
	return &Service{db: db, trustSvc: trustSvc}
}

// SetManager wires the live relay Manager into the service once it's
// available (relay startup happens asynchronously after the service is
// registered with the router).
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
	case "feed.get":
		return s.feedGet(payload)
	case "feed.friends":
		return s.feedGetFollows(payload)
	case "feed.by_author":
		return s.feedGetByAuthor(payload)
	case "feed.by_tag":
		return s.feedGetByTag(payload)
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
	case "post.tag_repair":
		return s.postTagRepair(payload)
	case "post.get_tag_repairs":
		return s.postGetTagRepairs(payload)
	case "post.debug":
		return s.postDebug(payload)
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

// stripNostrReferences removes all nostr: protocol references from content
func stripNostrReferences(content string) string {
	return strings.TrimSpace(nostrRefRegex.ReplaceAllString(content, ""))
}

// calculateWoTScore computes the Web of Trust score for a pubkey based on tags
func (s *Service) calculateWoTScore(ctx context.Context, pubkey string, tags []string) float64 {
	if s.trustSvc == nil {
		return NeutralWoTScore
	}
	if len(tags) > 0 {
		var totalScore float64
		for _, tag := range tags {
			totalScore += s.trustSvc.CalculateWoTScore(ctx, pubkey, tag)
		}
		return totalScore / float64(len(tags))
	}
	return s.trustSvc.CalculateOverallWoT(ctx, pubkey)
}

type mediaAttachment struct {
	URL      string `json:"url"`
	CID      string `json:"cid"`
	SHA256   string `json:"sha256"`
	MimeType string `json:"mimeType"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	FileSize int    `json:"fileSize,omitempty"`
}

type intentSQL struct {
	x, y sql.NullFloat64
}

func sqlNullInt(v int) sql.NullInt64 {
	if v == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(v), Valid: true}
}

func intentToSQL(x, y *float64) intentSQL {
	var r intentSQL
	if x != nil && y != nil {
		r.x = sql.NullFloat64{Float64: *x, Valid: true}
		r.y = sql.NullFloat64{Float64: *y, Valid: true}
	}
	return r
}

func (s *Service) resolveMediaURL(ctx context.Context, sha256, originalURL string) string {
	resolved := swarm.ResolveBlock(ctx, s.db, sha256, originalURL)
	// Only worth background-caching when resolution fell through to a real
	// Blossom URL unchanged — CID-only content (no Blossom URL at all, e.g.
	// Blossom disabled) has nothing here to fetch over HTTP; that's the
	// Bitswap prefetcher's job (pkg/swarm/prefetch.go's tryBitswap).
	if resolved == originalURL && sha256 != "" && originalURL != "" {
		if gwURL, _ := s.db.Q.GetConfig(ctx, "swarm.gateway_url"); gwURL != "" {
			s.backgroundCache(sha256, originalURL)
		}
	}
	return resolved
}

func (s *Service) backgroundCache(sha256, url string) {
	if _, loaded := cachingInFlight.LoadOrStore(sha256, true); loaded {
		return
	}
	go func() {
		defer cachingInFlight.Delete(sha256)

		ctx := context.Background()
		dataDir, _ := s.db.Q.GetConfig(ctx, "swarm.data_dir")
		if dataDir == "" {
			return
		}

		resp, err := http.Get(url)
		if err != nil {
			log.Printf("[media-cache] Download failed for %s: %v", sha256[:min(8, len(sha256))], err)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 50*1024*1024))
		if err != nil {
			return
		}
		if err := swarm.CacheAndAnnounce(ctx, s.db, dataDir, sha256, data); err != nil {
			log.Printf("[media-cache] Cache failed for %s: %v", sha256[:min(8, len(sha256))], err)
		}
	}()
}

// buildFeedItem creates a feed item map from a post with all metadata
func (s *Service) buildFeedItem(ctx context.Context, p dbgen.Post) (map[string]interface{}, error) {
	var tags []string
	if storedTags, err := s.db.Q.GetPostTags(ctx, p.EventID); err == nil && len(storedTags) > 0 {
		for _, st := range storedTags {
			tags = append(tags, st.TagName)
		}
	} else {
		tags = extractTagsFromContent(p.Content)
	}
	wotScore := s.calculateWoTScore(ctx, p.AuthorPub, tags)

	var authorNick, authorAvatar string
	if node, err := s.db.Q.GetNodeByPub(ctx, p.AuthorPub); err == nil {
		authorNick = node.Nickname
		authorAvatar = node.AvatarUrl
	}

	counts, _ := s.db.Q.GetPostEngagementCounts(ctx, dbgen.GetPostEngagementCountsParams{
		ParentEventID:   p.EventID,
		OriginalEventID: p.EventID,
		TargetEventID:   p.EventID,
	})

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

	// Fetch media attachments
	var imageUrl interface{}
	mediaList := []map[string]interface{}{}
	if mediaRows, err := s.db.Q.GetPostMedia(ctx, p.EventID); err == nil && len(mediaRows) > 0 {
		for _, m := range mediaRows {
			resolved := s.resolveMediaURL(ctx, m.Sha256Hash, m.Url)
			entry := map[string]interface{}{
				"url":         resolved,
				"fallbackUrl": m.Url,
				"sha256":      m.Sha256Hash,
				"mimeType":    m.MimeType,
			}
			if m.Cid != "" {
				entry["cid"] = m.Cid
			}
			if m.Width.Valid {
				entry["width"] = m.Width.Int64
			}
			if m.Height.Valid {
				entry["height"] = m.Height.Int64
			}
			if m.Blurhash != "" {
				entry["blurhash"] = m.Blurhash
			}
			mediaList = append(mediaList, entry)
		}
		imageUrl = s.resolveMediaURL(ctx, mediaRows[0].Sha256Hash, mediaRows[0].Url)
	}

	item := map[string]interface{}{
		"id":               p.EventID,
		"content":          p.Content,
		"timestamp":        time.Unix(p.CreatedAt, 0).Format(time.RFC3339),
		"imageUrl":         imageUrl,
		"media":            mediaList,
		"replyCount":       counts.ReplyCount,
		"repostCount":      counts.RepostCount,
		"likeCount":        counts.LikeCount,
		"wotScore":         wotScore,
		"boostedByNetwork": false,
		"tags":             tags,
		"author":           author,
	}

	if quotes, err := s.getQuotesForPost(ctx, p.EventID); err == nil && len(quotes) > 0 {
		item["quotes"] = quotes
	}

	if p.IntentX.Valid && p.IntentY.Valid {
		item["intent"] = map[string]interface{}{
			"x": p.IntentX.Float64,
			"y": p.IntentY.Float64,
		}
	}

	return item, nil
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
		req.Limit = DefaultFeedLimit
	}

	ctx := context.Background()
	posts, err := s.db.Q.GetFeedPosts(ctx, req.Limit)
	if err != nil {
		log.Printf("[twitter] feedGet: db error: %v", err)
		posts = nil
	}

	items := make([]map[string]interface{}, 0, len(posts))
	for _, p := range posts {
		item, err := s.buildFeedItem(ctx, p)
		if err != nil {
			log.Printf("[twitter] feedGet: failed to build item for %s: %v", p.EventID[:8], err)
			continue
		}
		items = append(items, item)
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

func (s *Service) feedGetFollows(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Limit int64 `json:"limit"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("invalid feed request: %w", err)
	}
	if req.Limit <= 0 {
		req.Limit = DefaultFeedLimit
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("no active user")
	}

	posts, err := s.db.Q.GetFollowsPosts(ctx, dbgen.GetFollowsPostsParams{
		FromPub:   me.NostrPub,
		FromPub_2: me.NostrPub,
		Limit:     req.Limit,
	})
	if err != nil {
		log.Printf("[twitter] feedGetFollows: db error: %v", err)
		posts = nil
	}

	log.Printf("[twitter] feedGetFollows: found %d posts from follows", len(posts))

	items := make([]map[string]interface{}, 0, len(posts))
	for _, p := range posts {
		item, err := s.buildFeedItem(ctx, p)
		if err != nil {
			log.Printf("[twitter] feedGetFollows: failed to build item for %s: %v", p.EventID[:8], err)
			continue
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
		req.Limit = DefaultFeedLimit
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
		item, err := s.buildFeedItem(ctx, p)
		if err != nil {
			log.Printf("[twitter] feedGetByAuthor: failed to build item for %s: %v", p.EventID[:8], err)
			continue
		}
		items = append(items, item)
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

// postCreate publishes a new Kind 1 short text note (tweet).
func (s *Service) postCreate(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Content string             `json:"content"`
		Tags    []string           `json:"tags"`
		IntentX *float64           `json:"intentX"`
		IntentY *float64           `json:"intentY"`
		Media   []mediaAttachment  `json:"media"`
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

	intentParams := intentToSQL(req.IntentX, req.IntentY)
	if req.IntentX != nil && req.IntentY != nil {
		tags = append(tags, nostr.Tag{"intent", fmt.Sprintf("%.2f", *req.IntentX), fmt.Sprintf("%.2f", *req.IntentY)})
	}

	// NIP-92: append media references to content and build imeta tags.
	// multiaddr is embedded per-attachment (below) so a post resolves over
	// Bitswap on its own, without depending on our separate Kind 10094
	// address announcement having reached the requester first — see
	// pkg/swarm/prefetch.go's tryBitswap, which needs a PeerID+dialable
	// address to connect.
	multiaddr, _ := s.db.Q.GetConfig(ctx, "swarm.multiaddr")
	content := req.Content
	for _, m := range req.Media {
		if m.URL != "" {
			content += "\n" + m.URL
		} else if m.CID != "" {
			content += "\n" + "cid:" + m.CID
		}

		var imetaParts []string
		if m.URL != "" {
			imetaParts = append(imetaParts, fmt.Sprintf("url %s", m.URL))
		}
		imetaParts = append(imetaParts,
			fmt.Sprintf("m %s", m.MimeType),
			fmt.Sprintf("x %s", m.SHA256),
		)
		if m.CID != "" {
			imetaParts = append(imetaParts, fmt.Sprintf("cid %s", m.CID))
		}
		if multiaddr != "" {
			imetaParts = append(imetaParts, fmt.Sprintf("p2p %s", multiaddr))
		}
		if m.Width > 0 && m.Height > 0 {
			imetaParts = append(imetaParts, fmt.Sprintf("dim %dx%d", m.Width, m.Height))
		}
		if m.FileSize > 0 {
			imetaParts = append(imetaParts, fmt.Sprintf("size %d", m.FileSize))
		}
		tag := append([]string{"imeta"}, imetaParts...)
		tags = append(tags, nostr.Tag(tag))
	}

	evt := nostr.Event{
		PubKey:    me.NostrPub,
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Kind:      1,
		Tags:      tags,
		Content:   content,
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}
	log.Printf("[twitter] postCreate: raw event: %s", evt.String())

	if err := s.db.Q.InsertNode(ctx, me.NostrPub); err != nil {
		log.Printf("[twitter] InsertNode warning: %v", err)
	}
	if _, err := s.db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   evt.ID,
		AuthorPub: me.NostrPub,
		Content:   evt.Content,
		Signature: evt.Sig,
		CreatedAt: int64(evt.CreatedAt),
		IntentX:   intentParams.x,
		IntentY:   intentParams.y,
		RawEvent:  evt.String(),
	}); err != nil {
		return nil, fmt.Errorf("store post: %w", err)
	}

	// Store media attachments
	for i, m := range req.Media {
		_ = s.db.Q.InsertPostMedia(ctx, dbgen.InsertPostMediaParams{
			PostEventID: evt.ID,
			Url:         m.URL,
			Sha256Hash:  m.SHA256,
			Cid:         m.CID,
			MimeType:    m.MimeType,
			Width:       sqlNullInt(m.Width),
			Height:      sqlNullInt(m.Height),
			FileSize:    int64(m.FileSize),
			SortOrder:   int64(i),
		})
	}

	// Store tag associations in post_tag junction table
	for _, t := range req.Tags {
		if err := s.db.Q.InsertPostTag(ctx, dbgen.InsertPostTagParams{
			PostEventID: evt.ID,
			TagName:     t,
			Source:      "author",
		}); err != nil {
			log.Printf("[twitter] postCreate: failed to insert post_tag %s: %v", t, err)
		}
	}
	contentTags := extractTagsFromContent(req.Content)
	for _, ct := range contentTags {
		_ = s.db.Q.InsertPostTag(ctx, dbgen.InsertPostTagParams{
			PostEventID: evt.ID,
			TagName:     ct,
			Source:      "content",
		})
	}

	relay.PublishToRelays(ctx, s.manager(), &evt)
	log.Printf("[twitter] postCreate: published event=%s", evt.ID)

	// Publish NIP-94 file metadata for each media attachment
	for _, m := range req.Media {
		if m.SHA256 == "" {
			continue
		}
		dim := ""
		if m.Width > 0 && m.Height > 0 {
			dim = fmt.Sprintf("%dx%d", m.Width, m.Height)
		}
		swarm.PublishNIP94(ctx, s.db, s.manager(), swarm.NIP94Manifest{
			URL:      m.URL,
			MimeType: m.MimeType,
			SHA256:   m.SHA256,
			Size:     int64(m.FileSize),
			Dim:      dim,
			CID:      m.CID,
			Fallback: m.URL,
		})
	}

	return json.Marshal(map[string]interface{}{"success": true, "eventId": evt.ID})
}

// postReply publishes a Kind 1 reply referencing the parent event (NIP-10).
func (s *Service) postReply(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID  string   `json:"postId"`
		Content string   `json:"content"`
		IntentX *float64 `json:"intentX"`
		IntentY *float64 `json:"intentY"`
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

	// req.PostID is always the immediate parent being replied to. If it's itself a
	// tracked reply, its own root_event_id is the thread's true root; otherwise
	// req.PostID is a root post and is its own root.
	rootID := req.PostID
	if parentRoot, err := s.db.Q.GetPostReplyRoot(ctx, req.PostID); err == nil && parentRoot != "" {
		rootID = parentRoot
	}

	// NIP-10: always mark the thread's true root; only add a distinct "reply"
	// marker when the immediate parent isn't itself the root — previously this
	// unconditionally set both markers to req.PostID, mislabeling intermediate
	// replies as the thread root.
	replyTags := nostr.Tags{{"e", rootID, "", "root"}}
	if req.PostID != rootID {
		replyTags = append(replyTags, nostr.Tag{"e", req.PostID, "", "reply"})
	}
	if req.IntentX != nil && req.IntentY != nil {
		replyTags = append(replyTags, nostr.Tag{"intent", fmt.Sprintf("%.2f", *req.IntentX), fmt.Sprintf("%.2f", *req.IntentY)})
	}

	evt := nostr.Event{
		PubKey:    me.NostrPub,
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Kind:      1,
		Tags:      replyTags,
		Content:   req.Content,
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}

	intentParams := intentToSQL(req.IntentX, req.IntentY)
	if err := s.db.Q.InsertNode(ctx, me.NostrPub); err != nil {
		log.Printf("[twitter] Failed to insert node: %v", err)
	}
	if _, err := s.db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   evt.ID,
		AuthorPub: me.NostrPub,
		Content:   evt.Content,
		Signature: evt.Sig,
		CreatedAt: int64(evt.CreatedAt),
		IntentX:   intentParams.x,
		IntentY:   intentParams.y,
		RawEvent:  evt.String(),
	}); err != nil {
		return nil, fmt.Errorf("store reply: %w", err)
	}

	// Track the reply relationship for easy fetching of thread replies
	if err := s.db.Q.InsertPostReply(ctx, dbgen.InsertPostReplyParams{
		ID:            evt.ID,
		ReplyEventID:  evt.ID,
		ParentEventID: req.PostID,
		RootEventID:   rootID,
	}); err != nil {
		log.Printf("[twitter] ERROR: Failed to track reply relationship: %v", err)
		// Don't fail the whole operation, but log it prominently
	} else {
		log.Printf("[twitter] Successfully tracked reply relationship: %s -> %s", evt.ID, req.PostID)
	}

	relay.PublishToRelays(ctx, s.manager(), &evt)
	log.Printf("[twitter] postReply: published reply=%s to parent=%s", evt.ID, req.PostID)
	return json.Marshal(map[string]interface{}{"success": true, "eventId": evt.ID})
}

// postRepost publishes a Kind 6 repost (NIP-18).
// If Content is provided, creates a quote post (repost with commentary).
func (s *Service) postRepost(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID  string   `json:"postId"`
		Content string   `json:"content"`
		IntentX *float64 `json:"intentX"`
		IntentY *float64 `json:"intentY"`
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

		quoteTags := nostr.Tags{
			{"q", req.PostID, relayHint, originalPost.AuthorPub},
			{"p", originalPost.AuthorPub, relayHint},
		}
		if req.IntentX != nil && req.IntentY != nil {
			quoteTags = append(quoteTags, nostr.Tag{"intent", fmt.Sprintf("%.2f", *req.IntentX), fmt.Sprintf("%.2f", *req.IntentY)})
		}

		evt = nostr.Event{
			PubKey:    me.NostrPub,
			CreatedAt: nostr.Timestamp(time.Now().Unix()),
			Kind:      1,
			Tags:      quoteTags,
			Content:   content,
		}
		log.Printf("[twitter] postRepost: creating Kind 1 quote with nevent reference")
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}

	// Store locally
	if err := s.db.Q.InsertNode(ctx, me.NostrPub); err != nil {
		log.Printf("[twitter] InsertNode warning: %v", err)
	}
	if _, err := s.db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   evt.ID,
		AuthorPub: me.NostrPub,
		Content:   evt.Content,
		Signature: evt.Sig,
		CreatedAt: int64(evt.CreatedAt),
		RawEvent:  evt.String(),
	}); err != nil {
		log.Printf("[twitter] postRepost: failed to store locally: %v", err)
	}

	if err := s.db.Q.InsertPostRepost(ctx, dbgen.InsertPostRepostParams{
		ID:              evt.ID + "-repost",
		RepostEventID:   evt.ID,
		OriginalEventID: req.PostID,
		ReposterPub:     me.NostrPub,
		CreatedAt:       int64(evt.CreatedAt),
	}); err != nil {
		log.Printf("[twitter] postRepost: failed to track repost: %v", err)
	}

	relay.PublishToRelays(ctx, s.manager(), &evt)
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

	relay.PublishToRelays(ctx, s.manager(), &evt)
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

// postDebug reconstructs a post's Nostr event fields (id, pubkey, content,
// sig, created_at, tags) from local storage for the "view raw" debug
// screen, plus resolution details for each media attachment. Reconstructed
// rather than replayed from an originally-stored wire payload (this app
// doesn't keep one) — tag order and any imeta sub-fields not persisted
// per-post (e.g. the author's "p2p" multiaddr, tracked only per-author in
// p2p_peer_addr) may not exactly match what was originally signed.
func (s *Service) postDebug(payload json.RawMessage) (json.RawMessage, error) {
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
		return nil, fmt.Errorf("post not found")
	}

	tags := make([][]string, 0)

	for _, t := range extractTagsFromContent(post.Content) {
		tags = append(tags, []string{"t", t})
	}
	if storedTags, err := s.db.Q.GetPostTags(ctx, req.PostID); err == nil {
		for _, st := range storedTags {
			if st.Source == "author" {
				tags = append(tags, []string{"t", st.TagName})
			}
		}
	}

	replyTo, _ := s.db.Q.GetReplyParent(ctx, req.PostID)
	if replyTo != "" {
		tags = append(tags, []string{"e", replyTo, "", "reply"})
	}
	quotedEvent, _ := s.db.Q.GetQuotedEvent(ctx, req.PostID)
	if quotedEvent != "" {
		tags = append(tags, []string{"q", quotedEvent})
	}
	if post.IntentX.Valid && post.IntentY.Valid {
		tags = append(tags, []string{
			"intent",
			fmt.Sprintf("%g", post.IntentX.Float64),
			fmt.Sprintf("%g", post.IntentY.Float64),
		})
	}

	// The "p2p" imeta sub-field isn't stored per-post (only postCreate's
	// own snapshot of it at signing time is, and that's not persisted
	// anywhere either) — reconstruct it from whatever address this author
	// is *currently* known by, own posts included, so the debug view can
	// still answer "does this device/author have a dialable P2P address at
	// all" even though it may not exactly match what was embedded when
	// this specific post was originally signed.
	authorMultiaddr := ""
	if me, err := s.db.Q.GetUser(ctx); err == nil && me.NostrPub == post.AuthorPub {
		authorMultiaddr, _ = s.db.Q.GetConfig(ctx, "swarm.multiaddr")
	} else if addr, err := s.db.Q.GetPeerAddr(ctx, post.AuthorPub); err == nil {
		var addrs []string
		if json.Unmarshal([]byte(addr.Multiaddrs), &addrs) == nil && len(addrs) > 0 {
			authorMultiaddr = addrs[0]
		}
	}

	mediaRows, _ := s.db.Q.GetPostMedia(ctx, req.PostID)
	media := make([]map[string]any, 0, len(mediaRows))
	for _, m := range mediaRows {
		imeta := []string{"imeta"}
		if m.Url != "" {
			imeta = append(imeta, "url "+m.Url)
		}
		if m.MimeType != "" {
			imeta = append(imeta, "m "+m.MimeType)
		}
		if m.Sha256Hash != "" {
			imeta = append(imeta, "x "+m.Sha256Hash)
		}
		if m.Cid != "" {
			imeta = append(imeta, "cid "+m.Cid)
		}
		if authorMultiaddr != "" {
			imeta = append(imeta, "p2p "+authorMultiaddr)
		}
		tags = append(tags, imeta)

		media = append(media, map[string]any{
			"sha256":      m.Sha256Hash,
			"cid":         m.Cid,
			"url":         m.Url,
			"resolvedUrl": s.resolveMediaURL(ctx, m.Sha256Hash, m.Url),
			"mimeType":    m.MimeType,
			"fileSize":    m.FileSize,
		})
	}

	wotScore := s.calculateWoTScore(ctx, post.AuthorPub, extractTagsFromContent(post.Content))

	event := map[string]any{
		"id":         post.EventID,
		"pubkey":     post.AuthorPub,
		"created_at": post.CreatedAt,
		"kind":       1,
		"content":    post.Content,
		"sig":        post.Signature,
		"tags":       tags,
	}
	debug := map[string]any{
		"wotScore":        wotScore,
		"replyTo":         replyTo,
		"quotedEvent":     quotedEvent,
		"media":           media,
		"authorMultiaddr": authorMultiaddr,
		"note":            "tags are reconstructed from local storage, not the original wire payload — order may differ, and the 'p2p' imeta field shows this author's *current* known address rather than whatever was embedded when this specific post was originally signed",
	}
	return json.Marshal(map[string]any{"event": event, "debug": debug})
}

// maxReplyTreeDepth caps postGetReplies's recursive walk — a safety net against
// pathological/cyclic data, not a UX limit (real threads never get remotely this deep).
const maxReplyTreeDepth = 30

type replyRow struct {
	eventID       string
	parentEventID string
	authorPub     string
	content       string
	createdAt     int64
}

// postGetReplies returns the full reply tree under a post (not just direct children).
// Implemented as a raw query rather than through sqlc: sqlc's SQLite parser can't
// handle this WITH RECURSIVE CTE (fails with a false "ambiguous column" error even
// though the query runs fine directly against SQLite) — same raw-query fallback
// already used by postGetReposts/postGetReactions in this file.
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
	rows, err := s.db.SQL().QueryContext(ctx, `
		WITH RECURSIVE thread(event_id, parent_event_id, depth) AS (
			SELECT reply_event_id, parent_event_id, 1
			FROM post_reply
			WHERE parent_event_id = ?
			UNION ALL
			SELECT pr.reply_event_id, pr.parent_event_id, thread.depth + 1
			FROM post_reply pr
			JOIN thread ON pr.parent_event_id = thread.event_id
			WHERE thread.depth < ?
		)
		SELECT p.event_id, thread.parent_event_id, p.author_pub, p.content, p.created_at
		FROM thread
		JOIN post p ON p.event_id = thread.event_id
		ORDER BY thread.depth ASC, p.created_at ASC
	`, req.PostID, maxReplyTreeDepth)
	if err != nil {
		log.Printf("[twitter] postGetReplies: failed to fetch replies: %v", err)
		return json.Marshal(map[string]interface{}{"items": []interface{}{}})
	}
	defer rows.Close()

	var replies []replyRow
	for rows.Next() {
		var r replyRow
		if err := rows.Scan(&r.eventID, &r.parentEventID, &r.authorPub, &r.content, &r.createdAt); err != nil {
			continue
		}
		replies = append(replies, r)
	}

	items := make([]map[string]interface{}, 0, len(replies))
	for _, reply := range replies {
		// Get author info
		var authorNick, authorAvatar string
		authorNode, err := s.db.Q.GetNodeByPub(ctx, reply.authorPub)
		if err == nil {
			authorNick = authorNode.Nickname
			authorAvatar = authorNode.AvatarUrl
		}

		// Calculate WoT score for reply author based on all tags
		var wotScore float64
		tags := extractTagsFromContent(reply.content)
		if len(tags) > 0 && s.trustSvc != nil {
			// Average WoT score across all tags in the reply
			var totalScore float64
			for _, tag := range tags {
				totalScore += s.trustSvc.CalculateWoTScore(ctx, reply.authorPub, tag)
			}
			wotScore = totalScore / float64(len(tags))
		} else if s.trustSvc != nil {
			wotScore = s.trustSvc.CalculateOverallWoT(ctx, reply.authorPub)
		} else {
			wotScore = 2.5
		}

		// Build author object with proper null handling for empty fields
		author := map[string]interface{}{
			"pubkey":   reply.authorPub,
			"wotScore": wotScore,
		}
		if authorNick != "" {
			author["nickname"] = authorNick
		}
		if authorAvatar != "" {
			author["avatarUrl"] = authorAvatar
		}

		items = append(items, map[string]interface{}{
			"id":        reply.eventID,
			"parentId":  reply.parentEventID,
			"content":   reply.content,
			"timestamp": time.Unix(reply.createdAt, 0).Format(time.RFC3339),
			"wotScore":  wotScore,
			"tags":      tags,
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
		LIMIT ?
	`, postID, MaxQuotesPerPost)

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
					} else {
						log.Printf("[twitter] Quote JSON missing 'content' field from %s", pub.String[:8])
					}
				} else {
					log.Printf("[twitter] Failed to parse quote JSON from %s: %v", pub.String[:8], err)
				}
			} else {
				// Plain text quote - strip all nostr: references using regex
				quotedText = stripNostrReferences(content.String)
			}
		}

		if quotedText == "" {
			log.Printf("[twitter] Quote has no extractable text for reposter %s", pub.String[:8])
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

// feedGetByTag returns posts matching a specific tag, optionally including child tags.
func (s *Service) feedGetByTag(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Tag             string `json:"tag"`
		IncludeChildren bool   `json:"includeChildren"`
		Limit           int64  `json:"limit"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("invalid feed.by_tag request: %w", err)
	}
	if req.Tag == "" {
		return nil, fmt.Errorf("tag is required")
	}
	if req.Limit <= 0 {
		req.Limit = DefaultFeedLimit
	}

	ctx := context.Background()
	var posts []dbgen.Post
	var err error
	if req.IncludeChildren {
		posts, err = s.db.Q.GetPostsByTagWithDescendants(ctx, dbgen.GetPostsByTagWithDescendantsParams{
			TagName: req.Tag,
			Limit:   req.Limit,
		})
	} else {
		posts, err = s.db.Q.GetPostsByTag(ctx, dbgen.GetPostsByTagParams{
			TagName: req.Tag,
			Limit:   req.Limit,
		})
	}
	if err != nil {
		log.Printf("[twitter] feedGetByTag: db error: %v", err)
		posts = nil
	}

	log.Printf("[twitter] feedGetByTag: found %d posts for tag %q", len(posts), req.Tag)

	items := make([]map[string]interface{}, 0, len(posts))
	for _, p := range posts {
		item, err := s.buildFeedItem(ctx, p)
		if err != nil {
			continue
		}
		items = append(items, item)
	}
	return json.Marshal(map[string]interface{}{"items": items})
}

// postTagRepair submits a tag repair suggestion and publishes as NIP-32 Kind 1985.
func (s *Service) postTagRepair(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID        string   `json:"postId"`
		SuggestedTags []string `json:"suggestedTags"`
		Reason        string   `json:"reason"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.PostID == "" || len(req.SuggestedTags) == 0 {
		return nil, fmt.Errorf("postId and suggestedTags are required")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("no active user")
	}

	// Build NIP-32 Kind 1985 label event
	tags := nostr.Tags{
		{"e", req.PostID},
		{"L", "hyfae/tag-repair"},
	}
	for _, t := range req.SuggestedTags {
		tags = append(tags, nostr.Tag{"l", t, "hyfae/tag-repair"})
	}

	evt := nostr.Event{
		PubKey:    me.NostrPub,
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Kind:      1985,
		Tags:      tags,
		Content:   req.Reason,
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}

	// Store locally
	suggestedJSON, _ := json.Marshal(req.SuggestedTags)
	repairID := fmt.Sprintf("repair_%d", time.Now().UnixNano())
	if err := s.db.Q.InsertTagRepair(ctx, dbgen.InsertTagRepairParams{
		ID:            repairID,
		PostEventID:   req.PostID,
		AuthorPub:     me.NostrPub,
		SuggestedTags: string(suggestedJSON),
		Reason:        req.Reason,
		EventID:       sql.NullString{String: evt.ID, Valid: true},
	}); err != nil {
		log.Printf("[twitter] postTagRepair: failed to store: %v", err)
	}

	relay.PublishToRelays(ctx, s.manager(), &evt)
	log.Printf("[twitter] postTagRepair: published Kind 1985 event=%s for post=%s", evt.ID, req.PostID)
	return json.Marshal(map[string]interface{}{"success": true, "eventId": evt.ID})
}

// postGetTagRepairs returns tag repair suggestions for a post.
func (s *Service) postGetTagRepairs(payload json.RawMessage) (json.RawMessage, error) {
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
	repairs, err := s.db.Q.GetTagRepairsForPost(ctx, req.PostID)
	if err != nil {
		return json.Marshal(map[string]interface{}{"items": []interface{}{}})
	}

	items := make([]map[string]interface{}, 0, len(repairs))
	for _, r := range repairs {
		var suggestedTags []string
		_ = json.Unmarshal([]byte(r.SuggestedTags), &suggestedTags)

		var authorNick string
		if node, err := s.db.Q.GetNodeByPub(ctx, r.AuthorPub); err == nil {
			authorNick = node.Nickname
		}

		item := map[string]interface{}{
			"id":            r.ID,
			"authorPub":     r.AuthorPub,
			"suggestedTags": suggestedTags,
			"reason":        r.Reason,
			"timestamp":     time.Unix(r.CreatedAt, 0).Format(time.RFC3339),
		}
		if authorNick != "" {
			item["authorNickname"] = authorNick
		}
		items = append(items, item)
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

