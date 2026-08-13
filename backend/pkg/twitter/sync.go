package twitter

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/swarm"
)

// RegisterSync registers the twitter module's live subscriptions and kicks off
// a historical backfill. Must be called before relay.StartupSync. pool must
// already be created (via relay.InitPool) since the backfill goroutine uses
// it immediately.
func RegisterSync(ctx context.Context, db *store.DB, registry *relay.Registry, pool *nostr.SimplePool, onUiEvent func(typ, mod, op string, payload []byte)) {
	// Subscribe to Kind 1 (notes), Kind 6 (reposts), Kind 7 (reactions), Kind 1985 (labels/tag repairs).
	feedFilter := nostr.Filters{
		{Kinds: []int{1, 6, 7, 1985}},
	}

	registry.Register(relay.Subscription{
		Name:    "twitter/feed",
		Filters: feedFilter,
		Handler: func(ctx context.Context, ev *nostr.Event) {
			switch ev.Kind {
			case 1:
				storePost(ctx, db, ev)
			case 6:
				storeRepost(ctx, db, ev)
			case 7:
				storeReaction(ctx, db, ev)
			case 1985:
				storeTagRepairEvent(ctx, db, ev)
			default:
				return
			}

			// Send UI notification only for Kind 1 notes
			if ev.Kind == 1 && onUiEvent != nil {
				item := map[string]interface{}{
					"id":              ev.ID,
					"content":         ev.Content,
					"timestamp":       time.Unix(int64(ev.CreatedAt), 0).Format(time.RFC3339),
					"imageUrl":        nil,
					"media":           []interface{}{},
					"replyCount":      0,
					"repostCount":     0,
					"likeCount":       0,
					"wotScore":        0.0,
					"boostedByNetwork": false,
					"author": map[string]interface{}{
						"pubkey":   ev.PubKey,
						"nickname": "",
						"wotScore": 0.0,
					},
				}
				payload, _ := json.Marshal(map[string]interface{}{"item": item})
				onUiEvent("event", "twitter", "event.new", payload)
			}
		},
	})


	// Historical backfill: fetch recent Kind 1 posts from all relays (limited to last 24h).
	go func() {
		relayUrls := loadRelayUrls(ctx, db)
		if len(relayUrls) == 0 {
			return
		}

		// Limit to posts from last 24 hours to avoid flooding the DB
		since := nostr.Timestamp(time.Now().Unix() - 24*60*60)
		limitedFilter := nostr.Filters{
			{Kinds: []int{1, 6, 7}, Since: &since},
		}

		log.Printf("[twitter] Starting historical feed backfill (last 24h) across %d relay(s)...", len(relayUrls))
		sub := pool.SubManyEose(ctx, relayUrls, limitedFilter)
		newCount := 0
		for ev := range sub {
			select {
			case <-ctx.Done():
				log.Printf("[twitter] Backfill cancelled")
				return
			default:
				if ev.Event.Kind == 1 && storePost(ctx, db, ev.Event) {
					newCount++
				}
			}
		}
		log.Printf("[twitter] Historical backfill complete: %d new post(s) stored.", newCount)
		if newCount > 0 && onUiEvent != nil {
			onUiEvent("event", "twitter", "feed.get", []byte(`{"status":"backfill_complete"}`))
		}
	}()

	log.Println("[twitter] Registered feed subscription (Kind 1/6/7).")
}

// storePost inserts a Kind 1 event into the local post table. Returns true if new.
func storePost(ctx context.Context, db *store.DB, ev *nostr.Event) bool {
	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[twitter] Failed to insert node: %v", err)
	}
	// Parse intent tag if present: ["intent", "x_value", "y_value"]
	var intentX, intentY sql.NullFloat64
	for _, tag := range ev.Tags {
		if len(tag) >= 3 && tag[0] == "intent" {
			if x, err := strconv.ParseFloat(tag[1], 64); err == nil {
				if y, err := strconv.ParseFloat(tag[2], 64); err == nil {
					intentX = sql.NullFloat64{Float64: x, Valid: true}
					intentY = sql.NullFloat64{Float64: y, Valid: true}
				}
			}
			break
		}
	}

	rows, err := db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   ev.ID,
		AuthorPub: ev.PubKey,
		Content:   ev.Content,
		Signature: ev.Sig,
		CreatedAt: int64(ev.CreatedAt),
		IntentX:   intentX,
		IntentY:   intentY,
		RawEvent:  ev.String(),
	})
	if err != nil {
		log.Printf("[twitter] Failed to store post: %v", err)
		return false
	}
	// event_id is the primary key, so a Nostr event we've already stored
	// hits ON CONFLICT DO NOTHING here (0 rows affected) rather than
	// erroring. A relay can redeliver the same event any number of times —
	// most commonly the historical backfill re-fetching the last 24h on
	// every app startup — and re-running the tag/media/reply parsing below
	// for an event whose content can't have changed would just re-insert
	// duplicate post_media/post_tag rows (neither has a unique constraint
	// making its own ON CONFLICT DO NOTHING effective), stacking up one
	// extra copy of every attachment each time.
	if rows == 0 {
		return false
	}

	// Extract and store tags from Nostr "t" tags
	for _, tag := range ev.Tags {
		if len(tag) >= 2 && tag[0] == "t" {
			_ = db.Q.InsertPostTag(ctx, dbgen.InsertPostTagParams{
				PostEventID: ev.ID,
				TagName:     strings.ToLower(tag[1]),
				Source:      "author",
			})
		}
	}
	for _, ct := range extractTagsFromContent(ev.Content) {
		_ = db.Q.InsertPostTag(ctx, dbgen.InsertPostTagParams{
			PostEventID: ev.ID,
			TagName:     ct,
			Source:      "content",
		})
	}

	// Parse NIP-92 imeta tags for media attachments
	imetaOrder := 0
	for _, tag := range ev.Tags {
		if len(tag) >= 2 && tag[0] == "imeta" {
			var url, mimeType, hash, cidStr, blurhash, p2pMultiaddr string
			var width, height int
			for _, part := range tag[1:] {
				if strings.HasPrefix(part, "url ") {
					url = strings.TrimPrefix(part, "url ")
				} else if strings.HasPrefix(part, "m ") {
					mimeType = strings.TrimPrefix(part, "m ")
				} else if strings.HasPrefix(part, "x ") {
					hash = strings.TrimPrefix(part, "x ")
				} else if strings.HasPrefix(part, "cid ") {
					cidStr = strings.TrimPrefix(part, "cid ")
				} else if strings.HasPrefix(part, "dim ") {
					dim := strings.TrimPrefix(part, "dim ")
					if parts := strings.SplitN(dim, "x", 2); len(parts) == 2 {
						w, _ := strconv.Atoi(parts[0])
						h, _ := strconv.Atoi(parts[1])
						width = w
						height = h
					}
				} else if strings.HasPrefix(part, "blurhash ") {
					blurhash = strings.TrimPrefix(part, "blurhash ")
				} else if strings.HasPrefix(part, "p2p ") {
					p2pMultiaddr = strings.TrimPrefix(part, "p2p ")
				}
			}
			if p2pMultiaddr != "" {
				swarm.UpsertPeerAddrFromPost(ctx, db, ev.PubKey, p2pMultiaddr)
			}
			if url != "" || cidStr != "" {
				_ = db.Q.InsertPostMedia(ctx, dbgen.InsertPostMediaParams{
					PostEventID: ev.ID,
					Url:         url,
					Sha256Hash:  hash,
					Cid:         cidStr,
					MimeType:    mimeType,
					Width:       sqlNullInt(width),
					Height:      sqlNullInt(height),
					Blurhash:    blurhash,
					SortOrder:   int64(imetaOrder),
				})
				imetaOrder++
			}
		}
	}

	// Parse NIP-10 reply tags to establish thread relationships
	var replyTo string
	var rootPost string
	for _, tag := range ev.Tags {
		if len(tag) >= 2 && tag[0] == "e" {
			marker := ""
			if len(tag) >= 4 {
				marker = tag[3]
			}
			// NIP-10: Prefer "reply" marker, fall back to root, then first e-tag
			if marker == "reply" {
				replyTo = tag[1]
				break
			} else if marker == "root" {
				rootPost = tag[1]
			} else if marker == "" && replyTo == "" && rootPost == "" {
				// Unmarked e-tag - use as fallback
				replyTo = tag[1]
			}
		}
	}

	// If no explicit reply marker, use root as the parent
	if replyTo == "" && rootPost != "" {
		replyTo = rootPost
	}

	// Store reply relationship if this is a reply
	// Track ALL replies, even if parent is missing - this ensures they get filtered from feeds
	if replyTo != "" {
		if err := db.Q.InsertPostReply(ctx, dbgen.InsertPostReplyParams{
			ID:            fmt.Sprintf("reply_%s", ev.ID[:8]),
			ReplyEventID:  ev.ID,
			ParentEventID: replyTo,
		}); err != nil {
			log.Printf("[twitter] ERROR: Failed to track incoming reply relationship: %v", err)
		} else {
			log.Printf("[twitter] Successfully tracked incoming reply: %s -> %s", ev.ID[:8], replyTo[:8])
		}
	}

	// Check for "q" tag indicating this is a quote post (Kind 1 with quoted event)
	var quotedEvent string
	for _, tag := range ev.Tags {
		if len(tag) >= 2 && tag[0] == "q" {
			quotedEvent = tag[1]
			break
		}
	}

	// If this is a quote post, store the repost relationship
	if quotedEvent != "" {
		if err := db.Q.InsertPostRepost(ctx, dbgen.InsertPostRepostParams{
			ID:              fmt.Sprintf("quote_%s", ev.ID[:8]),
			RepostEventID:   ev.ID,
			OriginalEventID: quotedEvent,
			ReposterPub:     ev.PubKey,
			CreatedAt:       int64(ev.CreatedAt),
		}); err != nil {
			log.Printf("[twitter] Failed to track quote post: %v", err)
		} else {
			log.Printf("[twitter] Stored quote post: %s quoted %s", ev.PubKey[:8], quotedEvent[:8])
		}
	}

	return true
}

// storeRepost handles incoming Kind 6 repost events (NIP-18)
func storeRepost(ctx context.Context, db *store.DB, ev *nostr.Event) {
	// Ensure the reposter exists in node table
	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[twitter] Failed to insert reposter node: %v", err)
	}

	// Only store as post if it has content (quote tweet)
	// Pure reposts (empty content) should only exist in post_repost table
	if ev.Content != "" {
		if _, err := db.Q.InsertPost(ctx, dbgen.InsertPostParams{
			EventID:   ev.ID,
			AuthorPub: ev.PubKey,
			Content:   ev.Content,
			Signature: ev.Sig,
			CreatedAt: int64(ev.CreatedAt),
			RawEvent:  ev.String(),
		}); err != nil {
			log.Printf("[twitter] Failed to store quote post: %v", err)
			return
		}
	}

	// Find the original post being reposted (first e-tag)
	var originalEventID string
	for _, tag := range ev.Tags {
		if len(tag) >= 2 && tag[0] == "e" {
			originalEventID = tag[1]
			break
		}
	}

	if originalEventID == "" {
		log.Printf("[twitter] Repost %s has no e-tag", ev.ID[:8])
		return
	}

	// Store the repost relationship
	if err := db.Q.InsertPostRepost(ctx, dbgen.InsertPostRepostParams{
		ID:              fmt.Sprintf("repost_%s", ev.ID[:8]),
		RepostEventID:   ev.ID,
		OriginalEventID: originalEventID,
		ReposterPub:     ev.PubKey,
		CreatedAt:       int64(ev.CreatedAt),
	}); err != nil {
		log.Printf("[twitter] Failed to track repost relationship: %v", err)
	} else {
		log.Printf("[twitter] Stored repost: %s reposted %s", ev.PubKey[:8], originalEventID[:8])
	}
}

// storeReaction handles incoming Kind 7 reaction events (NIP-25)
func storeReaction(ctx context.Context, db *store.DB, ev *nostr.Event) {
	// Ensure the reactor exists in node table
	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[twitter] Failed to insert reactor node: %v", err)
	}

	// NOTE: Do NOT store reactions as posts - they should only exist in post_like table
	// Otherwise they show up in the feed as separate posts

	// Find the target post being reacted to (last e-tag in NIP-25)
	var targetEventID string
	for i := len(ev.Tags) - 1; i >= 0; i-- {
		tag := ev.Tags[i]
		if len(tag) >= 2 && tag[0] == "e" {
			targetEventID = tag[1]
			break
		}
	}

	if targetEventID == "" {
		log.Printf("[twitter] Reaction %s has no e-tag", ev.ID[:8])
		return
	}

	// Store the reaction relationship
	if err := db.Q.InsertPostLike(ctx, dbgen.InsertPostLikeParams{
		ID:              fmt.Sprintf("like_%s", ev.ID[:8]),
		ReactionEventID: ev.ID,
		TargetEventID:   targetEventID,
		LikerPub:        ev.PubKey,
		Content:         ev.Content, // "+" or emoji or custom
		CreatedAt:       int64(ev.CreatedAt),
	}); err != nil {
		log.Printf("[twitter] Failed to track reaction relationship: %v", err)
	} else {
		log.Printf("[twitter] Stored reaction: %s reacted '%s' to %s", ev.PubKey[:8], ev.Content, targetEventID[:8])
	}
}

// storeTagRepairEvent handles incoming Kind 1985 label events (NIP-32) for tag repairs.
func storeTagRepairEvent(ctx context.Context, db *store.DB, ev *nostr.Event) {
	// Only process events in the hyfae/tag-repair namespace
	hasNamespace := false
	for _, tag := range ev.Tags {
		if len(tag) >= 2 && tag[0] == "L" && tag[1] == "hyfae/tag-repair" {
			hasNamespace = true
			break
		}
	}
	if !hasNamespace {
		return
	}

	// Find target post from "e" tag
	var targetPost string
	for _, tag := range ev.Tags {
		if len(tag) >= 2 && tag[0] == "e" {
			targetPost = tag[1]
			break
		}
	}
	if targetPost == "" {
		return
	}

	// Extract suggested tags from "l" tags
	var suggestedTags []string
	for _, tag := range ev.Tags {
		if len(tag) >= 3 && tag[0] == "l" && tag[2] == "hyfae/tag-repair" {
			suggestedTags = append(suggestedTags, tag[1])
		}
	}
	if len(suggestedTags) == 0 {
		return
	}

	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[twitter] Failed to insert repair author node: %v", err)
	}

	suggestedJSON, _ := json.Marshal(suggestedTags)
	_ = db.Q.InsertTagRepair(ctx, dbgen.InsertTagRepairParams{
		ID:            fmt.Sprintf("repair_%s", ev.ID[:8]),
		PostEventID:   targetPost,
		AuthorPub:     ev.PubKey,
		SuggestedTags: string(suggestedJSON),
		Reason:        ev.Content,
		EventID:       sql.NullString{String: ev.ID, Valid: true},
	})

	log.Printf("[twitter] Stored tag repair from %s for post %s", ev.PubKey[:8], targetPost[:8])
}

// loadRelayUrls fetches all configured relay URLs from the database.
func loadRelayUrls(ctx context.Context, db *store.DB) []string {
	relays, err := db.Q.GetRelays(ctx)
	if err != nil {
		return nil
	}
	urls := make([]string, 0, len(relays))
	for _, r := range relays {
		urls = append(urls, r.Url)
	}
	return urls
}
