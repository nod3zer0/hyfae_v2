package sim

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"
	"github.com/nbd-wtf/go-nostr/nip59"

	"nod3zer0/hyfae-v2/backend/pkg/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

type EventLogEntry struct {
	Time      time.Time
	Direction string // "sent" or "received"
	Kind      int
	Peer      string
	Detail    string
}

type SimUser struct {
	Nickname   string
	PrivKeyHex string
	PubKeyHex  string

	db        *store.DB
	pool      *nostr.SimplePool
	relayURLs []string
	ctx       context.Context
	cancel    context.CancelFunc

	EventLog []EventLogEntry
	mu       sync.Mutex
}

func NewSimUser(nickname string, relayURLs []string) (*SimUser, error) {
	h := sha256.Sum256([]byte("hyfae-sim:" + nickname))
	privKey := hex.EncodeToString(h[:])
	pubKey, err := nostr.GetPublicKey(privKey)
	if err != nil {
		return nil, fmt.Errorf("sim: derive pubkey: %w", err)
	}

	db, err := store.Open(":memory:")
	if err != nil {
		return nil, fmt.Errorf("sim: open db for %s: %w", nickname, err)
	}

	err = db.Q.UpsertUser(context.Background(), dbgen.UpsertUserParams{
		NostrPub:           pubKey,
		EncryptedNostrPriv: privKey,
		Nickname:           nickname,
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("sim: seed user row for %s: %w", nickname, err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &SimUser{
		Nickname:   nickname,
		PrivKeyHex: privKey,
		PubKeyHex:  pubKey,
		db:         db,
		pool:       nostr.NewSimplePool(ctx),
		relayURLs:  relayURLs,
		ctx:        ctx,
		cancel:     cancel,
	}, nil
}

func (u *SimUser) Start() {
	go u.subscribeGiftWraps()
	u.publishRelayList()
	log.Printf("[sim] %s started (pub: %s)", u.Nickname, u.PubKeyHex[:8])
}

func (u *SimUser) publishRelayList() {
	var tags nostr.Tags
	for _, url := range u.relayURLs {
		tags = append(tags, nostr.Tag{"r", url})
	}
	ev := nostr.Event{
		Kind:      10002,
		PubKey:    u.PubKeyHex,
		CreatedAt: nostr.Now(),
		Tags:      tags,
	}
	ev.Sign(u.PrivKeyHex)
	results := u.pool.PublishMany(u.ctx, u.relayURLs, ev)
	go func() {
		for r := range results {
			if r.Error != nil {
				log.Printf("[sim] %s: publish relay list error: %v", u.Nickname, r.Error)
			}
		}
	}()
}

func (u *SimUser) Stop() {
	u.cancel()
	if u.db != nil {
		u.db.Close()
	}
}

func (u *SimUser) subscribeGiftWraps() {
	filter := nostr.Filter{
		Kinds: []int{nostr.KindGiftWrap},
		Tags:  nostr.TagMap{"p": []string{u.PubKeyHex}},
	}

	log.Printf("[sim] %s: subscribing for Kind 1059 on %v (p=%s)", u.Nickname, u.relayURLs, u.PubKeyHex[:8])
	events := u.pool.SubscribeMany(u.ctx, u.relayURLs, filter)
	for ev := range events {
		log.Printf("[sim] %s: received Kind %d event %s", u.Nickname, ev.Event.Kind, ev.Event.ID[:8])
		u.handleGiftWrap(ev.Event)
	}
	log.Printf("[sim] %s: subscription channel closed", u.Nickname)
}

func (u *SimUser) handleGiftWrap(ev *nostr.Event) {
	emitFunc := func(typ, mod, op string, payload []byte) {
		var detail string
		switch op {
		case "request.incoming":
			var p map[string]string
			json.Unmarshal(payload, &p)
			detail = fmt.Sprintf("friend request from %s", shortKey(p["counterpartPub"]))
		case "request.accepted":
			var p map[string]string
			json.Unmarshal(payload, &p)
			detail = fmt.Sprintf("request accepted by %s", shortKey(p["counterpartPub"]))
		default:
			detail = fmt.Sprintf("%s.%s", mod, op)
		}

		u.mu.Lock()
		u.EventLog = append(u.EventLog, EventLogEntry{
			Time:      time.Now(),
			Direction: "received",
			Kind:      0,
			Peer:      "",
			Detail:    detail,
		})
		u.mu.Unlock()
	}

	signer, err := identity.NewSigner(u.PrivKeyHex)
	if err != nil {
		log.Printf("[sim] %s: invalid private key: %v", u.Nickname, err)
		return
	}
	if err := friendship.HandleIncomingGiftWrap(u.ctx, u.db, signer, ev, emitFunc); err != nil {
		log.Printf("[sim] %s: error handling gift wrap: %v", u.Nickname, err)
	}
}

func (u *SimUser) SendFriendRequest(targetPub string) error {
	rumor := nostr.Event{
		Kind:      friendship.KindFriendRequest,
		PubKey:    u.PubKeyHex,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", targetPub}},
	}
	content, _ := json.Marshal(map[string]string{
		"type":    "friend_request",
		"message": fmt.Sprintf("Hi from %s!", u.Nickname),
	})
	rumor.Content = string(content)

	if err := u.publishGiftWrap(targetPub, rumor); err != nil {
		return err
	}

	err := u.db.Q.InsertFriendRequest(u.ctx, dbgen.InsertFriendRequestParams{
		CounterpartPub: targetPub,
		Direction:      "sent",
		Status:         "pending",
	})
	if err != nil {
		return fmt.Errorf("sim: db insert request: %w", err)
	}

	u.logEvent("sent", friendship.KindFriendRequest, targetPub, "sent friend request")
	return nil
}

func (u *SimUser) AcceptFriendRequest(counterpartPub string) error {
	rumor := nostr.Event{
		Kind:      friendship.KindFriendAccept,
		PubKey:    u.PubKeyHex,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", counterpartPub}},
	}
	content, _ := json.Marshal(map[string]string{"type": "friend_accept"})
	rumor.Content = string(content)

	if err := u.publishGiftWrap(counterpartPub, rumor); err != nil {
		return err
	}

	err := u.db.Q.UpdateFriendRequestStatus(u.ctx, dbgen.UpdateFriendRequestStatusParams{
		Status:         "accepted",
		CounterpartPub: counterpartPub,
	})
	if err != nil {
		return fmt.Errorf("sim: db update accept: %w", err)
	}

	u.logEvent("sent", friendship.KindFriendAccept, counterpartPub, "accepted friend request")
	return nil
}

func (u *SimUser) RejectFriendRequest(counterpartPub string) error {
	return u.db.Q.DeleteFriendRequest(u.ctx, counterpartPub)
}

func (u *SimUser) GetPendingRequests() []dbgen.FriendRequest {
	reqs, err := u.db.Q.GetPendingFriendRequests(u.ctx)
	if err != nil {
		return nil
	}
	return reqs
}

func (u *SimUser) GetFriends() []string {
	friends, err := u.db.Q.GetAcceptedFriends(u.ctx)
	if err != nil {
		return nil
	}
	return friends
}

func (u *SimUser) publishGiftWrap(recipientPub string, rumor nostr.Event) error {
	conversationKey, err := nip44.GenerateConversationKey(recipientPub, u.PrivKeyHex)
	if err != nil {
		return fmt.Errorf("sim: conversation key: %w", err)
	}

	encrypt := func(plaintext string) (string, error) {
		return nip44.Encrypt(plaintext, conversationKey)
	}
	sign := func(evt *nostr.Event) error {
		return evt.Sign(u.PrivKeyHex)
	}

	gw, err := nip59.GiftWrap(rumor, recipientPub, encrypt, sign, nil)
	if err != nil {
		return fmt.Errorf("sim: gift wrap: %w", err)
	}

	results := u.pool.PublishMany(u.ctx, u.relayURLs, gw)
	go func() {
		for r := range results {
			if r.Error != nil {
				log.Printf("[sim] %s: publish error: %v", u.Nickname, r.Error)
			}
		}
	}()

	return nil
}

func (u *SimUser) logEvent(direction string, kind int, peer string, detail string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.EventLog = append(u.EventLog, EventLogEntry{
		Time:      time.Now(),
		Direction: direction,
		Kind:      kind,
		Peer:      shortKey(peer),
		Detail:    detail,
	})
}

func (u *SimUser) GetEventLog() []EventLogEntry {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make([]EventLogEntry, len(u.EventLog))
	copy(out, u.EventLog)
	return out
}

func shortKey(pub string) string {
	if len(pub) > 8 {
		return pub[:8]
	}
	return pub
}
