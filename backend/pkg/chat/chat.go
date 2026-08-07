package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip04"
	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

type Service struct {
	db        *store.DB
	onUiEvent func(typ, mod, op string, payload []byte)

	mu   sync.RWMutex
	pool *nostr.SimplePool
}

func NewService(db *store.DB, onUiEvent func(string, string, string, []byte)) *Service {
	return &Service{db: db, onUiEvent: onUiEvent}
}

// SetPool wires the live Nostr connection pool into the service once it's
// available (created before RegisterSync so subscriptions can use it).
func (s *Service) SetPool(pool *nostr.SimplePool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pool = pool
}

func (s *Service) Pool() *nostr.SimplePool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pool
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "list":
		return s.listConversations(payload)
	case "get_messages":
		return s.getMessages(payload)
	case "send":
		return s.sendMessage(payload)
	}
	return nil, fmt.Errorf("unknown chat operation: %s", operation)
}

func (s *Service) listConversations(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		log.Printf("[chat] list: no active user: %v", err)
		return json.Marshal(map[string]interface{}{"items": []interface{}{}})
	}

	convos, err := s.db.Q.GetConversations(ctx, me.NostrPub)
	if err != nil {
		log.Printf("[chat] list: db error: %v", err)
		return json.Marshal(map[string]interface{}{"items": []interface{}{}})
	}
	log.Printf("[chat] list: found %d conversations for %s...", len(convos), me.NostrPub[:8])

	var items []map[string]interface{}
	for _, c := range convos {
		peerPubRaw, ok1 := c.PeerPub.(string)
		lastActivityRaw, ok2 := c.LastActivity.(int64)
		if !ok1 || !ok2 {
			continue
		}

		npub, _ := nip19.EncodePublicKey(peerPubRaw)
		items = append(items, map[string]interface{}{
			"peerPub":      npub,
			"lastActivity": time.Unix(lastActivityRaw, 0).Format(time.RFC3339),
		})
	}
	if items == nil {
		items = []map[string]interface{}{}
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

func (s *Service) getMessages(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		log.Printf("[chat] get_messages: no active user: %v", err)
		return nil, fmt.Errorf("no active user")
	}

	var req struct {
		Pubkey string `json:"pubkey"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	targetPub := req.Pubkey
	if _, hex, err := nip19.Decode(req.Pubkey); err == nil {
		targetPub = hex.(string)
	}
	log.Printf("[chat] get_messages: me=%s... peer=%s...", me.NostrPub[:8], truncate(targetPub, 8))

	// Background: fetch any messages from relays that aren't in the local DB yet.
	// The UI will receive a chat_update event and can re-call get_messages if new ones arrive.
	go FetchPeerHistory(context.Background(), s.db, s.Pool(), me.NostrPub, targetPub, s.onUiEvent)

	messages, err := s.db.Q.GetMessagesWithNode(ctx, dbgen.GetMessagesWithNodeParams{
		SenderPub:   me.NostrPub,
		ReceiverPub: targetPub,
	})
	if err != nil {
		log.Printf("[chat] get_messages: db query error: %v", err)
		return json.Marshal(map[string]interface{}{"items": []interface{}{}})
	}
	log.Printf("[chat] get_messages: found %d messages in db", len(messages))

	sharedSecret, err := nip04.ComputeSharedSecret(targetPub, me.EncryptedNostrPriv)
	if err != nil {
		log.Printf("[chat] get_messages: shared secret error: %v", err)
		return nil, fmt.Errorf("failed to compute shared secret: %w", err)
	}

	var items []map[string]interface{}
	for _, m := range messages {
		decrypted, err := nip04.Decrypt(m.EncryptedContent, sharedSecret)
		if err != nil {
			log.Printf("[chat] get_messages: decrypt error for msg %s: %v", m.ID, err)
			decrypted = "[decryption failed]"
		}

		senderNpub, _ := nip19.EncodePublicKey(m.SenderPub)

		items = append(items, map[string]interface{}{
			"id":        m.ID,
			"senderPub": senderNpub,
			"content":   decrypted,
			"createdAt": time.Unix(m.CreatedAt, 0).Format(time.RFC3339),
		})
	}

	if items == nil {
		items = []map[string]interface{}{}
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

func (s *Service) sendMessage(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	log.Printf("[chat] send: received request")

	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		log.Printf("[chat] send: no active user: %v", err)
		return nil, fmt.Errorf("no active user")
	}
	log.Printf("[chat] send: from user pub=%s...", me.NostrPub[:8])

	var req struct {
		Pubkey  string `json:"pubkey"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		log.Printf("[chat] send: bad payload: %v", err)
		return nil, err
	}
	log.Printf("[chat] send: to=%s content_len=%d", truncate(req.Pubkey, 20), len(req.Content))

	targetPub := req.Pubkey
	if _, hex, err := nip19.Decode(req.Pubkey); err == nil {
		targetPub = hex.(string)
		log.Printf("[chat] send: decoded npub -> hex=%s...", targetPub[:8])
	} else {
		log.Printf("[chat] send: pubkey already hex or unrecognized, using as-is=%s...", truncate(targetPub, 8))
	}

	sharedSecret, err := nip04.ComputeSharedSecret(targetPub, me.EncryptedNostrPriv)
	if err != nil {
		log.Printf("[chat] send: shared secret error: %v", err)
		return nil, fmt.Errorf("failed to compute shared secret: %w", err)
	}
	log.Printf("[chat] send: shared secret computed OK")

	encrypted, err := nip04.Encrypt(req.Content, sharedSecret)
	if err != nil {
		log.Printf("[chat] send: encrypt error: %v", err)
		return nil, fmt.Errorf("failed to encrypt message: %w", err)
	}
	log.Printf("[chat] send: content encrypted OK")

	evt := nostr.Event{
		PubKey:    me.NostrPub,
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Kind:      4,
		Tags:      nostr.Tags{{"p", targetPub}},
		Content:   encrypted,
	}
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		log.Printf("[chat] send: sign error: %v", err)
		return nil, fmt.Errorf("failed to sign event: %w", err)
	}
	log.Printf("[chat] send: event signed OK, eventId=%s", evt.ID)

	// Ensure both nodes exist before inserting message (FK constraint)
	if err := s.db.Q.InsertNode(ctx, targetPub); err != nil {
		log.Printf("[chat] send: insert target node warn: %v", err)
	}

	err = s.db.Q.InsertDirectMessage(ctx, dbgen.InsertDirectMessageParams{
		ID:               evt.ID,
		SenderPub:        me.NostrPub,
		ReceiverPub:      targetPub,
		EncryptedContent: encrypted,
		CreatedAt:        int64(evt.CreatedAt),
	})
	if err != nil {
		log.Printf("[chat] send: db insert FAILED: %v", err)
		return nil, fmt.Errorf("failed to insert direct message: %w", err)
	}
	log.Printf("[chat] send: message stored in SQLite OK")

	// Broadcast to relays
	pool := s.Pool()
	if pool == nil {
		log.Printf("[chat] send: WARNING - relay pool not ready, not broadcasting to any relay!")
	} else {
		relays, err := s.db.Q.GetRelays(ctx)
		if err != nil {
			log.Printf("[chat] send: could not load relays: %v", err)
		}
		var urls []string
		for _, r := range relays {
			urls = append(urls, r.Url)
		}
		log.Printf("[chat] send: broadcasting to %d relay(s): %v", len(urls), urls)
		if len(urls) > 0 {
			resultsCh := pool.PublishMany(ctx, urls, evt)
			go func() {
				for result := range resultsCh {
					if result.Error != nil {
						log.Printf("[chat] send: relay %s FAILED: %v", result.RelayURL, result.Error)
					} else {
						log.Printf("[chat] send: relay %s OK", result.RelayURL)
					}
				}
			}()
		} else {
			log.Printf("[chat] send: no relays configured — message stored locally only!")
		}
	}

	return json.Marshal(map[string]interface{}{
		"success": true,
		"eventId": evt.ID,
	})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
