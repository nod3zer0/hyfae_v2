package friendship

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"
	"github.com/nbd-wtf/go-nostr/nip59"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

const (
	KindFriendRequest = 9733
	KindFriendAccept  = 9734
	KindTrustShare    = 9735
)

func SendFriendRequest(ctx context.Context, db *store.DB, mgr *relay.Manager, signer *identity.Signer, targetPub string, message string) error {
	content, _ := json.Marshal(map[string]string{
		"type":    "friend_request",
		"message": message,
	})

	rumor := nostr.Event{
		Kind:      KindFriendRequest,
		PubKey:    signer.Pubkey(),
		Content:   string(content),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", targetPub}},
	}

	if err := publishGiftWrap(ctx, db, mgr, signer, targetPub, rumor); err != nil {
		return err
	}

	err := db.Q.InsertFriendRequest(ctx, dbgen.InsertFriendRequestParams{
		CounterpartPub: targetPub,
		Direction:      "sent",
		Status:         "pending",
	})
	if err != nil {
		return fmt.Errorf("friendship: db insert request: %w", err)
	}

	log.Printf("[friendship] Sent friend request to %s", targetPub[:8])
	return nil
}

func SendFriendAccept(ctx context.Context, db *store.DB, mgr *relay.Manager, signer *identity.Signer, targetPub string) error {
	content, _ := json.Marshal(map[string]string{"type": "friend_accept"})

	rumor := nostr.Event{
		Kind:      KindFriendAccept,
		PubKey:    signer.Pubkey(),
		Content:   string(content),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", targetPub}},
	}

	if err := publishGiftWrap(ctx, db, mgr, signer, targetPub, rumor); err != nil {
		return err
	}

	err := db.Q.UpdateFriendRequestStatus(ctx, dbgen.UpdateFriendRequestStatusParams{
		Status:         "accepted",
		CounterpartPub: targetPub,
	})
	if err != nil {
		return fmt.Errorf("friendship: db update status: %w", err)
	}

	log.Printf("[friendship] Accepted friend request from %s", targetPub[:8])

	if err := ShareTrustData(ctx, db, mgr, signer, targetPub); err != nil {
		log.Printf("[friendship] Failed to bulk-sync trust data with new friend %s: %v", targetPub[:8], err)
	}

	return nil
}

func HandleIncomingGiftWrap(ctx context.Context, db *store.DB, signer *identity.Signer, gw *nostr.Event, emitToUI EmitFunc) error {
	decrypt := func(otherpubkey, ciphertext string) (string, error) {
		ck, err := signer.ConversationKey(otherpubkey)
		if err != nil {
			return "", err
		}
		return nip44.Decrypt(ciphertext, ck)
	}

	rumor, err := nip59.GiftUnwrap(*gw, decrypt)
	if err != nil {
		return fmt.Errorf("friendship: unwrap failed: %w", err)
	}

	switch rumor.Kind {
	case KindFriendRequest:
		return handleIncomingRequest(ctx, db, &rumor, emitToUI)
	case KindFriendAccept:
		return handleIncomingAccept(ctx, db, &rumor, emitToUI)
	case KindTrustShare:
		return handleIncomingTrustShare(ctx, db, &rumor)
	default:
		log.Printf("[friendship] Unknown inner rumor kind %d from %s", rumor.Kind, rumor.PubKey[:8])
		return nil
	}
}

func handleIncomingRequest(ctx context.Context, db *store.DB, rumor *nostr.Event, emitToUI EmitFunc) error {
	senderPub := rumor.PubKey

	existing, err := db.Q.GetFriendRequest(ctx, senderPub)
	if err == nil && existing.Status == "accepted" {
		log.Printf("[friendship] Already friends with %s, ignoring duplicate request", senderPub[:8])
		return nil
	}

	err = db.Q.InsertFriendRequest(ctx, dbgen.InsertFriendRequestParams{
		CounterpartPub: senderPub,
		Direction:      "received",
		Status:         "pending",
	})
	if err != nil {
		return fmt.Errorf("friendship: db insert incoming request: %w", err)
	}

	var content map[string]string
	_ = json.Unmarshal([]byte(rumor.Content), &content)

	log.Printf("[friendship] Received friend request from %s", senderPub[:8])

	if emitToUI != nil {
		payload, _ := json.Marshal(map[string]string{
			"counterpartPub": senderPub,
			"message":        content["message"],
		})
		emitToUI("push", "friendship", "request.incoming", payload)
	}

	return nil
}

func handleIncomingAccept(ctx context.Context, db *store.DB, rumor *nostr.Event, emitToUI EmitFunc) error {
	acceptorPub := rumor.PubKey

	err := db.Q.UpdateFriendRequestStatus(ctx, dbgen.UpdateFriendRequestStatusParams{
		Status:         "accepted",
		CounterpartPub: acceptorPub,
	})
	if err != nil {
		return fmt.Errorf("friendship: db update accept: %w", err)
	}

	log.Printf("[friendship] Friend request accepted by %s", acceptorPub[:8])

	if emitToUI != nil {
		payload, _ := json.Marshal(map[string]string{
			"counterpartPub": acceptorPub,
		})
		emitToUI("push", "friendship", "request.accepted", payload)
	}

	return nil
}

func publishGiftWrap(ctx context.Context, db *store.DB, mgr *relay.Manager, signer *identity.Signer, recipientPub string, rumor nostr.Event) error {
	conversationKey, err := signer.ConversationKey(recipientPub)
	if err != nil {
		return fmt.Errorf("friendship: conversation key: %w", err)
	}

	encrypt := func(plaintext string) (string, error) {
		return nip44.Encrypt(plaintext, conversationKey)
	}
	sign := signer.Sign

	gw, err := nip59.GiftWrap(rumor, recipientPub, encrypt, sign, nil)
	if err != nil {
		return fmt.Errorf("friendship: gift wrap: %w", err)
	}

	relay.PublishToRelays(ctx, mgr, &gw)
	log.Printf("[friendship] Published gift-wrapped Kind %d to relays (gw ID: %s)", rumor.Kind, gw.ID[:8])
	return nil
}
