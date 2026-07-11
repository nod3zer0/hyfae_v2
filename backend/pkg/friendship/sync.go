package friendship

import (
	"context"
	"log"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

var syncRegistered bool

func RegisterSync(ctx context.Context, db *store.DB, emitToUI EmitFunc) {
	if syncRegistered {
		return
	}
	user, err := db.Q.GetUser(ctx)
	if err != nil {
		log.Println("[friendship] No local user, skipping Kind 1059 subscription")
		return
	}

	privKey := user.EncryptedNostrPriv
	syncRegistered = true

	relay.Register(relay.Subscription{
		Name: "friendship-giftwrap",
		Filters: nostr.Filters{
			{
				Kinds: []int{nostr.KindGiftWrap},
				Tags:  nostr.TagMap{"p": []string{user.NostrPub}},
			},
		},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			if err := HandleIncomingGiftWrap(ctx, db, privKey, ev, emitToUI); err != nil {
				log.Printf("[friendship] Error handling gift wrap %s: %v", ev.ID[:8], err)
			}
		},
	})

	log.Printf("[friendship] Registered Kind 1059 subscription for %s", user.NostrPub[:8])
}
