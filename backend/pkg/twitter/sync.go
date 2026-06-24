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

// RegisterSync registers the twitter module's live subscriptions and kicks off
// a historical backfill. Must be called before relay.StartupSync.
func RegisterSync(ctx context.Context, db *store.DB, onUiEvent func(typ, mod, op string, payload []byte)) {
	// Subscribe to Kind 1 (notes), Kind 6 (reposts), Kind 7 (reactions).
	feedFilter := nostr.Filters{
		{Kinds: []int{1, 6, 7}},
	}

	relay.Register(relay.Subscription{
		Name:    "twitter/feed",
		Filters: feedFilter,
		Handler: func(ctx context.Context, ev *nostr.Event) {
			if ev.Kind != 1 {
				return
			}
			storePost(ctx, db, ev)
			if onUiEvent != nil {
				item := map[string]interface{}{
					"id":              ev.ID,
					"content":         ev.Content,
					"timestamp":       time.Unix(int64(ev.CreatedAt), 0).Format(time.RFC3339),
					"imageUrl":        nil,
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
		sub := relay.GlobalPool.SubManyEose(ctx, relayUrls, limitedFilter)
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
	err := db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   ev.ID,
		AuthorPub: ev.PubKey,
		Content:   ev.Content,
		Signature: ev.Sig,
		CreatedAt: int64(ev.CreatedAt),
	})
	if err != nil {
		log.Printf("[twitter] Failed to store post: %v", err)
		return false
	}

	// Parse NIP-10 reply tags to establish thread relationships
	var replyTo string
	for _, tag := range ev.Tags {
		if len(tag) >= 2 && tag[0] == "e" {
			marker := ""
			if len(tag) >= 4 {
				marker = tag[3]
			}
			// Prefer "reply" marker, fall back to first e tag
			if marker == "reply" {
				replyTo = tag[1]
				break
			} else if marker == "" && replyTo == "" {
				replyTo = tag[1]
			}
		}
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

	return true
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
