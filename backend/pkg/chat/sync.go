package chat

import (
	"context"
	"log"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// RegisterSync registers the chat module's live Nostr subscription and kicks
// off a historical backfill to populate old messages into SQLite.
// Must be called before relay.StartupSync. pool must already be created
// (via relay.InitPool) since the backfill goroutine uses it immediately.
func RegisterSync(ctx context.Context, db *store.DB, registry *relay.Registry, pool *nostr.SimplePool, onUiEvent func(typ, mod, op string, payload []byte)) {

	me, err := db.Q.GetUser(ctx)
	if err != nil || me.NostrPub == "" {
		log.Println("[chat] RegisterSync: no active user profile, skipping DM subscription.")
		return
	}

	incomingFilter := nostr.Filters{
		{
			Kinds: []int{4},
			Tags:  nostr.TagMap{"p": []string{me.NostrPub}},
		},
	}

	// Live subscription: receives new messages as they arrive in real-time.
	registry.Register(relay.Subscription{
		Name:    "chat/direct-messages",
		Filters: incomingFilter,
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storeDM(ctx, db, ev, me.NostrPub)
			if onUiEvent != nil {
				onUiEvent("chat_update", "chat", "sync", []byte(`{"status":"new_message"}`))
			}
		},
	})

	// Historical backfill: fetch all past DMs that arrived before this session.
	// Runs in the background so it doesn't block startup.
	go func() {
		relayUrls := loadRelayUrls(ctx, db)
		if len(relayUrls) == 0 {
			return
		}

		log.Printf("[chat] Starting historical DM backfill across %d relay(s)...", len(relayUrls))
		sub := pool.SubManyEose(ctx, relayUrls, incomingFilter)
		newCount := 0
		for ev := range sub {
			select {
			case <-ctx.Done():
				log.Printf("[chat] Backfill cancelled")
				return
			default:
				if storeDM(ctx, db, ev.Event, me.NostrPub) {
					newCount++
				}
			}
		}
		log.Printf("[chat] Historical backfill complete: %d new message(s) stored.", newCount)
		if newCount > 0 && onUiEvent != nil {
			onUiEvent("chat_update", "chat", "sync", []byte(`{"status":"backfill_complete"}`))
		}
	}()

	log.Printf("[chat] Registered DM subscription for pub=%s...", me.NostrPub[:8])
}

// FetchPeerHistory performs an on-demand historical fetch for a specific peer
// conversation and stores any missing messages. Emits chat_update if new
// messages were found. Safe to call concurrently from getMessages.
func FetchPeerHistory(
	ctx context.Context,
	db *store.DB,
	pool *nostr.SimplePool,
	myPub, peerPub string,
	onUiEvent func(string, string, string, []byte),
) {
	relayUrls := loadRelayUrls(ctx, db)
	if len(relayUrls) == 0 || pool == nil {
		return
	}

	// Two filters: messages I sent to peer, and messages peer sent to me.
	filters := nostr.Filters{
		{Kinds: []int{4}, Authors: []string{myPub}, Tags: nostr.TagMap{"p": {peerPub}}},
		{Kinds: []int{4}, Authors: []string{peerPub}, Tags: nostr.TagMap{"p": {myPub}}},
	}

	sub := pool.SubManyEose(ctx, relayUrls, filters)
	newCount := 0
	for ev := range sub {
		receiverPub := myPub
		if ev.Event.PubKey == myPub {
			receiverPub = peerPub
		}
		err := db.Q.InsertDirectMessage(ctx, dbgen.InsertDirectMessageParams{
			ID:               ev.Event.ID,
			SenderPub:        ev.Event.PubKey,
			ReceiverPub:      receiverPub,
			EncryptedContent: ev.Event.Content,
			CreatedAt:        int64(ev.Event.CreatedAt),
		})
		_ = db.Q.InsertNode(ctx, ev.Event.PubKey)
		if err == nil {
			newCount++
		}
	}
	if newCount > 0 && onUiEvent != nil {
		onUiEvent("chat_update", "chat", "sync", []byte(`{"status":"new_message"}`))
	}
}

// storeDM inserts an incoming DM event into SQLite. Returns true if it was new.
func storeDM(ctx context.Context, db *store.DB, ev *nostr.Event, myPub string) bool {
	err := db.Q.InsertDirectMessage(ctx, dbgen.InsertDirectMessageParams{
		ID:               ev.ID,
		SenderPub:        ev.PubKey,
		ReceiverPub:      myPub,
		EncryptedContent: ev.Content,
		CreatedAt:        int64(ev.CreatedAt),
	})
	_ = db.Q.InsertNode(ctx, ev.PubKey)
	return err == nil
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
