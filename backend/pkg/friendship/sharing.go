package friendship

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"
	"github.com/nbd-wtf/go-nostr/nip59"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

type trustEntry struct {
	SubjectPub string  `json:"subjectPub"`
	Tag        string  `json:"tag"`
	Weight     float64 `json:"weight"`
}

func ShareTrustData(ctx context.Context, db *store.DB, mgr *relay.Manager, privKey string, friendPub string) error {
	myPub, err := nostr.GetPublicKey(privKey)
	if err != nil {
		return fmt.Errorf("friendship: derive pubkey: %w", err)
	}

	allEvals, err := db.Q.GetMyTrustEvaluations(ctx)
	if err != nil {
		allEvals = nil
	}

	entries := make([]trustEntry, 0, len(allEvals))
	for _, e := range allEvals {
		entries = append(entries, trustEntry{
			SubjectPub: e.SubjectPub,
			Tag:        e.Tag,
			Weight:     e.Weight,
		})
	}

	content, _ := json.Marshal(map[string]interface{}{
		"type":        "trust_share",
		"evaluations": entries,
	})

	rumor := nostr.Event{
		Kind:      KindTrustShare,
		PubKey:    myPub,
		Content:   string(content),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", friendPub}},
	}

	conversationKey, err := nip44.GenerateConversationKey(friendPub, privKey)
	if err != nil {
		return fmt.Errorf("friendship: conversation key: %w", err)
	}

	encrypt := func(plaintext string) (string, error) {
		return nip44.Encrypt(plaintext, conversationKey)
	}
	sign := func(evt *nostr.Event) error {
		return evt.Sign(privKey)
	}

	gw, err := nip59.GiftWrap(rumor, friendPub, encrypt, sign, nil)
	if err != nil {
		return fmt.Errorf("friendship: gift wrap trust: %w", err)
	}

	relay.PublishToRelays(ctx, mgr, &gw)
	log.Printf("[friendship] Shared trust data with %s (%d evaluations)", friendPub[:8], len(entries))
	return nil
}

func ShareTrustUpdate(ctx context.Context, db *store.DB, mgr *relay.Manager, privKey string, subjectPub string, tag string, weight float64) error {
	myPub, err := nostr.GetPublicKey(privKey)
	if err != nil {
		return err
	}

	friends, err := db.Q.GetAcceptedFriends(ctx)
	if err != nil || len(friends) == 0 {
		return nil
	}

	entries := []trustEntry{{SubjectPub: subjectPub, Tag: tag, Weight: weight}}
	content, _ := json.Marshal(map[string]interface{}{
		"type":        "trust_share",
		"evaluations": entries,
	})

	for _, friendPub := range friends {
		rumor := nostr.Event{
			Kind:      KindTrustShare,
			PubKey:    myPub,
			Content:   string(content),
			CreatedAt: nostr.Now(),
			Tags:      nostr.Tags{{"p", friendPub}},
		}

		conversationKey, err := nip44.GenerateConversationKey(friendPub, privKey)
		if err != nil {
			log.Printf("[friendship] Failed to share trust with %s: %v", friendPub[:8], err)
			continue
		}

		encrypt := func(plaintext string) (string, error) {
			return nip44.Encrypt(plaintext, conversationKey)
		}
		sign := func(evt *nostr.Event) error {
			return evt.Sign(privKey)
		}

		gw, err := nip59.GiftWrap(rumor, friendPub, encrypt, sign, nil)
		if err != nil {
			log.Printf("[friendship] Failed to wrap trust for %s: %v", friendPub[:8], err)
			continue
		}

		relay.PublishToRelays(ctx, mgr, &gw)
	}

	log.Printf("[friendship] Shared trust update (%s/%s=%.2f) with %d friends", subjectPub[:8], tag, weight, len(friends))
	return nil
}

func handleIncomingTrustShare(ctx context.Context, db *store.DB, rumor *nostr.Event) error {
	senderPub := rumor.PubKey

	existing, err := db.Q.GetFriendRequest(ctx, senderPub)
	if err != nil || existing.Status != "accepted" {
		log.Printf("[friendship] Trust share from non-friend %s, ignoring", senderPub[:8])
		return nil
	}

	var content struct {
		Type        string       `json:"type"`
		Evaluations []trustEntry `json:"evaluations"`
	}
	if err := json.Unmarshal([]byte(rumor.Content), &content); err != nil {
		return fmt.Errorf("friendship: invalid trust share content: %w", err)
	}

	for _, e := range content.Evaluations {
		err := db.Q.UpsertFriendTrust(ctx, dbgen.UpsertFriendTrustParams{
			FriendPub:  senderPub,
			SubjectPub: e.SubjectPub,
			Tag:        e.Tag,
			Weight:     e.Weight,
		})
		if err != nil {
			log.Printf("[friendship] Failed to store friend trust: %v", err)
		}
	}

	log.Printf("[friendship] Ingested %d trust evaluations from friend %s", len(content.Evaluations), senderPub[:8])
	return nil
}

