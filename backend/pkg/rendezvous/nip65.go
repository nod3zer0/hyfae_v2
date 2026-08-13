package rendezvous

import (
	"context"
	"log"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/wiki"
)

// PublishRelayList builds and publishes a NIP-65 Kind 10002 event from the local relay config.
func PublishRelayList(ctx context.Context, db *store.DB, mgr *relay.Manager, privKey string) error {
	pubKey, err := nostr.GetPublicKey(privKey)
	if err != nil {
		return err
	}

	relays, err := db.Q.GetRelaysWithType(ctx)
	if err != nil {
		return err
	}

	evt := &nostr.Event{
		PubKey:    pubKey,
		CreatedAt: nostr.Now(),
		Kind:      10002,
		Tags:      nostr.Tags{},
		Content:   "",
	}

	for _, r := range relays {
		switch r.RelayType {
		case "inbox":
			evt.Tags = append(evt.Tags, nostr.Tag{"r", r.Url, "read"})
		case "outbox":
			evt.Tags = append(evt.Tags, nostr.Tag{"r", r.Url, "write"})
		default:
			evt.Tags = append(evt.Tags, nostr.Tag{"r", r.Url})
		}
	}

	if err := evt.Sign(privKey); err != nil {
		return err
	}

	mgr.PublishToAll(ctx, *evt)
	log.Printf("[rendezvous] Published Kind 10002 relay list with %d relays", len(relays))
	return nil
}

// IngestRelayList parses a Kind 10002 event and stores the relay list in the user_relay table.
func IngestRelayList(ctx context.Context, db *store.DB, ev *nostr.Event) error {
	if ev.Kind != 10002 {
		return nil
	}

	if err := db.Q.DeleteUserRelaysByPubkey(ctx, ev.PubKey); err != nil {
		return err
	}

	for _, tag := range ev.Tags {
		if len(tag) < 2 || tag[0] != "r" {
			continue
		}
		url := tag[1]
		if !nostr.IsValidRelayURL(url) {
			continue
		}
		url = nostr.NormalizeURL(url)

		role := "both"
		if len(tag) >= 3 {
			switch tag[2] {
			case "read":
				role = "inbox"
			case "write":
				role = "outbox"
			}
		}

		if err := db.Q.UpsertUserRelay(ctx, dbgen.UpsertUserRelayParams{
			Pubkey:   ev.PubKey,
			RelayUrl: url,
			Role:     role,
		}); err != nil {
			log.Printf("[rendezvous] Failed to upsert user relay %s for %s: %v", url, ev.PubKey[:8], err)
		}
	}

	log.Printf("[rendezvous] Ingested Kind 10002 from %s", ev.PubKey[:8])
	return nil
}

// RegisterSync registers a Kind 10002 subscription to ingest relay lists from contacts,
// and a Kind 1 subscription (from the same followed authors) that drives relay
// bridging — see bridge.go.
func RegisterSync(ctx context.Context, db *store.DB, registry *relay.Registry) {
	follows, err := db.Q.GetFollows(ctx, getLocalPubkey(ctx, db))
	if err != nil || len(follows) == 0 {
		log.Println("[rendezvous] No follows found, skipping Kind 10002 subscription")
		return
	}

	registry.Register(relay.Subscription{
		Name: "rendezvous-nip65",
		Filters: nostr.Filters{
			{
				Kinds:   []int{10002},
				Authors: follows,
			},
		},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			if err := IngestRelayList(ctx, db, ev); err != nil {
				log.Printf("[rendezvous] Error ingesting relay list: %v", err)
			}
		},
	})

	log.Printf("[rendezvous] Registered Kind 10002 subscription for %d contacts", len(follows))

	bridger := getOrCreateBridger(db)
	registry.Register(relay.Subscription{
		Name: "rendezvous-bridge",
		Filters: nostr.Filters{
			{
				Kinds:   []int{1},
				Authors: follows,
			},
		},
		Handler: bridger.handleNewPost,
	})

	// Separate, kind-30818-scoped subscription (rather than broadening the Kind-1
	// filter above) so wiki articles get the same real-time Pulse Mode delivery as
	// posts: without this, a friend only sees a followed author's wiki article if
	// they happen to share a relay with them, or explicitly issues a wantlist d-tag
	// want. handleNewPost is kind-agnostic (it just republishes the exact signed
	// event), so no new handler is needed.
	registry.Register(relay.Subscription{
		Name: "rendezvous-bridge-wiki",
		Filters: nostr.Filters{
			{
				Kinds:   []int{wiki.KindWikiArticle},
				Authors: follows,
			},
		},
		Handler: bridger.handleNewPost,
	})

	log.Printf("[rendezvous] Registered relay-bridging subscriptions (kind 1/30818) for %d contacts", len(follows))
}

func getLocalPubkey(ctx context.Context, db *store.DB) string {
	user, err := db.Q.GetUser(ctx)
	if err != nil {
		return ""
	}
	return user.NostrPub
}
